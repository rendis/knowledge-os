// Package gitsync prepares reviewed knowledge changes for publication through Git.
package gitsync

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"knowledge-os/internal/audit"
	"knowledge-os/internal/cases"
	"knowledge-os/internal/check"
	"knowledge-os/internal/config"
	"knowledge-os/internal/discover"
)

const Help = `sync COMMAND --vault PATH [options]
  start   --name SLUG [--base BRANCH] [--case ID] [--path FILE ...]
                                        With origin: prepare a PR run from origin/main (or
                                        origin/BRANCH) and return an isolated draft holding only
                                        the opened files (--path, the acknowledgements file, or
                                        the case directory). --case imports pending files of one
                                        published case. Without origin: start a local-only sync branch.
  open    --name SLUG --path FILE [--path FILE ...]
                                        Add files from the candidate to a PR run's draft.
  commit  --name SLUG --path FILE [--path FILE ...] --message TEXT
                                        Checkpoint only these draft files, including deletions.
  status  [--name SLUG]                 Run status, candidate head, changed files and review.
  review  [--name SLUG --head SHA] --verdict accept|revise --reviewer NAME [--summary TEXT]
                                        Record the verdict on the exact committed candidate.
  verify  [--name SLUG] [--base REV] [--allow-no-change]
                                        Validate the committed candidate (named PR run) or
                                        the checked-out range (local or published history).
  acknowledge [--name SLUG] --repo NAME --commit SHA --decision D [--branch main] [--date YYYY-MM-DD]
                                        Record no-documentation-change or no-durable-node.
  finish  [--name SLUG]                 Verify and report the exact PR head to push (named run).
                                        Local-only runs fast-forward their base.
  pull    [--base BRANCH]               Fetch; fast-forward the base when possible. Local edits that
                                        already match the incoming files are accepted. On divergence or
                                        on a sync/ branch whose base moved, list the knowledge files
                                        changed on both sides (they need the merged meaning reviewed).
  prune   [--apply]                     Preview, or with --apply remove, full drafts left by older kos
                                        versions whose content is already published.
After fetching, start and pull remove PR runs whose candidate is published and fully checkpointed.
Publishing to the remote follows the repository's Git policy. All output is JSON.`

const (
	ackRel     = "90-Meta/.sync-acknowledgements.json"
	reviewsDir = "90-Meta/sync-reviews"
)

