package gitsync

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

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
