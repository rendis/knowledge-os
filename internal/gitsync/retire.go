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
}

// retireRuns removes lite runs whose candidate is published and whose draft holds
// nothing the candidate lacks. It runs after a fetch, under the sync lock. Runs with
// a full legacy draft are left to sync prune. Any doubt keeps the run.
func retireRuns(vault, store string) []retireEntry {
	report := []retireEntry{}
	entries, err := os.ReadDir(store)
	if err != nil {
		return report
	}
	bases := map[string]string{}
	for _, entry := range entries {
		if !entry.IsDir() || !slugRE.MatchString(entry.Name()) {
			continue
		}
		action, reason := retireRun(vault, filepath.Join(store, entry.Name()), entry.Name(), bases)
		report = append(report, retireEntry{entry.Name(), action, reason})
	}
	return report
}

func retireRun(vault, dir, name string, bases map[string]string) (string, string) {
	var r prRun
	body, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil || json.Unmarshal(body, &r) != nil || !validOID(r.Base) {
		return "kept", "unreadable run metadata"
	}
	if r.legacy() {
		return "kept", "full legacy draft; see sync prune"
	}
	base, ok := bases[r.BaseBranch]
	if !ok {
		base, _ = git(vault, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+r.BaseBranch+"^{commit}")
		bases[r.BaseBranch] = base
	}
	if base == "" {
		return "kept", "remote base unavailable"
	}
	ref := "refs/heads/sync/" + name
	head, err := git(vault, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || head == "" {
		return "kept", "candidate branch missing"
	}
	if head == r.Base {
		return "kept", "no checkpoint yet"
	}
	if !published(vault, r.Base, head, base) {
		return "kept", "candidate not in the remote base"
	}
	if reason := draftPending(vault, head, filepath.Join(dir, "draft"), r.Opened); reason != "" {
		return "kept", reason
	}
	if _, err := git(vault, "update-ref", "--no-deref", "-d", ref, head); err != nil {
		return "kept", "candidate branch moved"
	}
	if err := os.RemoveAll(dir); err != nil {
		return "incomplete", "branch removed; draft directory could not be removed"
	}
	return "deleted", "candidate published and draft fully checkpointed"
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
		want, _ := git(vault, "rev-parse", "--verify", "--quiet", head+":"+path)
		got, _ := git(vault, "rev-parse", "--verify", "--quiet", base+":"+path)
		if want != got {
			return false
		}
	}
	return true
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
