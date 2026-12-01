package gitsync

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func syncResult(t *testing.T, v, command string, args ...string) map[string]any {
	t.Helper()
	res, err := call(t, append([]string{command, "--vault", v}, args...)...)
	if err != nil {
		t.Fatalf("sync %s %v: %v (%v)", command, args, err, res)
	}
	return res
}

// Check both the reported action and its effects on the run directory and ref.
func checkRunCleanup(t *testing.T, v string, result map[string]any, name, action, branchAction, remainingHead string) {
	t.Helper()
	matches := 0
	for _, item := range asList(result["cleanup"]) {
		entry, ok := item.(map[string]any)
		if !ok || entry["name"] != name {
			continue
		}
		matches++
		if reason, ok := entry["reason"].(string); !ok || reason == "" || entry["action"] != action || entry["branch_action"] != branchAction {
			t.Errorf("cleanup for %s: got %v, want draft %s and branch %s with reason", name, entry, action, branchAction)
		}
	}
	if matches != 1 {
		t.Errorf("got %d cleanup entries for %s, want 1: %v", matches, name, result)
	}
	dir, statErr := os.Stat(filepath.Join(v, ".git", "kos-sync", name))
	ref, err := git(v, "for-each-ref", "--format=%(objectname)", "refs/heads/sync/"+name)
	if err != nil {
		t.Fatal(err)
	}
	if action == "deleted" {
		if !os.IsNotExist(statErr) {
			t.Errorf("run %s remains: dir error=%v, ref=%q", name, statErr, ref)
		}
	} else if statErr != nil || !dir.IsDir() {
		t.Errorf("draft %s was not preserved: %v", name, statErr)
	}
	if ref != remainingHead {
		t.Errorf("ref %s: got %q, want %q", name, ref, remainingHead)
	}
}

func TestPullCleansReviewedMergedPR(t *testing.T) {
	v := vault(t)
	origin := withOrigin(t, v)
	const name = "sales"
	const note = "10-Sistemas/Sales.md"
	started := syncResult(t, v, "start", "--name", name)
	if entries, ok := started["cleanup"].([]any); !ok || len(entries) != 0 {
		t.Errorf("first start should report an empty cleanup array: %v", started)
	}
	draft := started["draft"].(string)
	write(t, draft, note, "---\ntipo: sistema\n---\n# Sales\n\nSistema de ventas y devoluciones.\n")
	head := syncResult(t, v, "commit", "--name", name, "--path", note, "--message", "docs: update sales")["head"].(string)
	syncResult(t, v, "review", "--name", name, "--head", head, "--verdict", "accept", "--reviewer", "tester")
	finished := syncResult(t, v, "finish", "--name", name)
	run(t, v, "push", "-q", "origin", finished["push_refspec"].(string))
	writer := t.TempDir()
	run(t, writer, "clone", "-q", origin, ".")
	run(t, writer, "merge", "--no-ff", "--no-edit", "origin/sync/"+name)
	run(t, writer, "push", "-q", "origin", "main")

	preview := syncResult(t, v, "pull", "--dry-run")
	if preview["dry_run"] != true || preview["base"] != "main" {
		t.Fatalf("wrong pull preview: %v", preview)
	}
	checkRunCleanup(t, v, preview, name, "would_delete", "would_delete", finished["head"].(string))
	if got, err := git(v, "rev-parse", "HEAD"); err != nil || got != started["base_commit"] {
		t.Fatalf("dry run moved the checkout: %q, %v", got, err)
	}
	result := syncResult(t, v, "pull")
	if result["status"] != "fast-forwarded" {
		t.Fatalf("pull failed to retrieve merged PR: %v", result)
	}
	checkRunCleanup(t, v, result, name, "deleted", "deleted", "")
	if got, err := git(origin, "rev-parse", "refs/heads/sync/"+name); err != nil || got != finished["head"] {
		t.Fatalf("remote PR branch changed: %q, %v", got, err)
	}
}

