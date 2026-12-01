package gitsync

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gofrs/flock"
)

func TestDraftCoverageUsesRawGitObjects(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			v := t.TempDir()
			run(t, v, "init", "-q", "--object-format="+format)
			write(t, v, ".gitattributes", "note text eol=crlf\n")
			write(t, v, "note", "one\ntwo\n")
			write(t, v, "dir/file", "\x00binary\xff")
			write(t, v, "dir/copy", "\x00binary\xff")
			if err := os.Symlink(filepath.Join("dir", "file"), filepath.Join(v, "link")); err != nil {
				t.Fatal(err)
			}
			run(t, v, "add", ".")
			run(t, v, "update-index", "--chmod=+x", "dir/file")
			run(t, v, "commit", "-qm", "base")

			base, err := loadTree(v, "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			coverage := pathCoverage{pinned: base, remote: base, oidLength: len(base["note"].oid)}
			draft := t.TempDir()
			if err := exportCommit(v, "HEAD", draft); err != nil {
				t.Fatal(err)
			}
			check := func(dir string, want bool) {
				t.Helper()
				if got, err := coverage.draftProof(dir, false); err != nil || (got != "") != want {
					t.Fatalf("draftCovered(%s) = %v, %v, want %v", dir, got, err, want)
				}
			}
			check(draft, true)

			alias := filepath.Join(t.TempDir(), "alias")
			if err := os.Symlink(draft, alias); err != nil {
				t.Fatal(err)
			}
			check(alias, false)

			write(t, draft, "note", "one\r\ntwo\r\n")
			check(draft, false)
			write(t, draft, "note", "one\ntwo\n")
			if runtime.GOOS != "windows" {
				executable := filepath.Join(draft, "dir", "file")
				if err := os.Chmod(executable, 0o644); err != nil {
					t.Fatal(err)
				}
				check(draft, false)
				if err := os.Chmod(executable, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			empty := filepath.Join(draft, "empty")
			if err := os.Mkdir(empty, 0o700); err != nil {
				t.Fatal(err)
			}
			check(draft, false)
			if err := os.Remove(empty); err != nil {
				t.Fatal(err)
			}
			check(draft, true)
			link := filepath.Join(draft, "link")
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join("dir", "copy"), link); err != nil {
				t.Fatal(err)
			}
			check(draft, false)
		})
	}
}