var (
	knowledgePath = regexp.MustCompile(`(?s)^([1-7]\d-[^/]+/.+\.md|00-Home\.md|[^/]+\.base|90-Meta/\.sync-acknowledgements\.json|investigations/[^/]+/.+)$`)
	slugRE        = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,80}$`)
	sha12         = regexp.MustCompile(`^[0-9a-f]{12,40}$`)
	decisions     = map[string]bool{"no-documentation-change": true, "no-durable-node": true}
)

type opts struct {
	vault, name, base, verdict, reviewer, summary, repo, commit, decision, branch, date, caseID string
	allowNoChange, apply                                                                        bool
	head, tree, treeBase, message                                                               string
	paths                                                                                       []string
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.quotePath=false", "-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, e := cmd.Output()
	if e != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(stderr.String()))
	}
	return string(b), nil
}

func git(dir string, args ...string) (string, error) {
	out, err := gitOutput(dir, args...)
	return strings.TrimSpace(out), err
}

func emit(out io.Writer, v any) error {
	e := json.NewEncoder(out)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	return e.Encode(v)
}

// Run dispatches the sync subcommands.
func Run(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, e := io.WriteString(out, Help+"\n")
		return e
	}
	cmd := args[0]
	o := opts{branch: "main"}
	fields := map[string]*string{"--vault": &o.vault, "--name": &o.name, "--base": &o.base, "--verdict": &o.verdict, "--reviewer": &o.reviewer,
		"--summary": &o.summary, "--repo": &o.repo, "--commit": &o.commit, "--decision": &o.decision, "--branch": &o.branch, "--date": &o.date, "--case": &o.caseID, "--head": &o.head, "--message": &o.message}
	for i := 1; i < len(args); i++ {
		if args[i] == "--apply" && cmd == "prune" {
			o.apply = true
			continue
		}
		if args[i] == "--allow-no-change" {
			o.allowNoChange = true
			continue
		}
		if args[i] == "--path" && (cmd == "commit" || cmd == "start" || cmd == "open") && i+1 < len(args) {
			i++
			o.paths = append(o.paths, args[i])
			continue
		}
		p, ok := fields[args[i]]
		if !ok || i+1 >= len(args) {
			return fmt.Errorf("unknown or incomplete option %s", args[i])
		}
		i++
		*p = args[i]
		if args[i-1] == "--case" && (cmd != "start" || strings.TrimSpace(o.caseID) == "") {
			return errors.New("--case requires a case ID and is only supported by sync start")
		}
	}
	if o.vault == "" {
		return errors.New("--vault is required")
	}
	r, e := config.Resolve(o.vault)
	if e != nil {
		return e
	}
	o.vault, _ = r["vault_root"].(string)
	startWithOrigin := false
	if cmd == "start" {
		_, err := git(o.vault, "remote", "get-url", "origin")
		startWithOrigin = err == nil
		if !startWithOrigin && len(o.paths) > 0 {
			return errors.New("--path applies to PR runs; a local-only sync works in the checkout")
		}
	}
	if o.name != "" || cmd == "pull" || cmd == "prune" {
		lock, err := lockSync(o.vault)
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	if startWithOrigin {
		return startPR(o, out)
	}
	if o.name != "" && cmd != "start" {
		return runPR(cmd, o, out)
	}
	if o.head != "" || o.message != "" || cmd == "commit" {
		return errors.New("use --name to select a PR run")
	}
	if o.base == "" {
		o.base = defaultBase(o.vault, cmd == "start")
	}
	switch cmd {
	case "start":
		return start(o, out)
	case "status":
		s, e := status(o)
		if e != nil {
			return e
		}
		return emit(out, s)
	case "review":
		return review(o, out)
	case "verify":
		res, e := verify(o)
		if e != nil {
			return e
		}
		if err := emit(out, res); err != nil {
			return err
		}
		if !res["ok"].(bool) {
			return errors.New("sync verification failed")
		}
		return nil
	case "acknowledge":
		return acknowledge(o, out)
	case "finish":
		return finish(o, out)
	case "pull":
		return pull(o, out)
	case "prune":
		return prune(o, out)
	}
	return fmt.Errorf("unknown sync command %q; see sync --help", cmd)
}

// defaultBase is the branch a sync starts from and publishes to: the one recorded when the sync branch
// was started, else the branch checked out when starting, else the remote's default branch, else main.
// The local origin/HEAD is only a cache of the remote's default and can be stale.
func defaultBase(vault string, starting bool) string {
	cur := current(vault)
	if b, e := git(vault, "config", "--get", "branch."+cur+".vault-base"); e == nil && b != "" {
		return b
	}
	if starting && cur != "" && cur != "HEAD" && !strings.HasPrefix(cur, "sync/") {
		return cur
	}
	if r, e := git(vault, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); e == nil && r != "" {
		return strings.TrimPrefix(r, "origin/")
	}
	return "main"
}

func current(vault string) string {
	b, _ := git(vault, "rev-parse", "--abbrev-ref", "HEAD")
	return b
}

type pendingFile struct {
	path   string
	staged bool
}

func pendingFiles(vault string) ([]pendingFile, error) {
	// Preserve porcelain's leading index column and use NUL paths so whitespace and
	// rename endpoints cannot hide unrelated changes from the publication boundary.
	out, err := gitOutput(vault, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	files := []pendingFile{}
	for _, entry := range strings.Split(out, "\x00") {
		if entry == "" {
			continue
		}
		if len(entry) < 4 {
			return nil, errors.New("invalid Git status entry")
		}
		files = append(files, pendingFile{path: entry[3:], staged: entry[0] != ' ' && entry[:2] != "??"})
	}
	return files, nil
}

func dirty(vault string) ([]string, error) {
	files, err := pendingFiles(vault)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, file := range files {
		if knowledgePath.MatchString(file.path) {
			paths = append(paths, file.path)
		}
	}
	return paths, nil
}

func checkPendingCase(o opts) error {
	branch := current(o.vault)
	if branch == "" || branch == "HEAD" || strings.HasPrefix(branch, "sync/") || branch != o.base {
		return errors.New("--case requires the currently checked-out base branch; resume an existing sync instead of switching pending work")
	}
	all, err := cases.List(o.vault)
	if err != nil {
		return err
	}
	matches := []cases.Case{}
	for _, c := range all {
		if c.ID == o.caseID {
			matches = append(matches, c)
		}
	}
	if len(matches) != 1 || matches[0].Visibility != "published" {
		return errors.New("--case must identify one existing published investigation")
	}
	prefix := filepath.ToSlash(filepath.Dir(matches[0].Path)) + "/"
	files, err := pendingFiles(o.vault)
	if err != nil {
		return err
	}
	selected := false
	for _, file := range files {
		if strings.HasPrefix(file.path, prefix) {
			selected = true
			continue
		}
		if knowledgePath.MatchString(file.path) || file.staged {
			return fmt.Errorf("--case refuses pending knowledge or staged files outside %s: %s", o.caseID, file.path)
		}
	}
	if !selected {
		return fmt.Errorf("case %s has no pending changes to publish", o.caseID)
	}
	return nil
}

func start(o opts, out io.Writer) error {
	if !slugRE.MatchString(o.name) {
		return errors.New("--name must be a lowercase slug")
	}
	if o.caseID != "" {
		if err := checkPendingCase(o); err != nil {
			return err
		}
	} else if d, e := dirty(o.vault); e != nil || len(d) > 0 {
		return fmt.Errorf("uncommitted knowledge changes %v: commit or set them aside before starting", d)
	}
	branch := "sync/" + o.name
	if _, e := git(o.vault, "switch", "-c", branch, o.base); e != nil {
		return e
	}
	if _, e := git(o.vault, "config", "branch."+branch+".vault-base", o.base); e != nil {
		return e
	}
	return emit(out, map[string]any{"branch": branch, "base": o.base, "next": "write the notes, commit, run `discover check`, record the review with `sync review`, then `sync verify` and `sync finish`"})
}

func (o opts) revision() string {
	if o.head != "" {
		return o.head
	}
	return "HEAD"
}

// changed lists knowledge files that differ between the merge base and the candidate.
func changed(o opts) ([]string, string, error) {
	mb, e := git(o.vault, "merge-base", o.base, o.revision())
	if e != nil {
		return nil, "", e
	}
	d, e := diffPaths(o.vault, mb, o.revision())
	if e != nil {
		return nil, "", e
	}
	files := []string{}
	for _, f := range d {
		if knowledgePath.MatchString(f) {
			files = append(files, f)
		}
	}
	sort.Strings(files)
	return files, mb, nil
}

func diffPaths(vault, from, to string) ([]string, error) {
	d, err := gitOutput(vault, "diff", "--name-only", "--no-renames", "-z", from, to, "--")
	if err != nil || d == "" {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(d, "\x00"), "\x00"), nil
}

// stateOnly reports whether the candidate changes only versioned discovery state.
func stateOnly(vault, mb, head string) bool {
	paths, err := diffPaths(vault, mb, head)
	if err != nil || len(paths) == 0 {
		return false
	}
	for _, f := range paths {
		if !strings.HasPrefix(f, "90-Meta/discovery/") {
			return false
		}
	}
	return true
}

// digestAt is digest over the files' content at rev.
func digestAt(vault, rev string, files []string) string {
	h := sha256.New()
	for _, f := range files {
		blob, e := git(vault, "rev-parse", "--verify", "--quiet", rev+":"+f)
		if e != nil {
			blob = "deleted"
		}
		fmt.Fprintf(h, "%s\x00%s\n", f, blob)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func knowledgeChanges(vault, from, to string) []string {
	d, e := diffPaths(vault, from, to)
	if e != nil {
		return nil
	}
	out := []string{}
	for _, f := range d {
		if knowledgePath.MatchString(f) {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

// reviewedRange checks a range that may hold several finished syncs, as a push to the base branch does. Each
// accepted review covers the commits of its sync, from the base it records (Knowledge-Base) to the review itself,
// when its digest matches the knowledge changes of that span. A review recorded before Knowledge-Base existed
// covers from the nearest earlier point whose changes match its digest. A commit that changes knowledge outside
// every covered span, including after the last review, is unreviewed.
func reviewedRange(vault, base string) []string {
	list, e := git(vault, "rev-list", "--reverse", "--first-parent", base+"..HEAD")
	if e != nil {
		return []string{"cannot list the range: " + e.Error()}
	}
	points := []string{base}
	for _, c := range strings.Split(list, "\n") {
		if c != "" {
			points = append(points, c)
		}
	}
	covered := make([]bool, len(points))
	for i := 1; i < len(points); i++ {
		body, _ := git(vault, "log", "-1", "--format=%B", points[i])
		if !strings.Contains(body, "Knowledge-Review: accept") {
			continue
		}
		want, from := "", ""
		for _, l := range strings.Split(body, "\n") {
			if v, ok := strings.CutPrefix(l, "Knowledge-Digest:"); ok {
				want = strings.TrimSpace(v)
			}
			if v, ok := strings.CutPrefix(l, "Knowledge-Base:"); ok {
				from = strings.TrimSpace(v)
			}
		}
		if from != "" {
			start := -1
			for p := i - 1; p >= 0; p-- {
				if points[p] == from {
					start = p
					break
				}
			}
			if _, e := git(vault, "merge-base", "--is-ancestor", from, points[0]); start < 0 && e == nil {
				start = 0 // the sync started before the checked range
			}
			if start >= 0 && digestAt(vault, points[i], knowledgeChanges(vault, from, points[i])) == want {
				for k := start + 1; k <= i; k++ {
					covered[k] = true
				}
			}
			continue
		}
		for p := i - 1; p >= 0; p-- {
			if files := knowledgeChanges(vault, points[p], points[i]); len(files) > 0 && digestAt(vault, points[i], files) == want {
				for k := p + 1; k <= i; k++ {
					covered[k] = true
				}
				break
			}
		}
	}
	problems := []string{}
	for i := 1; i < len(points); i++ {
		if !covered[i] && len(knowledgeChanges(vault, points[i-1], points[i])) > 0 {
			problems = append(problems, fmt.Sprintf("commit %s changes knowledge that no accepted review covers; publish knowledge through a reviewed sync/ branch", points[i][:12]))
		}
	}
	return problems
}

type blobChange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// reviewFile is the review record kept in the tree, so it survives any merge method that keeps the content.
type reviewFile struct {
	Verdict  string                `json:"verdict"`
	Reviewer string                `json:"reviewer"`
	Summary  string                `json:"summary,omitempty"`
	Base     string                `json:"base"`
	Digest   string                `json:"digest"`
	Files    map[string]blobChange `json:"files"`
}

func blobAt(vault, rev, f string) string {
	if b, e := git(vault, "rev-parse", "--verify", "--quiet", rev+":"+f); e == nil {
		return b
	}
	return "deleted"
}

// reviewedContent checks a range by content, whatever merge method brought it: every knowledge file the range
// changes must go from its content at base to its content at HEAD through the transitions of accepted review
// records the range adds. An edit no review saw breaks the chain. It returns the problems and whether the
// range adds any record.
func reviewedContent(vault, base string) ([]string, bool) {
	added, e := gitOutput(vault, "diff", "--name-only", "--no-renames", "--diff-filter=A", "-z", base, "HEAD", "--", reviewsDir)
	if e != nil {
		return []string{"cannot list the review records: " + e.Error()}, false
	}
	recs := []reviewFile{}
	for _, p := range strings.Split(added, "\x00") {
		if !strings.HasSuffix(p, ".json") {
			continue
		}
		body, e := git(vault, "show", "HEAD:"+p)
		var r reviewFile
		if e == nil && json.Unmarshal([]byte(body), &r) == nil && r.Verdict == "accept" {
			recs = append(recs, r)
		}
	}
	problems := []string{}
	for _, f := range knowledgeChanges(vault, base, "HEAD") {
		cur, want := blobAt(vault, base, f), blobAt(vault, "HEAD", f)
		// Cumulative reviews can share a base. Explore every accepted path:
		// choosing the first checkpoint can strand an otherwise covered range.
		next := map[string][]string{}
		for _, r := range recs {
			if c, ok := r.Files[f]; ok {
				next[c.From] = append(next[c.From], c.To)
			}
		}
		reachable := map[string]bool{cur: true}
		pending := []string{cur}
		for len(pending) > 0 && !reachable[want] {
			from := pending[0]
			pending = pending[1:]
			for _, to := range next[from] {
				if !reachable[to] {
					reachable[to] = true
					pending = append(pending, to)
				}
			}
		}
		if !reachable[want] {
			problems = append(problems, fmt.Sprintf("%s changes knowledge that no accepted review covers; publish knowledge through a reviewed sync/ branch", f))
		}
	}
	return problems, added != ""
}

type reviewRecord struct {
	Commit, Verdict, Reviewer, Digest string
}

func lastReview(o opts, mb string) *reviewRecord {
	logs, e := git(o.vault, "log", "--format=%H%x1f%B%x1e", mb+".."+o.revision())
	if e != nil {
		return nil
	}
	for _, entry := range strings.Split(logs, "\x1e") {
		parts := strings.SplitN(strings.TrimSpace(entry), "\x1f", 2)
		if len(parts) != 2 || !strings.Contains(parts[1], "Knowledge-Review:") {
			continue
		}
		rr := &reviewRecord{Commit: parts[0]}
		for _, l := range strings.Split(parts[1], "\n") {
			k, v, ok := strings.Cut(l, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch k {
			case "Knowledge-Review":
				rr.Verdict = v
			case "Knowledge-Reviewer":
				rr.Reviewer = v
			case "Knowledge-Digest":
				rr.Digest = v
			}
		}
		return rr
	}
	return nil
}

func status(o opts) (map[string]any, error) {
	files, mb, e := changed(o)
	if e != nil {
		return nil, e
	}
	d := digestAt(o.vault, o.revision(), files)
	var pending []string
	if o.head == "" {
		pending, _ = dirty(o.vault)
	}
	s := map[string]any{"branch": current(o.vault), "base": o.base, "changed": files, "uncommitted": pending, "content_digest": d, "review": nil}
	if rr := lastReview(o, mb); rr != nil {
		s["review"] = map[string]any{"verdict": rr.Verdict, "reviewer": rr.Reviewer, "commit": rr.Commit[:12], "covers_current_content": rr.Digest == d && (o.head == "" || rr.Commit == o.head)}
	}
	return s, nil
}

func review(o opts, out io.Writer) error {
	if !strings.HasPrefix(current(o.vault), "sync/") {
		return errors.New("record reviews on a sync/ branch")
	}
	if d, _ := dirty(o.vault); len(d) > 0 {
		return fmt.Errorf("commit the reviewed content first: %v", d)
	}
	msg, result, rel, body, e := reviewCommit(o)
	if e != nil {
		return e
	}
	if e := os.MkdirAll(filepath.Join(o.vault, reviewsDir), 0o755); e != nil {
		return e
	}
	if e := os.WriteFile(filepath.Join(o.vault, rel), body, 0o644); e != nil {
		return e
	}
	if _, e := git(o.vault, "add", "--", rel); e != nil {
		return e
	}
	if _, e := git(o.vault, "commit", "-q", "-m", msg); e != nil {
		return e
	}
	return emit(out, result)
}

func reviewCommit(o opts) (string, map[string]any, string, []byte, error) {
	if o.verdict != "accept" && o.verdict != "revise" {
		return "", nil, "", nil, errors.New("--verdict must be accept or revise")
	}
	if strings.TrimSpace(o.reviewer) == "" {
		return "", nil, "", nil, errors.New("--reviewer is required (who reviewed: a fresh agent session or a person)")
	}
	files, mb, e := changed(o)
	if e != nil {
		return "", nil, "", nil, e
	}
	if len(files) == 0 {
		return "", nil, "", nil, errors.New("nothing to review: no knowledge change on this branch")
	}
	d := digestAt(o.vault, o.revision(), files)
	rec := reviewFile{Verdict: o.verdict, Reviewer: o.reviewer, Summary: strings.TrimSpace(o.summary), Base: mb, Digest: d, Files: map[string]blobChange{}}
	for _, f := range files {
		rec.Files[f] = blobChange{From: blobAt(o.vault, mb, f), To: blobAt(o.vault, o.revision(), f)}
	}
	// The record is content, not only history: a rebase merge drops empty commits and a squash may drop trailers.
	rel := fmt.Sprintf("%s/%s-%s-%s.json", reviewsDir, time.Now().UTC().Format("20060102T150405Z"), o.verdict, d[:12])
	b, _ := json.MarshalIndent(rec, "", "  ")
	msg := fmt.Sprintf("chore(sync): record review %s\n\n%s\n\nKnowledge-Review: %s\nKnowledge-Reviewer: %s\nKnowledge-Digest: %s\nKnowledge-Base: %s\n", o.verdict, strings.TrimSpace(o.summary), o.verdict, o.reviewer, d, mb)
	return msg, map[string]any{"recorded": o.verdict, "files": files, "digest": d, "record": rel}, rel, append(b, '\n'), nil
}

// structural returns audit, link and Bases issues of a vault tree as comparable strings.
func structural(root string) ([]string, error) {
	out := []string{}
	_, issues, e := audit.Audit(root)
	if e != nil {
		return nil, e
	}
	for _, i := range issues {
		out = append(out, "audit: "+i)
	}
	l, e := check.Links(root)
	if e != nil {
		return nil, e
	}
	for _, b := range l.Broken {
		out = append(out, "broken link: "+b)
	}
	for _, d := range l.Duplicates {
		out = append(out, "duplicate: "+d)
	}
	for _, orphan := range l.OrphanPaths {
		out = append(out, "orphan: "+orphan)
	}
	b, e := check.Bases(root)
	if e != nil {
		return nil, e
	}
	for _, i := range b.Issues {
		out = append(out, "bases: "+i)
	}
	return out, nil
}

// baseTree materializes a commit's tree in a temporary directory.
func baseTree(vault, rev string) (string, func(), error) {
	dir, e := os.MkdirTemp("", "vault-base-")
	if e != nil {
		return "", nil, e
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	// Git for Windows can block when its archive is piped into tar. Keep the archive outside the
	// extracted tree, then read it as a regular file on every host.
	file, e := os.CreateTemp("", "vault-archive-*.tar")
	if e != nil {
		cleanup()
		return "", nil, e
	}
	archivePath := file.Name()
	defer os.Remove(archivePath)
	if e := file.Close(); e != nil {
		cleanup()
		return "", nil, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	archive := exec.CommandContext(ctx, "git", "-C", vault, "archive", "--format=tar", "--output="+archivePath, rev)
	archive.WaitDelay = 5 * time.Second
	if b, e := archive.CombinedOutput(); e != nil {
		cleanup()
		return "", nil, fmt.Errorf("git archive: %w: %s", errors.Join(e, ctx.Err()), strings.TrimSpace(string(b)))
	}
	if e := extractTree(archivePath, dir); e != nil {
		cleanup()
		return "", nil, fmt.Errorf("extract Git archive: %w", e)
	}
	return dir, cleanup, nil
}

// extractTree uses the host filesystem through Go, so Windows does not depend on a Unix tar executable.
func extractTree(archivePath, dir string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	reader := tar.NewReader(file)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := filepath.FromSlash(header.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("non-local archive path %q", header.Name)
		}
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := root.MkdirAll(name, header.FileInfo().Mode().Perm()); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, header.FileInfo().Mode().Perm())
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, reader)
			closeErr := out.Close()
			if err := errors.Join(copyErr, closeErr); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := root.Symlink(header.Linkname, name); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported Git archive entry %q (type %d)", header.Name, header.Typeflag)
		}
	}
}

var (
	analyzed        = regexp.MustCompile(`(?m)^commit-analizado:.*$`)
	knowledgeFolder = regexp.MustCompile(`^[1-7]\d-`)
)

func verify(o opts) (map[string]any, error) {
	res := map[string]any{"branch": current(o.vault), "base": o.base}
	problems := []string{}
	tree := o.tree
	if tree == "" {
		tree = o.vault
		d, err := dirty(o.vault)
		if err != nil {
			return nil, err
		}
		if len(d) > 0 {
			problems = append(problems, fmt.Sprintf("uncommitted knowledge changes: %v", d))
		}
	} else {
		res["branch"], res["head"] = "sync/"+o.name, o.head
	}
	files, mb, e := changed(o)
	if e != nil {
		return nil, e
	}
	res["changed"] = files
	notes := []any{}
	for _, f := range files {
		if !strings.HasPrefix(f, "20-Repos/") {
			continue
		}
		if _, e := os.Stat(filepath.Join(tree, f)); e != nil {
			continue
		}
		// The synced note (new, or with a new commit-analizado) passes every gate; a neighbour touched
		// to re-anchor may keep pre-existing errors but must not add any.
		var base []byte
		if old, e := git(o.vault, "show", mb+":"+f); e == nil {
			cur, _ := os.ReadFile(filepath.Join(tree, f))
			if analyzed.FindString(old) == analyzed.FindString(string(cur)) {
				base = []byte(old + "\n")
			}
		}
		ok, introduced, preexisting, e := discover.CheckNoteIntroduced(tree, f, base)
		if e != nil {
			return nil, e
		}
		entry := map[string]any{"note": f, "ok": ok, "synced": base == nil, "introduced": introduced}
		if preexisting > 0 {
			entry["preexisting_errors"] = preexisting
		}
		notes = append(notes, entry)
		if !ok {
			problems = append(problems, fmt.Sprintf("note gates failed: %s, %d error(s) (run `discover check --note %s`)", f, len(introduced), f))
		}
	}
	res["note_gates"] = notes
	// A topic, flow, integration or other knowledge note changed on the branch must not copy a repository
	// note: the repository note owns the fact and the others link it. Copies its base already had are debt.
	copies := []any{}
	for _, f := range files {
		top := strings.SplitN(f, "/", 2)[0]
		if !strings.HasSuffix(f, ".md") || top == "20-Repos" || !knowledgeFolder.MatchString(top) {
			continue
		}
		if _, e := os.Stat(filepath.Join(tree, f)); e != nil {
			continue
		}
		var base []byte
		if old, e := git(o.vault, "show", mb+":"+f); e == nil {
			base = []byte(old + "\n")
		}
		introduced, e := discover.CopiesIntroduced(tree, f, base)
		if e != nil {
			return nil, e
		}
		if len(introduced) > 0 {
			copies = append(copies, map[string]any{"note": f, "copied": introduced})
			problems = append(problems, fmt.Sprintf("%s copies %d paragraph(s) of repository notes; keep each fact in its repository note and link that note", f, len(introduced)))
		}
	}
	res["copied_paragraphs"] = copies
	caseGates := []any{}
	checkedCases := map[string]bool{}
	for _, f := range files {
		if !strings.HasPrefix(f, "investigations/") {
			continue
		}
		parts := strings.SplitN(f, "/", 3)
		if o.head != "" {
			f = strings.Join(parts[:2], "/") + "/investigation.md"
		} else if filepath.Base(f) != "investigation.md" {
			continue
		}
		if checkedCases[f] {
			continue
		}
		checkedCases[f] = true
		if _, e := os.Stat(filepath.Join(tree, f)); errors.Is(e, os.ErrNotExist) {
			if o.head != "" {
				if _, dirErr := os.Stat(filepath.Join(tree, filepath.Dir(f))); !errors.Is(dirErr, os.ErrNotExist) {
					problems = append(problems, "case files remain without "+f)
				}
			}
			continue
		} else if e != nil {
			return nil, e
		}
		var base []byte
		if old, e := git(o.vault, "show", mb+":"+f); e == nil {
			base = []byte(old + "\n")
		}
		ok, introduced, preexisting, e := cases.CheckIntroduced(tree, f, base)
		if e != nil {
			return nil, e
		}
		entry := map[string]any{"case": f, "ok": ok, "introduced": introduced}
		if preexisting > 0 {
			entry["preexisting_errors"] = preexisting
		}
		caseGates = append(caseGates, entry)
		if !ok {
			problems = append(problems, fmt.Sprintf("case gate failed: %s, %d error(s) (run `investigation check`)", f, len(introduced)))
		}
	}
	res["case_gates"] = caseGates
	repoNotes := []string{}
	for _, n := range notes {
		repoNotes = append(repoNotes, n.(map[string]any)["note"].(string))
	}
	stale, e := discover.StaleNeighbours(tree, repoNotes)
	if e != nil {
		return nil, e
	}
	res["stale_neighbours"] = stale
	if len(stale) > 0 {
		problems = append(problems, fmt.Sprintf("%d note(s) still cite changed files of the synced repository at an older commit; update or re-anchor them", len(stale)))
	}
	now, e := structural(tree)
	if e != nil {
		return nil, e
	}
	snapshot := baseTree
	if o.tree != "" {
		snapshot = committedTree
	}
	treeBase := mb
	if o.treeBase != "" {
		treeBase = o.treeBase
	}
	dir, cleanup, e := snapshot(o.vault, treeBase)
	if e != nil {
		return nil, e
	}
	defer cleanup()
	before, e := structural(dir)
	if e != nil {
		return nil, e
	}
	old := map[string]bool{}
	for _, i := range before {
		old[i] = true
	}
	introduced := []string{}
	for _, i := range now {
		if !old[i] {
			introduced = append(introduced, i)
		}
	}
	res["new_structural_issues"] = introduced
	res["preexisting_structural_issues"] = len(before)
	if len(introduced) > 0 {
		problems = append(problems, fmt.Sprintf("%d structural issue(s) introduced versus the base", len(introduced)))
	}
	d := digestAt(o.vault, o.revision(), files)
	rr := lastReview(o, mb)
	state := len(files) == 0 && stateOnly(o.vault, mb, o.revision())
	switch {
	case state:
		if e := discover.ValidateState(tree); e != nil {
			problems = append(problems, "discovery state: "+e.Error())
		}
		res["discovery_state_only"] = true
	case len(files) == 0 && o.allowNoChange:
		res["no_knowledge_change"] = true
	case o.allowNoChange:
		// A pushed range can hold several finished syncs, merged by any method: the review records in the tree
		// cover it by content. Reviews recorded only as commit trailers (before the records) are checked on the
		// first-parent history.
		byContent, recorded := reviewedContent(o.vault, mb)
		if len(byContent) > 0 {
			if byHistory := reviewedRange(o.vault, mb); len(byHistory) == 0 {
				byContent = nil
			} else if !recorded {
				byContent = byHistory
			}
		}
		problems = append(problems, byContent...)
	case len(files) == 0:
		problems = append(problems, "no knowledge change on this branch")
	case rr == nil:
		problems = append(problems, "no review recorded; run `sync review` after the reviewer's verdict")
	case rr.Verdict != "accept":
		problems = append(problems, "last review verdict is "+rr.Verdict)
	case rr.Digest != d || o.head != "" && rr.Commit != o.head:
		problems = append(problems, "content changed after the accepted review; the reviewer must check the new changes")
	}
	if rr != nil {
		res["review"] = map[string]any{"verdict": rr.Verdict, "reviewer": rr.Reviewer, "covers_current_content": rr.Digest == d && (o.head == "" || rr.Commit == o.head)}
	}
	res["problems"] = problems
	res["ok"] = len(problems) == 0
	return res, nil
}

func finish(o opts, out io.Writer) error {
	branch := current(o.vault)
	if !strings.HasPrefix(branch, "sync/") {
		return errors.New("finish runs on a sync/ branch")
	}
	res, e := verify(o)
	if e != nil {
		return e
	}
	if !res["ok"].(bool) {
		_ = emit(out, res)
		return errors.New("sync verification failed; nothing merged")
	}
	if _, e := git(o.vault, "switch", o.base); e != nil {
		return e
	}
	if _, e := git(o.vault, "merge", "--ff-only", branch); e != nil {
		_, _ = git(o.vault, "switch", branch)
		return fmt.Errorf("base moved: rebase %s onto %s, re-run the gates and review the merged meaning: %w", branch, o.base, e)
	}
	if _, e := git(o.vault, "branch", "-d", branch); e != nil {
		return e
	}
	head, _ := git(o.vault, "rev-parse", "--short=12", "HEAD")
	return emit(out, map[string]any{"merged": branch, "base": o.base, "head": head, "next": "publish the base branch following the repository's Git policy"})
}

type ackEntry struct {
	AnalysisDate string `json:"analysis_date"`
	AnalyzedSHA  string `json:"analyzed_sha"`
	Branch       string `json:"branch"`
	Decision     string `json:"decision"`
	Repository   string `json:"repository"`
}

func acknowledge(o opts, out io.Writer) error {
	if o.decision == "review-rejected" || o.decision == "inspection-limited" {
		return fmt.Errorf("%s is an unsuccessful attempt, not an acknowledgement; no synchronization cursor was written", o.decision)
	}
	if !decisions[o.decision] {
		return errors.New("--decision must be no-documentation-change or no-durable-node")
	}
	if !sha12.MatchString(o.commit) || o.repo == "" || !config.ValidBranch(o.branch) {
		return errors.New("--repo, a hexadecimal --commit (12+ chars) and a valid --branch are required")
	}
	if o.date == "" {
		o.date = time.Now().UTC().Format("2006-01-02")
	}
	p := filepath.Join(o.vault, ackRel)
	doc := struct {
		Repositories []ackEntry `json:"repositories"`
		Version      int        `json:"version"`
	}{Version: 1}
	if b, e := os.ReadFile(p); e == nil {
		if e := json.Unmarshal(b, &doc); e != nil {
			return fmt.Errorf("%s: %w", ackRel, e)
		}
	}
	kept := []ackEntry{}
	for _, r := range doc.Repositories {
		if r.Repository != o.repo {
			kept = append(kept, r)
		}
	}
	kept = append(kept, ackEntry{o.date, o.commit[:12], o.branch, o.decision, o.repo})
	sort.Slice(kept, func(i, j int) bool { return kept[i].Repository < kept[j].Repository })
	doc.Repositories = kept
	b, e := json.Marshal(doc)
	if e != nil {
		return e
	}
	if e := os.WriteFile(p, append(b, '\n'), 0o644); e != nil {
		return e
	}
	return emit(out, map[string]any{"acknowledged": o.repo, "commit": o.commit[:12], "decision": o.decision, "file": ackRel, "next": "commit it on the sync branch; it goes through the same review and verify"})
}

func filesBetween(vault, from, to string) map[string]bool {
	d, _ := git(vault, "diff", "--name-only", "--no-renames", from, to)
	m := map[string]bool{}
	for _, f := range strings.Split(d, "\n") {
		if f != "" && knowledgePath.MatchString(f) {
			m[f] = true
		}
	}
	return m
}

// pull integrates the remote base without merging meaning automatically: fast-forward only;
// anything else reports the overlapping knowledge files for a rebase and a review.
func pull(o opts, out io.Writer) (err error) {
	dir, err := git(o.vault, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	if _, err := git(o.vault, "fetch", "--quiet", "origin"); err != nil {
		return err
	}
	cleanup := retireRuns(o.vault, filepath.Join(dir, "kos-sync"))
	remote := "origin/" + o.base
	if _, e := git(o.vault, "rev-parse", "--verify", "--quiet", remote); e != nil {
		return fmt.Errorf("remote base %s not found", remote)
	}
	branch := current(o.vault)
	mb, e := git(o.vault, "merge-base", remote, "HEAD")
	if e != nil {
		return e
	}
	head, _ := git(o.vault, "rev-parse", "HEAD")
	upstream, _ := git(o.vault, "rev-parse", remote)
	d, err := dirty(o.vault)
	if err != nil {
		return err
	}
	fastForward := branch == o.base && mb == head && upstream != head
	upToDate := upstream == head || upstream == mb && branch != o.base
	accepted := []string{}
	// Nothing moves when the checkout is up to date, so local work is no obstacle.
	if len(d) > 0 && !upToDate {
		if !fastForward {
			return fmt.Errorf("uncommitted knowledge changes %v: commit them on a sync/ branch first", d)
		}
		accepted, err = acceptPublished(o.vault, head, upstream, d)
		if err != nil {
			return err
		}
	}
	res := map[string]any{"cleanup": cleanup, "branch": branch, "base": o.base}
	switch {
	case upToDate:
		res["status"] = "up-to-date"
	case fastForward:
		if _, e := git(o.vault, "merge", "--ff-only", remote); e != nil {
			// Put back the accepted files; their bytes are the incoming ones.
			restoreAccepted(o.vault, upstream, accepted)
			return e
		}
		res["status"] = "fast-forwarded"
		res["accepted_local"] = accepted
	default:
		theirs := filesBetween(o.vault, mb, remote)
		ours := filesBetween(o.vault, mb, "HEAD")
		both := []string{}
		for f := range ours {
			if theirs[f] {
				both = append(both, f)
			}
		}
		sort.Strings(both)
		res["status"] = "diverged"
		res["changed_on_both_sides"] = both
		res["next"] = "rebase this branch onto " + remote + "; for each file changed on both sides re-apply this run's facts onto the upstream note, commit, re-run the gates and get the merged meaning reviewed"
		if branch == o.base {
			res["next"] = "move local commits to a sync/ branch (git switch -c sync/<slug>), reset " + o.base + " to " + remote + ", then rebase the sync branch and review the merged meaning"
		}
	}
	return emit(out, res)
}

// acceptPublished lets a fast-forward through local edits that already equal the
// incoming state: a changed or new file with the incoming bytes, or a deletion the
// remote also made. It resets those paths to HEAD so Git can move them. A dirty path
// the fast-forward touches with any other content refuses the pull; untouched ones stay.
func acceptPublished(vault, head, upstream string, dirtyPaths []string) ([]string, error) {
	incoming := map[string]bool{}
	changed, err := diffPaths(vault, head, upstream)
	if err != nil {
		return nil, err
	}
	for _, path := range changed {
		incoming[path] = true
	}
	files, err := pendingFiles(vault)
	if err != nil {
		return nil, err
	}
	staged := map[string]bool{}
	for _, file := range files {
		staged[file.path] = staged[file.path] || file.staged
	}
	accept, refuse := []string{}, []string{}
	for _, path := range dirtyPaths {
		if !incoming[path] {
			continue
		}
		// Resetting a staged path would discard its index content.
		if staged[path] {
			refuse = append(refuse, path)
			continue
		}
		want, _ := git(vault, "rev-parse", "--verify", "--quiet", upstream+":"+path)
		full := filepath.Join(vault, filepath.FromSlash(path))
		info, statErr := os.Lstat(full)
		switch {
		case errors.Is(statErr, fs.ErrNotExist) && want == "":
			accept = append(accept, path)
		case statErr == nil && info.Mode().IsRegular() && want != "":
			got, err := git(vault, "hash-object", "--", path)
			if err != nil {
				return nil, err
			}
			if got == want {
				accept = append(accept, path)
			} else {
				refuse = append(refuse, path)
			}
		default:
			refuse = append(refuse, path)
		}
	}
	if len(refuse) > 0 {
		return nil, fmt.Errorf("uncommitted knowledge changes %v differ from the incoming files or are staged: commit them on a sync/ branch first", refuse)
	}
	for _, path := range accept {
		if _, err := git(vault, "cat-file", "-e", head+":"+path); err == nil {
			_, err = git(vault, "--literal-pathspecs", "checkout", head, "--", path)
			if err != nil {
				return nil, err
			}
		} else if err := os.Remove(filepath.Join(vault, filepath.FromSlash(path))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return accept, nil
}

func restoreAccepted(vault, upstream string, paths []string) {
	for _, path := range paths {
		if _, err := git(vault, "cat-file", "-e", upstream+":"+path); err == nil {
			_, _ = git(vault, "--literal-pathspecs", "restore", "--source="+upstream, "--worktree", "--", path)
		} else {
			_ = os.Remove(filepath.Join(vault, filepath.FromSlash(path)))
		}
	}
}

// prune previews or removes full drafts left by kos versions before lite drafts.
func prune(o opts, out io.Writer) error {
	dir, err := git(o.vault, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	report, err := sweepRuns(o.vault, filepath.Join(dir, "kos-sync"), map[string]string{}, !o.apply)
	if err != nil {
		return err
	}
	return emit(out, map[string]any{"applied": o.apply, "cleanup": report})
}