func TestPullPreservesUncheckpointedDraftChanges(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		remove     bool
	}{
		{"edited", "10-Sistemas/Sales.md", false},
		{"deleted", "00-Home.md", true},
		{"untracked", "investigations/pending.txt", false},
		{"ignored", "scratch/pending.txt", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := vault(t)
			write(t, v, ".gitignore", "/scratch/\n")
			run(t, v, "add", ".gitignore")
			run(t, v, "commit", "-qm", "ignore scratch files")
			origin := withOrigin(t, v)
			started := syncResult(t, v, "start", "--name", tc.name)
			draft := started["draft"].(string)
			head := started["head"].(string)
			if tc.name != "untracked" {
				const note = "10-Sistemas/Sales.md"
				write(t, draft, note, "checkpointed content\n")
				head = syncResult(t, v, "commit", "--name", tc.name, "--path", note, "--message", "docs: checkpoint")["head"].(string)
				run(t, origin, "fetch", "-q", v, head+":refs/heads/main")
			}
			const content = "draft-only content\n"
			path := filepath.Join(draft, tc.path)
			if tc.remove {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else {
				write(t, draft, tc.path, content)
			}
			if tc.name == "edited" {
				checkRunCleanup(t, v, syncResult(t, v, "pull", "--dry-run"), tc.name, "kept", "kept", head)
			}
			checkRunCleanup(t, v, syncResult(t, v, "pull"), tc.name, "kept", "kept", head)
			b, err := os.ReadFile(path)
			if tc.remove && !os.IsNotExist(err) || !tc.remove && (err != nil || string(b) != content) {
				t.Fatalf("draft-only change to %s lost: %q, %v", tc.path, b, err)
			}
		})
	}
}

func TestStartSweepsRunsAgainstTheirOwnRemoteBase(t *testing.T) {
	v := vault(t)
	origin := withOrigin(t, v)
	run(t, v, "switch", "-qc", "release")
	run(t, v, "push", "-q", "origin", "release")
	const note = "10-Sistemas/Sales.md"
	candidate := func(name string) string {
		t.Helper()
		draft := syncResult(t, v, "start", "--base", "release", "--name", name)["draft"].(string)
		write(t, draft, note, name+"\n")
		return syncResult(t, v, "commit", "--name", name, "--path", note, "--message", name)["head"].(string)
	}
	merged := candidate("merged")
	open := candidate("open")

	// Change both bases directly on origin so neither remote-tracking ref is fresh.
	// The open candidate is on main but has not reached its own release base.
	run(t, origin, "fetch", "-q", v, merged+":refs/heads/release", open+":refs/heads/main")
	run(t, v, "switch", "-q", "main")
	run(t, v, "config", "fetch.prune", "true")
	run(t, v, "update-ref", "refs/remotes/origin/unrelated", merged)
	preview := syncResult(t, v, "start", "--name", "next", "--dry-run")
	checkRunCleanup(t, v, preview, "merged", "would_delete", "would_delete", merged)
	checkRunCleanup(t, v, preview, "open", "kept", "kept", open)
	if preview["dry_run"] != true || preview["base_commit"] != open || preview["base"] != "main" {
		t.Fatalf("preview used the wrong base: %v", preview)
	}
	if _, err := os.Lstat(filepath.Join(v, ".git", "kos-sync", "next")); !os.IsNotExist(err) {
		t.Fatalf("start preview created the new run: %v", err)
	}
	if refs, err := git(v, "for-each-ref", "refs/heads/sync/next"); err != nil || refs != "" {
		t.Fatalf("start preview created the new candidate branch: %q, %v", refs, err)
	}
	if got, err := git(v, "rev-parse", "refs/remotes/origin/unrelated"); err != nil || got != merged {
		t.Fatalf("start preview changed an unrelated tracking ref: %q, %v", got, err)
	}
	started := syncResult(t, v, "start", "--name", "next")
	checkRunCleanup(t, v, started, "merged", "deleted", "deleted", "")
	checkRunCleanup(t, v, started, "open", "kept", "kept", open)
	if started["base_commit"] != open {
		t.Fatalf("next draft did not start from current origin/main: %v", started)
	}
}