func TestMixedTreeCoverage(t *testing.T) {
	v := t.TempDir()
	run(t, v, "init", "-q")
	write(t, v, "dir/a", "old a")
	write(t, v, "dir/b", "old b")
	write(t, v, "dir/base-only", "removed upstream")
	run(t, v, "add", ".")
	run(t, v, "update-index", "--chmod=+x", "dir/a")
	run(t, v, "commit", "-qm", "pinned base")
	load := func() gitTree {
		t.Helper()
		tree, err := loadTree(v, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		return tree
	}
	base := load()
	write(t, v, "dir/a", "new a")
	write(t, v, "dir/b", "new b")
	write(t, v, "dir/remote-only", "added upstream")
	run(t, v, "rm", "-q", "dir/base-only")
	run(t, v, "add", ".")
	run(t, v, "update-index", "--chmod=-x", "dir/a")
	run(t, v, "commit", "-qm", "fetched base")
	remote := load()

	// Keep the original a and the new b, with both one-sided files absent.
	run(t, v, "restore", "--source=HEAD^", "--staged", "--worktree", "--", "dir/a")
	run(t, v, "rm", "-q", "dir/remote-only")
	run(t, v, "commit", "-qm", "mixed paths")
	coverage := pathCoverage{pinned: base, remote: remote, oidLength: len(base["dir/a"].oid)}
	if proof, err := coverage.proof(load(), false); err != nil || proof == "" {
		t.Fatal("each mixed candidate path matches a reference")
	}
	draft := t.TempDir()
	if err := exportCommit(v, "HEAD", draft); err != nil {
		t.Fatal(err)
	}
	checkDraft := func(allowMissing, want bool) {
		t.Helper()
		if got, err := coverage.draftProof(draft, allowMissing); err != nil || (got != "") != want {
			t.Fatalf("draftCovered(allowMissing=%v) = %v, %v, want %v", allowMissing, got, err, want)
		}
	}
	checkDraft(false, true)
	if runtime.GOOS != "windows" {
		// The bytes are present in the pinned base and the mode in the fetched
		// base, but neither has this path in this state.
		if err := os.Chmod(filepath.Join(draft, "dir", "a"), 0o644); err != nil {
			t.Fatal(err)
		}
		checkDraft(false, false)
	}
	run(t, v, "update-index", "--chmod=-x", "dir/a")
	run(t, v, "commit", "-qm", "mode without matching bytes")
	if proof, err := coverage.proof(load(), false); err != nil || proof != "" {
		t.Fatal("mode and content must match the same reference")
	}
	run(t, v, "rm", "--cached", "-q", "dir/a")
	run(t, v, "commit", "-qm", "unpublished deletion")
	if proof, err := coverage.proof(load(), false); err != nil || proof != "" {
		t.Fatal("candidate deletion of a path in both references must be preserved")
	}
	if err := os.Remove(filepath.Join(draft, "dir", "a")); err != nil {
		t.Fatal(err)
	}
	checkDraft(false, false)
	checkDraft(true, true)
	write(t, draft, "dir/b", "third version")
	checkDraft(true, false)
}

func TestSweepKeepsDraftWhenPinnedBlobIsMissing(t *testing.T) {
	v := vault(t)
	withOrigin(t, v)
	start := syncResult(t, v, "start", "--name", "missing-blob")
	head := start["head"].(string)
	draft := start["draft"].(string)
	oid, err := git(v, "rev-parse", head+":00-Home.md")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(v, ".git", "objects", oid[:2], oid[2:])); err != nil {
		t.Fatal(err)
	}
	report, err := sweepRuns(v, filepath.Dir(filepath.Dir(draft)), map[string]string{"main": head}, false)
	if err != nil || len(report) != 1 || report[0].Action != "kept" {
		t.Fatalf("unavailable base was trusted: %v, %v", report, err)
	}
	if _, err = os.Stat(filepath.Join(draft, "00-Home.md")); err != nil {
		t.Fatal(err)
	}
}

func TestDraftCoverageIgnoresOnlyIdleCaseLocks(t *testing.T) {
	v := t.TempDir()
	run(t, v, "init", "-q")
	write(t, v, "note", "one\n")
	run(t, v, "add", ".")
	run(t, v, "commit", "-qm", "base")
	base, err := loadTree(v, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	coverage := pathCoverage{pinned: base, remote: base, oidLength: len(base["note"].oid)}
	draft := t.TempDir()
	if err := exportCommit(v, "HEAD", draft); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		if got, err := coverage.draftProof(draft, false); err != nil || (got != "") != want {
			t.Fatalf("draftProof = %q, %v, want covered=%v", got, err, want)
		}
	}
	lockPath := filepath.Join(draft, ".investigations", ".locks", strings.Repeat("ab", 32)+".lock")
	write(t, draft, filepath.ToSlash(lockPath[len(draft)+1:]), "")
	check(true)

	held := flock.New(lockPath)
	if ok, err := held.TryLock(); err != nil || !ok {
		t.Fatal(err)
	}
	check(false)
	if err := held.Unlock(); err != nil {
		t.Fatal(err)
	}

	write(t, draft, ".investigations/.locks/other.lock", "")
	check(false)
	if err := os.Remove(filepath.Join(draft, ".investigations", ".locks", "other.lock")); err != nil {
		t.Fatal(err)
	}
	write(t, draft, ".investigations/case/investigation.md", "pending work\n")
	check(false)
}
