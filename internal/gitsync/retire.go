package gitsync

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type retireEntry struct {
	Name   string `json:"name"`
	Action string `json:"action"`
	Reason string `json:"reason"`
	Remote string `json:"remote,omitempty"`
}

// retireRuns removes lite runs whose candidate is published and whose draft holds
// nothing the candidate lacks, with their local branch and, while it still points
// at the candidate, their branch on origin. It runs after a fetch, under the sync lock. Runs with
// a full draft from an older kos are only reported. Any doubt keeps the run.
func retireRuns(vault, store string) []retireEntry {
	report := []retireEntry{}
	entries, err := os.ReadDir(store)
	if err != nil {
		return report
	}
	bases := map[string]string{}
	for _, entry := range entries {
		name, parkedHead := entry.Name(), ""
		if rest, ok := strings.CutPrefix(name, parkedPrefix); ok {
			parkedHead, name, _ = strings.Cut(rest, "-")
			if !validOID(parkedHead) {
				continue
			}
		}
		if !entry.IsDir() || !slugRE.MatchString(name) {
			continue
		}
		action, reason, remote := retireRun(vault, store, name, parkedHead, bases)
		report = append(report, retireEntry{name, action, reason, remote})
	}
	return report
}

// parkedPrefix marks a run moved out of its live path while it is retired, so a
// command that opens the run by name cannot write into it. The parked name
// (.retiring-<head>-<name>) records the candidate, so an interrupted retirement
// resumes with the same checks even after its branch was deleted.
const parkedPrefix = ".retiring-"

