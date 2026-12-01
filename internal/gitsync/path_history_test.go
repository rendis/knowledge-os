package gitsync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryCoversOnlyPublishedPathStatesAndDeletions(t *testing.T) {
	v := vault(t)
	head := func() string {
		t.Helper()
		id, err := git(v, "rev-parse", "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	commit := func(msg string) {
		t.Helper()
		run(t, v, "add", "-A")
		run(t, v, "commit", "-qm", msg)
	}
	run(t, v, "branch", "side")
	for _, p := range []string{"never-deleted", "side-deletion", "deleted-and-restored"} {
		write(t, v, p, "published at pin")
	}
	write(t, v, "shape/child", "published at pin")
	commit("pin")
	pinned := head()
	run(t, v, "switch", "-q", "side")
	write(t, v, "side-deletion", "side branch state")
	commit("add on side branch")
	side, err := loadTree(v, head())
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, "rm", "-q", "side-deletion")
	commit("delete on side branch")
	sideTip := head()

	run(t, v, "switch", "-q", "main")
	run(t, v, "merge", "-q", "--no-ff", "--no-commit", "side")
	// Merge resolution publishes a path not present in either parent.
	const literal = "notes/odd [x].md"
	write(t, v, literal, "merge resolution")
	run(t, v, "rm", "-q", "deleted-and-restored", "shape/child")
	write(t, v, "shape", "regular file replacing the directory")
	commit("merge resolution")
	middle, err := loadTree(v, head())
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, "rm", "-q", literal, "shape")
	write(t, v, "shape/child", "published at pin")
	write(t, v, "deleted-and-restored", "published at pin")
	commit("restore endpoint")
	remote := head()

	h := newPathHistory(v, pinned, remote)
	check := func(h *pathHistory, wanted gitTree, want bool) {
		t.Helper()
		got, err := h.covers(wanted)
		if err != nil || got != want {
			t.Fatalf("covers(%v) = %v, %v; want %v", wanted, got, err, want)
		}
	}
	check(h, gitTree{literal: middle[literal], "notes": {mode: "040000"}, "side-deletion": side["side-deletion"]}, true)
	check(h, gitTree{"deleted-and-restored": {}, "side-deletion": {}, "shape/child": {}}, true)
	check(h, gitTree{"never-deleted": {}}, false) // The side fork never had this file.
	check(h, gitTree{"notes/odd x.md": middle[literal]}, false)
	check(h, gitTree{literal: {mode: "100755", oid: middle[literal].oid}}, false)
	check(newPathHistory(v, sideTip, pinned), gitTree{literal: middle[literal]}, false)
}

func TestHistoryMissingBlobDoesNotProveDeletion(t *testing.T) {
	v := vault(t)
	const path = "00-Home.md"
	pinned, _ := git(v, "rev-parse", "HEAD")
	write(t, v, path, "intermediate historical blob")
	run(t, v, "commit", "-qam", "intermediate")
	blob, err := git(v, "rev-parse", "HEAD:"+path)
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, "restore", "--source=HEAD^", "--", path)
	run(t, v, "commit", "-qam", "restore endpoint")
	remote, _ := git(v, "rev-parse", "HEAD")
	// Only this synthetic repository's intermediate blob is removed.
	if err := os.Remove(filepath.Join(v, ".git", "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	h := newPathHistory(v, pinned, remote)
	for _, wanted := range []gitTree{{path: {}}, {path: {mode: "100644", oid: blob}}} {
		if got, err := h.covers(wanted); got {
			t.Fatalf("missing object accepted for %v (err %v)", wanted, err)
		}
	}
}