func TestDryRunRejectsUnsupportedCommandOrMissingOrigin(t *testing.T) {
	v := vault(t)
	if _, err := call(t, "start", "--vault", v, "--name", "offline", "--dry-run"); err == nil {
		t.Fatal("start preview without an origin succeeded")
	}
	if current(v) != "main" {
		t.Fatal("offline start preview switched the checkout")
	}
	if refs, err := git(v, "for-each-ref", "refs/heads/sync/offline"); err != nil || refs != "" {
		t.Fatalf("offline start preview created a branch: %q, %v", refs, err)
	}
	withOrigin(t, v)
	if _, err := call(t, "status", "--vault", v, "--dry-run"); err == nil {
		t.Fatal("status accepted the cleanup preview flag")
	}
}

func TestPullDeletesLegacyDraftWithoutReviewReceipt(t *testing.T) {
	v := vault(t)
	origin := withOrigin(t, v)
	const name = "legacy"
	const note = "10-Sistemas/Sales.md"
	draft := syncResult(t, v, "start", "--name", name)["draft"].(string)
	write(t, draft, note, "reviewed content\n")
	candidate := syncResult(t, v, "commit", "--name", name, "--path", note, "--message", "docs: update sales")
	review := syncResult(t, v, "review", "--name", name, "--head", candidate["head"].(string), "--verdict", "accept", "--reviewer", "tester")
	head := review["head"].(string)
	run(t, origin, "fetch", "-q", v, head+":refs/heads/main")

	// Earlier versions committed the receipt without writing it to the draft.
	receipt := filepath.Join(draft, review["record"].(string))
	run(t, v, "cat-file", "-e", head+":"+review["record"].(string))
	if err := os.Remove(receipt); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	checkRunCleanup(t, v, syncResult(t, v, "pull"), name, "deleted", "deleted", "")
}

func TestPullKeepsPRCheckedOutInLinkedWorktree(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	const name = "in-use"
	started := syncResult(t, v, "start", "--name", name)
	linked := t.TempDir()
	run(t, v, "worktree", "add", "-q", linked, "sync/"+name)
	checkRunCleanup(t, v, syncResult(t, v, "pull"), name, "deleted", "kept", started["head"].(string))
	if head, err := git(linked, "rev-parse", "HEAD"); err != nil || head != started["head"] || current(linked) != "sync/"+name {
		t.Fatalf("linked checkout lost its branch or HEAD: %q, %v", head, err)
	}
}

func TestPullDeletesMixedDraftAndSquashMergedBranch(t *testing.T) {
	v := vault(t)
	const name = "squashed"
	const old = "10-Sistemas/obsolete.md"
	const note = "10-Sistemas/Sales.md"
	write(t, v, old, "original note\n")
	run(t, v, "add", old)
	run(t, v, "commit", "-qm", "add old note")
	origin := withOrigin(t, v)
	started := syncResult(t, v, "start", "--name", name)
	draft := started["draft"].(string)
	write(t, draft, note, "new sales note\n")
	if err := os.Remove(filepath.Join(draft, old)); err != nil {
		t.Fatal(err)
	}
	head := syncResult(t, v, "commit", "--name", name, "--path", note, "--path", old, "--message", "docs: replace old note")["head"].(string)
	run(t, v, "push", "-q", "origin", "sync/"+name)
	writer := t.TempDir()
	run(t, writer, "clone", "-q", origin, ".")
	run(t, writer, "merge", "--squash", "origin/sync/"+name)
	write(t, writer, "00-Home.md", "new home from another author\n")
	write(t, writer, "remote-only.md", "also absent in the draft\n")
	run(t, writer, "add", "-A")
	run(t, writer, "commit", "-qm", "squash and publish")
	write(t, writer, note, "later revision of sales\n")
	run(t, writer, "commit", "-qam", "revise the published sales note")
	run(t, writer, "push", "-q", "origin", "main")
	if _, err := git(writer, "merge-base", "--is-ancestor", head, "main"); err == nil {
		t.Fatal("fixture should leave the original commit outside remote main")
	}
	// Sales matches only the historical squash. The missing obsolete note
	// matches the remote tip. Home and the absent remote-only file match the pin.
	checkRunCleanup(t, v, syncResult(t, v, "pull", "--dry-run"), name, "would_delete", "would_delete", head)
	checkRunCleanup(t, v, syncResult(t, v, "pull"), name, "deleted", "deleted", "")
}