func retireRun(vault, store, name, parkedHead string, bases map[string]string) (string, string, string) {
	live := filepath.Join(store, name)
	dir := live
	if parkedHead != "" {
		dir = filepath.Join(store, parkedPrefix+parkedHead+"-"+name)
	}
	var r prRun
	body, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil || json.Unmarshal(body, &r) != nil || !validOID(r.Base) {
		return "kept", "unreadable run metadata", ""
	}
	if r.legacy() {
		return "kept", "full draft from a kos version before 0.22.42; check it and delete it by hand", ""
	}
	base, ok := bases[r.BaseBranch]
	if !ok {
		base, _ = git(vault, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+r.BaseBranch+"^{commit}")
		bases[r.BaseBranch] = base
	}
	if base == "" {
		return "kept", "remote base unavailable", ""
	}
	ref := "refs/heads/sync/" + name
	details, err := gitOutput(vault, "for-each-ref", "--format=%(objectname)%00%(worktreepath)", ref)
	if err != nil {
		return "kept", "could not read the candidate branch", ""
	}
	head, hasRef := parkedHead, details != ""
	if hasRef {
		fields := strings.Split(strings.TrimSuffix(details, "\n"), "\x00")
		switch {
		case len(fields) != 2 || !validOID(fields[0]):
			return "kept", "candidate branch unreadable", ""
		case fields[1] != "":
			return "kept", "candidate branch is checked out in a worktree", ""
		case parkedHead != "" && fields[0] != parkedHead:
			return "kept", "branch reused since the run was parked; parked copy left in place", ""
		}
		head = fields[0]
	} else if parkedHead == "" {
		return "kept", "candidate branch missing", ""
	}
	if head == r.Base {
		return "kept", "no checkpoint yet", ""
	}
	if !published(vault, r.Base, head, base) {
		return "kept", "candidate not in the remote base", ""
	}
	if reason := draftPending(vault, head, filepath.Join(dir, "draft"), r.Opened); reason != "" {
		return restore(dir, live, reason)
	}
	if parkedHead == "" {
		park := filepath.Join(store, parkedPrefix+head+"-"+name)
		if _, err := os.Lstat(park); !errors.Is(err, fs.ErrNotExist) {
			return "kept", "a previous retirement of this candidate is pending", ""
		}
		if err := os.Rename(live, park); err != nil {
			return "kept", "could not park the run for removal", ""
		}
		dir = park
		// Re-check after parking: a write that landed before the move is kept.
		if reason := draftPending(vault, head, filepath.Join(dir, "draft"), r.Opened); reason != "" {
			return restore(dir, live, reason)
		}
	}
	if hasRef {
		if _, err := git(vault, "update-ref", "--no-deref", "-d", ref, head); err != nil {
			return restore(dir, live, "candidate branch moved")
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return "incomplete", "branch removed; parked draft could not be removed", deleteRemoteCandidate(vault, name, head)
	}
	return "deleted", "candidate published and draft fully checkpointed", deleteRemoteCandidate(vault, name, head)
}

// deleteRemoteCandidate removes origin's sync/<name> after its run is retired, only
// while the remote branch still points at the published candidate, so the push
// cannot drop a commit the base lacks. A moved or unreadable branch is kept.
func deleteRemoteCandidate(vault, name, head string) string {
	ref := "refs/heads/sync/" + name
	out, err := git(vault, "ls-remote", "--heads", "origin", ref)
	if err != nil {
		return "kept: could not read the remote branch"
	}
	tip := ""
	for _, line := range strings.Split(out, "\n") {
		if oid, got, ok := strings.Cut(line, "\t"); ok && got == ref {
			tip = oid
		}
	}
	switch {
	case tip == "":
		return "absent"
	case tip != head:
		return "kept: remote branch differs from the published candidate"
	}
	if _, err := git(vault, "push", "--quiet", "--force-with-lease="+ref+":"+head, "origin", ":"+ref); err != nil {
		return "kept: could not delete the remote branch"
	}
	return "deleted"
}

func restore(dir, live, reason string) (string, string, string) {
	if _, err := os.Lstat(live); dir != live && errors.Is(err, fs.ErrNotExist) {
		if err := os.Rename(dir, live); err != nil {
			return "kept", reason + "; left parked as " + filepath.Base(dir), ""
		}
	}
	return "kept", reason, ""
}

// published: the candidate is in the remote base, or every path it changed has the
// candidate's exact state at the remote tip (a squash or rebase merge).
func published(vault, pinned, head, base string) bool {
	if _, err := git(vault, "merge-base", "--is-ancestor", head, base); err == nil {
		return true
	}
	paths, err := diffPaths(vault, pinned, head)
	if err != nil || len(paths) == 0 {
		return false
	}
	for _, path := range paths {
		want, err1 := blobState(vault, head, path)
		got, err2 := blobState(vault, base, path)
		if err1 != nil || err2 != nil || want != got {
			return false
		}
	}
	return true
}

// blobState returns "mode oid" for a path, "" when the commit lacks it, or an
// error when Git cannot answer; a failure never counts as a match.
func blobState(vault, rev, path string) (string, error) {
	out, err := gitOutput(vault, "--literal-pathspecs", "ls-tree", "--full-tree", rev, "--", path)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(strings.SplitN(out, "\t", 2)[0])
	if len(fields) == 3 {
		return fields[0] + " " + fields[2], nil
	}
	return "", nil
}

// draftPending reports a draft file whose bytes differ from the candidate, or any
// file or link that is not a regular file. An opened path deleted in the draft must
// also be absent from the candidate.
func draftPending(vault, head, draft string, opened []string) string {
	root, err := os.OpenRoot(draft)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ""
		}
		return "draft unreadable"
	}
	defer root.Close()
	listed, err := gitOutput(vault, append([]string{"--literal-pathspecs", "ls-tree", "-rz", "--name-only", head, "--"}, opened...)...)
	if err != nil {
		return "candidate unreadable"
	}
	for _, path := range strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00") {
		if path == "" {
			continue
		}
		if _, err := root.Lstat(filepath.FromSlash(path)); errors.Is(err, fs.ErrNotExist) {
			return "draft deleted a file the candidate still has: " + path
		}
	}
	pending := ""
	_ = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			pending = "draft unreadable"
			return fs.SkipAll
		}
		if path == "." || d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			pending = "draft holds a non-regular file: " + path
			return fs.SkipAll
		}
		body, _, err := readRegular(root, path)
		if err != nil {
			pending = "draft unreadable: " + path
			return fs.SkipAll
		}
		want, _ := git(vault, "rev-parse", "--verify", "--quiet", head+":"+path)
		got, err := indexGit(vault, os.DevNull, body, "hash-object", "--no-filters", "--stdin")
		if err != nil || want == "" || strings.TrimSpace(got) != want {
			pending = "draft has changes not in the candidate: " + path
			return fs.SkipAll
		}
		return nil
	})
	return pending
}
