package gitsync

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func syncResult(t *testing.T, v, command string, args ...string) map[string]any {
	t.Helper()
	res, err := call(t, append([]string{command, "--vault", v}, args...)...)
	if err != nil {
		t.Fatalf("sync %s %v: %v (%v)", command, args, err, res)
	}
	return res
}

func draftFiles(t *testing.T, draft string) []string {
	t.Helper()
	files := []string{}
	err := filepath.WalkDir(draft, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(draft, path)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	return files
}

func TestLiteDraftHoldsOnlyOpenedFiles(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	const note = "10-Sistemas/Sales.md"
	const other = "00-Home.md"
	started := syncResult(t, v, "start", "--name", "lite", "--path", note)
	draft := started["draft"].(string)
	if got := draftFiles(t, draft); strings.Join(got, ",") != note {
		t.Fatalf("lite draft must hold only the opened note: %v", got)
	}
	// An unopened path would read as a deletion; it must be refused.
	if _, err := call(t, "commit", "--vault", v, "--name", "lite", "--path", other, "--message", "docs: home"); err == nil || !strings.Contains(err.Error(), "was not opened") {
		t.Fatalf("commit of an unopened path must fail: %v", err)
	}
	// Opening refuses to overwrite a file the author already put there.
	write(t, draft, other, "author work\n")
	if _, err := call(t, "open", "--vault", v, "--name", "lite", "--path", other); err == nil {
		t.Fatal("open overwrote an unopened file in the draft")
	}
	if b, _ := os.ReadFile(filepath.Join(draft, other)); string(b) != "author work\n" {
		t.Fatalf("open changed the author's file: %q", b)
	}
	if err := os.Remove(filepath.Join(draft, other)); err != nil {
		t.Fatal(err)
	}
	opened := syncResult(t, v, "open", "--name", "lite", "--path", other)
	if b, err := os.ReadFile(filepath.Join(draft, other)); err != nil || !strings.Contains(string(b), "# Home") {
		t.Fatalf("open must materialize the candidate file: %q, %v (%v)", b, err, opened)
	}
	write(t, draft, other, "---\ntipo: indice\n---\n# Home\n\n[[Sales]] y más.\n")
	syncResult(t, v, "commit", "--name", "lite", "--path", other, "--message", "docs: home")
	// A new file can be opened before it exists.
	const created = "10-Sistemas/Returns.md"
	syncResult(t, v, "open", "--name", "lite", "--path", created)
	write(t, draft, created, "---\ntipo: sistema\n---\n# Returns\n")
	syncResult(t, v, "commit", "--name", "lite", "--path", created, "--message", "docs: returns")
}

func TestLiteAcknowledgeKeepsPublishedEntries(t *testing.T) {
	v := vault(t)
	if _, err := call(t, "acknowledge", "--vault", v, "--repo", "SVC-a", "--commit", "abcdefabcdef", "--decision", "no-documentation-change", "--date", "2026-09-25"); err != nil {
		t.Fatal(err)
	}
	run(t, v, "add", "--", ackRel)
	run(t, v, "commit", "-qm", "ack a")
	withOrigin(t, v)
	draft := syncResult(t, v, "start", "--name", "ack")["draft"].(string)
	if got := draftFiles(t, draft); strings.Join(got, ",") != ackRel {
		t.Fatalf("the acknowledgements file must always be opened: %v", got)
	}
	syncResult(t, v, "acknowledge", "--name", "ack", "--repo", "SVC-b", "--commit", "0123456789abcdef", "--decision", "no-durable-node", "--date", "2026-09-25")
	head := syncResult(t, v, "commit", "--name", "ack", "--path", ackRel, "--message", "chore: ack b")["head"].(string)
	body, err := git(v, "show", head+":"+ackRel)
	if err != nil || !strings.Contains(body, `"SVC-a"`) || !strings.Contains(body, `"SVC-b"`) {
		t.Fatalf("acknowledge dropped a published entry: %q, %v", body, err)
	}
}

// publishLite runs a lite PR to the remote and merges it there with merge style.
func publishLite(t *testing.T, v, origin, name, note, content, style string) (draft, head string) {
	t.Helper()
	draft = syncResult(t, v, "start", "--name", name, "--path", note)["draft"].(string)
	write(t, draft, note, content)
	head = syncResult(t, v, "commit", "--name", name, "--path", note, "--message", "docs: "+name)["head"].(string)
	syncResult(t, v, "review", "--name", name, "--head", head, "--verdict", "accept", "--reviewer", "tester")
	finished := syncResult(t, v, "finish", "--name", name)
	head = finished["head"].(string)
	run(t, v, "push", "-q", "origin", finished["push_refspec"].(string))
	writer := t.TempDir()
	run(t, writer, "clone", "-q", origin, ".")
	run(t, writer, "config", "user.name", "w")
	run(t, writer, "config", "user.email", "w@w")
	if style == "squash" {
		run(t, writer, "merge", "--squash", "origin/sync/"+name)
		run(t, writer, "commit", "-qm", "squash "+name)
	} else {
		run(t, writer, "merge", "--no-ff", "--no-edit", "origin/sync/"+name)
	}
	run(t, writer, "push", "-q", "origin", "main")
	return draft, head
}

func liteEntry(t *testing.T, res map[string]any, name string) map[string]any {
	t.Helper()
	for _, item := range asList(res["cleanup"]) {
		if entry, ok := item.(map[string]any); ok && entry["name"] == name {
			return entry
		}
	}
	t.Fatalf("no cleanup entry for %s: %v", name, res)
	return nil
}

func TestPullRetiresPublishedLiteRun(t *testing.T) {
	for _, style := range []string{"merge", "squash"} {
		t.Run(style, func(t *testing.T) {
			v := vault(t)
			origin := withOrigin(t, v)
			const note = "10-Sistemas/Sales.md"
			draft, _ := publishLite(t, v, origin, "sales", note, "---\ntipo: sistema\n---\n# Sales\n\nVentas.\n", style)
			res := syncResult(t, v, "pull")
			if entry := liteEntry(t, res, "sales"); entry["action"] != "deleted" {
				t.Fatalf("published lite run must be retired: %v", entry)
			}
			if _, err := os.Stat(filepath.Dir(draft)); !os.IsNotExist(err) {
				t.Fatalf("run directory remains: %v", err)
			}
			if refs, _ := git(v, "for-each-ref", "refs/heads/sync/sales"); refs != "" {
				t.Fatalf("candidate branch remains: %q", refs)
			}
			if entry := liteEntry(t, res, "sales"); entry["remote"] != "deleted" {
				t.Fatalf("the published remote branch must be deleted: %v", entry)
			}
			if refs, _ := git(origin, "for-each-ref", "refs/heads/sync/sales"); refs != "" {
				t.Fatalf("remote candidate branch remains: %q", refs)
			}
		})
	}
}

func TestPullHandlesRemoteCandidateBranch(t *testing.T) {
	for _, tc := range []string{"absent", "moved"} {
		t.Run(tc, func(t *testing.T) {
			v := vault(t)
			origin := withOrigin(t, v)
			const note = "10-Sistemas/Sales.md"
			_, head := publishLite(t, v, origin, "sales", note, "---\ntipo: sistema\n---\n# Sales\n\nVentas.\n", "merge")
			moved := ""
			if tc == "absent" {
				run(t, origin, "update-ref", "-d", "refs/heads/sync/sales")
			} else {
				// Someone pushed a commit the base lacks after the merge.
				var err error
				moved, err = git(origin, "-c", "user.email=t@t", "-c", "user.name=t", "commit-tree", head+"^{tree}", "-p", head, "-m", "later work")
				if err != nil {
					t.Fatal(err)
				}
				run(t, origin, "update-ref", "refs/heads/sync/sales", moved)
			}
			res := syncResult(t, v, "pull")
			entry := liteEntry(t, res, "sales")
			if entry["action"] != "deleted" {
				t.Fatalf("the local run must still be retired: %v", entry)
			}
			tip, _ := git(origin, "for-each-ref", "--format=%(objectname)", "refs/heads/sync/sales")
			switch tc {
			case "absent":
				if entry["remote"] != "absent" || tip != "" {
					t.Fatalf("an already deleted remote branch must read as absent: %v %q", entry, tip)
				}
			case "moved":
				if !strings.HasPrefix(entry["remote"].(string), "kept:") || tip != moved {
					t.Fatalf("a remote branch past the candidate must be kept: %v %q", entry, tip)
				}
			}
		})
	}
}

func TestPullKeepsLiteRunWithPendingWork(t *testing.T) {
	for _, tc := range []string{"edited", "deleted", "extra", "unpublished"} {
		t.Run(tc, func(t *testing.T) {
			v := vault(t)
			origin := withOrigin(t, v)
			const note = "10-Sistemas/Sales.md"
			var draft string
			if tc == "unpublished" {
				draft = syncResult(t, v, "start", "--name", "sales", "--path", note)["draft"].(string)
				write(t, draft, note, "checkpointed\n")
				syncResult(t, v, "commit", "--name", "sales", "--path", note, "--message", "docs: sales")
			} else {
				draft, _ = publishLite(t, v, origin, "sales", note, "---\ntipo: sistema\n---\n# Sales\n\nVentas.\n", "merge")
			}
			switch tc {
			case "edited":
				write(t, draft, note, "newer, not checkpointed\n")
			case "deleted":
				if err := os.Remove(filepath.Join(draft, note)); err != nil {
					t.Fatal(err)
				}
			case "extra":
				write(t, draft, "10-Sistemas/Draft-only.md", "only here\n")
			}
			res := syncResult(t, v, "pull")
			if entry := liteEntry(t, res, "sales"); entry["action"] != "kept" {
				t.Fatalf("run with pending work must be kept: %v", entry)
			}
			if _, err := os.Stat(draft); err != nil {
				t.Fatalf("draft removed: %v", err)
			}
		})
	}
}

func TestPullAcceptsLocalEditsThatMatchIncoming(t *testing.T) {
	v := vault(t)
	origin := withOrigin(t, v)
	const note = "10-Sistemas/Sales.md"
	const added = "investigations/case/investigation.md"
	const content = "---\ntipo: sistema\n---\n# Sales\n\nPublicado.\n"
	writer := t.TempDir()
	run(t, writer, "clone", "-q", origin, ".")
	run(t, writer, "config", "user.name", "w")
	run(t, writer, "config", "user.email", "w@w")
	write(t, writer, note, content)
	write(t, writer, added, "# Case\n")
	run(t, writer, "add", "-A")
	run(t, writer, "commit", "-qm", "publish")
	run(t, writer, "push", "-q", "origin", "main")

	// The live checkout holds the same bytes as uncommitted work, plus an unrelated edit.
	write(t, v, note, content)
	write(t, v, added, "# Case\n")
	const unrelated = "00-Home.md"
	write(t, v, unrelated, "---\ntipo: indice\n---\n# Home\n\nlocal edit\n")
	res := syncResult(t, v, "pull")
	if res["status"] != "fast-forwarded" || len(asList(res["accepted_local"])) != 2 {
		t.Fatalf("matching local edits must be accepted: %v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(v, unrelated)); !strings.Contains(string(b), "local edit") {
		t.Fatalf("pull lost an unrelated local edit: %q", b)
	}
	if status, _ := git(v, "status", "--porcelain", "--", note, added); status != "" {
		t.Fatalf("accepted files must be clean after the pull: %q", status)
	}
}

func TestPullAcceptsKernelFilesThatMatchIncoming(t *testing.T) {
	v := vault(t)
	origin := withOrigin(t, v)
	const kernel = "VERSION"
	writer := t.TempDir()
	run(t, writer, "clone", "-q", origin, ".")
	run(t, writer, "config", "user.name", "w")
	run(t, writer, "config", "user.email", "w@w")
	write(t, writer, kernel, "9.9.9\n")
	run(t, writer, "add", "-A")
	run(t, writer, "commit", "-qm", "kernel update")
	run(t, writer, "push", "-q", "origin", "main")

	// kos kernel update wrote the same bytes into the live checkout before the merge.
	write(t, v, kernel, "9.9.9\n")
	res := syncResult(t, v, "pull")
	if res["status"] != "fast-forwarded" || len(asList(res["accepted_local"])) != 1 {
		t.Fatalf("a kernel file equal to the incoming one must be accepted: %v", res)
	}
	if status, _ := git(v, "status", "--porcelain", "--", kernel); status != "" {
		t.Fatalf("accepted kernel file must be clean after the pull: %q", status)
	}

	// A kernel file that differs from the incoming one refuses with a clear error.
	write(t, writer, kernel, "9.9.10\n")
	run(t, writer, "commit", "-qam", "next kernel")
	run(t, writer, "push", "-q", "origin", "main")
	write(t, v, kernel, "local\n")
	if _, err := call(t, "pull", "--vault", v); err == nil || !strings.Contains(err.Error(), "differ from the incoming") {
		t.Fatalf("a differing kernel file must refuse the pull: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(v, kernel)); string(b) != "local\n" {
		t.Fatalf("refused pull changed the local kernel file: %q", b)
	}
}

func TestPullRefusesLocalEditsThatDifferFromIncoming(t *testing.T) {
	v := vault(t)
	origin := withOrigin(t, v)
	const note = "10-Sistemas/Sales.md"
	writer := t.TempDir()
	run(t, writer, "clone", "-q", origin, ".")
	run(t, writer, "config", "user.name", "w")
	run(t, writer, "config", "user.email", "w@w")
	write(t, writer, note, "remote\n")
	run(t, writer, "commit", "-qam", "remote")
	run(t, writer, "push", "-q", "origin", "main")
	write(t, v, note, "local\n")
	before, _ := git(v, "rev-parse", "HEAD")
	if _, err := call(t, "pull", "--vault", v); err == nil || !strings.Contains(err.Error(), "differ from the incoming") {
		t.Fatalf("a differing local edit must refuse the pull: %v", err)
	}
	if after, _ := git(v, "rev-parse", "HEAD"); after != before {
		t.Fatal("refused pull moved the checkout")
	}
	if b, _ := os.ReadFile(filepath.Join(v, note)); string(b) != "local\n" {
		t.Fatalf("refused pull changed the local edit: %q", b)
	}
}

func TestPullRefusesStagedPathsEvenWhenWorktreeMatches(t *testing.T) {
	for _, tc := range []string{"modified", "added"} {
		t.Run(tc, func(t *testing.T) {
			v := vault(t)
			origin := withOrigin(t, v)
			note := "10-Sistemas/Sales.md"
			if tc == "added" {
				note = "10-Sistemas/New.md"
			}
			const incoming = "---\ntipo: sistema\n---\n# Incoming\n"
			writer := t.TempDir()
			run(t, writer, "clone", "-q", origin, ".")
			run(t, writer, "config", "user.name", "w")
			run(t, writer, "config", "user.email", "w@w")
			write(t, writer, note, incoming)
			run(t, writer, "add", "-A")
			run(t, writer, "commit", "-qm", "remote")
			run(t, writer, "push", "-q", "origin", "main")
			if tc == "modified" {
				write(t, v, note, "staged work\n")
				run(t, v, "add", "--", note)
			}
			write(t, v, note, incoming)
			if tc == "added" {
				run(t, v, "add", "--", note)
			}
			index, _ := git(v, "ls-files", "-s", "--", note)
			if _, err := call(t, "pull", "--vault", v); err == nil || !strings.Contains(err.Error(), "staged") {
				t.Fatalf("a staged path must refuse the pull: %v", err)
			}
			if after, _ := git(v, "ls-files", "-s", "--", note); after != index {
				t.Fatalf("refused pull changed the index: %q -> %q", index, after)
			}
		})
	}
}

func TestRetireKeepsBranchCheckedOutInWorktree(t *testing.T) {
	v := vault(t)
	origin := withOrigin(t, v)
	const note = "10-Sistemas/Sales.md"
	draft, head := publishLite(t, v, origin, "wt", note, "---\ntipo: sistema\n---\n# Sales\n\nVentas.\n", "merge")
	linked := filepath.Join(t.TempDir(), "linked")
	run(t, v, "worktree", "add", "-q", linked, "sync/wt")
	res := syncResult(t, v, "pull")
	if entry := liteEntry(t, res, "wt"); entry["action"] != "kept" {
		t.Fatalf("a branch checked out in a worktree must be kept: %v", entry)
	}
	if got, _ := git(v, "rev-parse", "refs/heads/sync/wt"); got != head {
		t.Fatalf("branch moved: %q", got)
	}
	if _, err := os.Stat(draft); err != nil {
		t.Fatalf("draft removed: %v", err)
	}
}

func TestOpenRegistersNewAuthorFileAndRejectsDirectories(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	if _, err := call(t, "start", "--vault", v, "--name", "dir", "--path", "10-Sistemas"); err == nil {
		t.Fatal("start accepted a directory path")
	}
	draft := syncResult(t, v, "start", "--name", "reg")["draft"].(string)
	const created = "10-Sistemas/Returns.md"
	write(t, draft, created, "---\ntipo: sistema\n---\n# Returns\n")
	syncResult(t, v, "open", "--name", "reg", "--path", created)
	syncResult(t, v, "commit", "--name", "reg", "--path", created, "--message", "docs: returns")
	// An existing candidate file under the author's copy is not silently registered.
	const existing = "10-Sistemas/Sales.md"
	write(t, draft, existing, "author version\n")
	if _, err := call(t, "open", "--vault", v, "--name", "reg", "--path", existing); err == nil {
		t.Fatal("open registered a file that shadows the candidate")
	}
}

func TestPullResumesInterruptedRetirement(t *testing.T) {
	for _, branchGone := range []bool{false, true} {
		t.Run(map[bool]string{false: "branch-present", true: "branch-deleted"}[branchGone], func(t *testing.T) {
			resumeRetirement(t, branchGone)
		})
	}
}

func resumeRetirement(t *testing.T, branchGone bool) {
	v := vault(t)
	origin := withOrigin(t, v)
	const note = "10-Sistemas/Sales.md"
	draft, head := publishLite(t, v, origin, "park", note, "---\ntipo: sistema\n---\n# Sales\n\nVentas.\n", "merge")
	runDir := filepath.Dir(draft)
	parked := filepath.Join(filepath.Dir(runDir), parkedPrefix+head+"-park")
	if err := os.Rename(runDir, parked); err != nil {
		t.Fatal(err)
	}
	if branchGone {
		run(t, v, "update-ref", "-d", "refs/heads/sync/park")
	}
	if entry := liteEntry(t, syncResult(t, v, "pull"), "park"); entry["action"] != "deleted" {
		t.Fatalf("an interrupted retirement must resume: %v", entry)
	}
	if _, err := os.Stat(parked); !os.IsNotExist(err) {
		t.Fatalf("parked run remains: %v", err)
	}
}

func TestPullUpToDateIgnoresLocalWork(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	write(t, v, "10-Sistemas/Sales.md", "local work\n")
	write(t, v, "investigations/case/investigation.md", "# Pending\n")
	if res := syncResult(t, v, "pull"); res["status"] != "up-to-date" {
		t.Fatalf("an up-to-date pull must succeed with local work: %v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(v, "10-Sistemas/Sales.md")); string(b) != "local work\n" {
		t.Fatalf("pull changed local work: %q", b)
	}
}

func TestRefusePathsThatDifferOnlyInCase(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	for _, path := range []string{"10-sistemas/sales.md", "10-Sistemas/sales.md", "10-sistemas/New.md"} {
		if _, err := call(t, "start", "--vault", v, "--name", "case-x", "--path", path); err == nil || !strings.Contains(err.Error(), "letter case") {
			t.Fatalf("start accepted %s next to 10-Sistemas/Sales.md: %v", path, err)
		}
	}
	// A case run opens a prefix; the commit still refuses a case variant.
	const existing = "investigations/case/notes.md"
	write(t, v, existing, "# Notes\n")
	write(t, v, "investigations/case/investigation.md", "# Case\n")
	run(t, v, "add", "-A")
	run(t, v, "commit", "-qm", "case")
	run(t, v, "push", "-q", "origin", "main")
	write(t, v, "investigations/case/investigation.md", "# Case edited\n")
	draft := syncResult(t, v, "start", "--name", "case-run", "--case", "case")["draft"].(string)
	write(t, draft, "investigations/case/Notes.md", "# Other\n")
	if _, err := call(t, "commit", "--vault", v, "--name", "case-run", "--path", "investigations/case/Notes.md", "--message", "x"); err == nil || !strings.Contains(err.Error(), "letter case") {
		t.Fatalf("commit accepted a case variant: %v", err)
	}
	// The exact name still works.
	syncResult(t, v, "start", "--name", "exact", "--path", "10-Sistemas/Sales.md")
}

func TestRetireReportsFullDraftFromOlderKos(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	draft := syncResult(t, v, "start", "--name", "old", "--path", "10-Sistemas/Sales.md")["draft"].(string)
	meta := filepath.Join(filepath.Dir(draft), "run.json")
	b, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(string(b), `,"opened":["90-Meta/.sync-acknowledgements.json","10-Sistemas/Sales.md"]`, "", 1)
	if legacy == string(b) {
		t.Fatalf("fixture did not drop opened: %s", b)
	}
	if err := os.WriteFile(meta, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if entry := liteEntry(t, syncResult(t, v, "pull"), "old"); entry["action"] != "kept" || !strings.Contains(entry["reason"].(string), "by hand") {
		t.Fatalf("a full draft from an older kos must be kept and reported: %v", entry)
	}
	if _, err := os.Stat(draft); err != nil {
		t.Fatalf("draft removed: %v", err)
	}
}

func TestCaseCheckCoversCaseDirectoryAndFolding(t *testing.T) {
	if foldKey("İndice") == foldKey("indice") {
		t.Fatal("dotted capital I must not fold to plain i")
	}
	if foldKey("Sales") != foldKey("sALES") || foldKey("\u212Aey") != foldKey("key") {
		t.Fatal("simple case folding must match EqualFold")
	}
	v := vault(t)
	write(t, v, "investigations/Case/investigation.md", "# Case\n")
	run(t, v, "add", "-A")
	run(t, v, "commit", "-qm", "upper case dir")
	withOrigin(t, v)
	write(t, v, "investigations/case/investigation.md", "# lower\n")
	if _, err := call(t, "start", "--vault", v, "--name", "lower-case", "--case", "case"); err == nil || !strings.Contains(err.Error(), "letter case") {
		t.Fatalf("start accepted a case directory that differs only in letter case: %v", err)
	}
}