func TestPullCleansBranchlessDraftCoveredByRemoteHistory(t *testing.T) {
	v := vault(t)
	const name = "historical"
	const note = "10-Sistemas/Sales.md"
	const removed = "10-Sistemas/Seasonal.md"
	write(t, v, removed, "first edition\n")
	run(t, v, "add", removed)
	run(t, v, "commit", "-qm", "add seasonal note before pin")
	origin := withOrigin(t, v)
	started := syncResult(t, v, "start", "--name", name)
	draft := started["draft"].(string)
	run(t, v, "update-ref", "-d", "refs/heads/sync/"+name, started["head"].(string))
	write(t, draft, note, "previously published revision\n")
	if err := os.Remove(filepath.Join(draft, removed)); err != nil {
		t.Fatal(err)
	}
	extraRun := syncResult(t, v, "start", "--name", "loose-files")
	extraDraft := extraRun["draft"].(string)
	write(t, extraDraft, note, "previously published revision\n")

	writer := t.TempDir()
	run(t, writer, "clone", "-q", origin, ".")
	loose := map[string]string{
		"evidence.json": "{\"published\":true}\n",
		"helper.sh":     "echo published\n",
		"diagram.svg":   "<svg/>\n",
	}
	store := filepath.Dir(filepath.Dir(draft))
	for path, body := range loose {
		write(t, store, path, body)
		write(t, filepath.Dir(extraDraft), path, body)
		write(t, writer, path, body)
	}
	write(t, writer, note, "previously published revision\n")
	run(t, writer, "rm", "-q", "--", removed)
	run(t, writer, "add", "-A")
	run(t, writer, "commit", "-qm", "publish the draft revision and delete seasonal note")
	write(t, writer, note, "newer revision\n")
	write(t, writer, removed, "returning seasonal note\n")
	for path := range loose {
		write(t, writer, path, "later version\n")
	}
	run(t, writer, "add", "-A")
	run(t, writer, "commit", "-qm", "revise sales and restore seasonal note")
	run(t, writer, "push", "-q", "origin", "main")

	preview := syncResult(t, v, "pull", "--dry-run")
	checkRunCleanup(t, v, preview, name, "would_delete", "absent", "")
	checkRunCleanup(t, v, preview, "loose-files", "kept", "kept", extraRun["head"].(string))
	result := syncResult(t, v, "pull")
	checkRunCleanup(t, v, result, name, "deleted", "absent", "")
	checkRunCleanup(t, v, result, "loose-files", "kept", "kept", extraRun["head"].(string))
	// Matching published bytes do not authorize deleting a file outside draft/,
	// whether it sits next to run.json or next to the run directories.
	for _, dir := range []string{store, filepath.Dir(extraDraft)} {
		for path, body := range loose {
			if b, err := os.ReadFile(filepath.Join(dir, path)); err != nil || string(b) != body {
				t.Errorf("cleanup changed loose %s in %s: %q, %v", path, dir, b, err)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(extraDraft, note)); err != nil || string(b) != "previously published revision\n" {
		t.Fatalf("cleanup changed the run containing loose files: %q, %v", b, err)
	}
}

func TestPullKeepsDraftWhenHistoricalProofIsOutOfScope(t *testing.T) {
	for _, history := range []string{"different-path", "before-pin", "unmerged-branch"} {
		t.Run(history, func(t *testing.T) {
			v := vault(t)
			const note = "10-Sistemas/Sales.md"
			const content = "draft revision requiring proof\n"
			if history == "before-pin" {
				write(t, v, note, content)
				run(t, v, "commit", "-qam", "publish before the run")
				write(t, v, note, "revision at pin\n")
				run(t, v, "commit", "-qam", "replace old content before the run")
			}
			origin := withOrigin(t, v)
			started := syncResult(t, v, "start", "--name", history)
			draft := started["draft"].(string)
			write(t, draft, note, content)
			run(t, v, "update-ref", "-d", "refs/heads/sync/"+history, started["head"].(string))
			writer := t.TempDir()
			run(t, writer, "clone", "-q", origin, ".")
			switch history {
			case "different-path":
				write(t, writer, "10-Sistemas/Other.md", content)
				run(t, writer, "add", "-A")
				run(t, writer, "commit", "-qm", "same blob elsewhere")
			case "unmerged-branch":
				run(t, writer, "switch", "-qc", "unmerged")
				write(t, writer, note, content)
				run(t, writer, "commit", "-qam", "unpublished revision")
				run(t, writer, "push", "-q", "origin", "unmerged")
				run(t, writer, "switch", "-q", "main")
			}
			write(t, writer, note, "remote tip revision\n")
			run(t, writer, "commit", "-qam", "advance main")
			run(t, writer, "push", "-q", "origin", "main")
			run(t, v, "fetch", "-q", "origin")
			checkRunCleanup(t, v, syncResult(t, v, "pull", "--dry-run"), history, "kept", "absent", "")
			checkRunCleanup(t, v, syncResult(t, v, "pull"), history, "kept", "absent", "")
			if b, err := os.ReadFile(filepath.Join(draft, note)); err != nil || string(b) != content {
				t.Fatalf("lost draft with out-of-scope proof: %q, %v", b, err)
			}
		})
	}
}

func TestPullDeletesCoveredDraftWithoutDeletingUniqueBranch(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	const name = "branch-only"
	const note = "10-Sistemas/Sales.md"
	started := syncResult(t, v, "start", "--name", name)
	draft := started["draft"].(string)
	original, err := os.ReadFile(filepath.Join(draft, note))
	if err != nil {
		t.Fatal(err)
	}
	write(t, draft, note, "only the candidate branch retains this edit\n")
	head := syncResult(t, v, "commit", "--name", name, "--path", note, "--message", "docs: candidate edit")["head"].(string)
	write(t, draft, note, string(original))
	checkRunCleanup(t, v, syncResult(t, v, "pull", "--dry-run"), name, "would_delete", "kept", head)
	checkRunCleanup(t, v, syncResult(t, v, "pull"), name, "deleted", "kept", head)
}

func TestPullCleansBranchlessDraftOnlyWhenCovered(t *testing.T) {
	for _, state := range []string{"covered", "unique"} {
		t.Run(state, func(t *testing.T) {
			v := vault(t)
			withOrigin(t, v)
			started := syncResult(t, v, "start", "--name", state)
			run(t, v, "update-ref", "-d", "refs/heads/sync/"+state, started["head"].(string))
			draft := started["draft"].(string)
			if state == "unique" {
				write(t, draft, "draft-only.md", "keep this file\n")
				checkRunCleanup(t, v, syncResult(t, v, "pull", "--dry-run"), state, "kept", "absent", "")
				checkRunCleanup(t, v, syncResult(t, v, "pull"), state, "kept", "absent", "")
				if b, err := os.ReadFile(filepath.Join(draft, "draft-only.md")); err != nil || string(b) != "keep this file\n" {
					t.Fatalf("branchless draft lost content: %q, %v", b, err)
				}
				return
			}
			checkRunCleanup(t, v, syncResult(t, v, "pull", "--dry-run"), state, "would_delete", "absent", "")
			checkRunCleanup(t, v, syncResult(t, v, "pull"), state, "deleted", "absent", "")
		})
	}
}

func TestPullResumesPartialRetirementWithoutTouchingReusedBranch(t *testing.T) {
	for _, state := range []string{"covered", "unique"} {
		t.Run(state, func(t *testing.T) {
			v := vault(t)
			withOrigin(t, v)
			const name = "retired"
			started := syncResult(t, v, "start", "--name", name)
			pinned := started["base_commit"].(string)
			const note = "10-Sistemas/Sales.md"
			write(t, v, note, "fresh remote content\n")
			run(t, v, "commit", "-qam", "publish new sales")
			run(t, v, "push", "-q", "origin", "main")
			remote, err := git(v, "rev-parse", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(started["draft"].(string))
			parked := filepath.Join(filepath.Dir(dir), ".retired-"+pinned+"-"+remote+"-"+name)
			if err := os.Rename(dir, parked); err != nil {
				t.Fatal(err)
			}
			run(t, v, "update-ref", "refs/heads/sync/"+name, remote, pinned)
			// Recovery may find metadata and some of the tree already removed.
			for _, path := range []string{"run.json", "draft/00-Home.md"} {
				if err := os.Remove(filepath.Join(parked, path)); err != nil {
					t.Fatal(err)
				}
			}
			write(t, parked, "draft/"+note, "fresh remote content\n")
			const extra = "draft/extra.txt"
			if state == "unique" {
				write(t, parked, extra, "new writer data\n")
			}
			syncResult(t, v, "pull")
			if got, err := git(v, "rev-parse", "refs/heads/sync/"+name); err != nil || got != remote {
				t.Fatalf("cleanup disturbed the reused branch: %q, %v", got, err)
			}
			if state == "unique" {
				if b, err := os.ReadFile(filepath.Join(parked, extra)); err != nil || string(b) != "new writer data\n" {
					t.Fatalf("cleanup lost the writer's file: %q, %v", b, err)
				}
			} else if _, err := os.Lstat(parked); !os.IsNotExist(err) {
				t.Fatalf("partial cleanup did not finish: %v", err)
			}
		})
	}
}

func TestPullPreservesUniqueDeletionBeforeRetirementUnlink(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	const name = "interrupted"
	started := syncResult(t, v, "start", "--name", name)
	pinned := started["base_commit"].(string)
	dir := filepath.Dir(started["draft"].(string))
	parked := filepath.Join(filepath.Dir(dir), ".retired-"+pinned+"-"+pinned+"-"+name)
	if err := os.Rename(dir, parked); err != nil {
		t.Fatal(err)
	}
	// With run.json intact, this deletion belongs to a writer. The cleaner
	// has not yet started unlinking files from the approved draft.
	const removed = "draft/00-Home.md"
	if err := os.Remove(filepath.Join(parked, removed)); err != nil {
		t.Fatal(err)
	}
	syncResult(t, v, "pull")
	preserved := parked
	if _, err := os.Stat(parked); os.IsNotExist(err) {
		preserved = dir
	}
	for _, path := range []string{"run.json", "draft/10-Sistemas/Sales.md"} {
		if _, err := os.Stat(filepath.Join(preserved, path)); err != nil {
			t.Fatalf("incomplete draft lost %s: %v", path, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(preserved, removed)); !os.IsNotExist(err) {
		t.Fatalf("cleanup changed the writer's deletion: %v", err)
	}
}

func TestPullKeepsRunStartedByAnotherSession(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	syncResult(t, v, "start", "--name", "fresh")
	cleanupGrace = time.Hour
	t.Cleanup(func() { cleanupGrace = 0 })
	pulled := syncResult(t, v, "pull")
	entries, _ := pulled["cleanup"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["action"] != "kept" {
		t.Fatalf("a run inside the grace period must be kept: %v", pulled)
	}
	dir, _ := git(v, "rev-parse", "--absolute-git-dir")
	if _, err := os.Stat(filepath.Join(dir, "kos-sync", "fresh", "draft")); err != nil {
		t.Fatal(err)
	}
}
