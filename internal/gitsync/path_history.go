package gitsync

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

type historicalState struct {
	path string
	treeEntry
}

type pathHistory struct {
	vault, pinned, remote string
	// Each rev-list row holds one commit in the range and its actual parents.
	commits [][]string
	cache   map[historicalState]bool
}

func newPathHistory(vault, pinned, remote string) *pathHistory {
	return &pathHistory{vault: vault, pinned: pinned, remote: remote, cache: make(map[historicalState]bool)}
}

func (h *pathHistory) covers(wanted gitTree) (bool, error) {
	var paths []string
	for path, state := range wanted {
		if !validPRPath(path) {
			return false, fmt.Errorf("invalid historical path %q", path)
		}
		if found, known := h.cache[historicalState{path, state}]; known {
			if !found {
				return false, nil
			}
		} else {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return true, nil
	}
	if h.commits == nil {
		if err := h.readRange(); err != nil {
			return false, err
		}
	}
	// Bound both the ls-tree command line (including on Windows) and the
	// number of commit:path requests in one cat-file batch.
	for len(paths) > 0 {
		pending := make(gitTree)
		for size := 0; len(paths) > 0 && size < 8000 && len(pending) < 128; {
			p := paths[0]
			paths = paths[1:]
			pending[p] = wanted[p]
			size += len(p) + 1
		}
		for commits := range slices.Chunk(h.commits, 32) {
			if err := h.searchBatch(commits, pending); err != nil {
				return false, err
			}
			if len(pending) == 0 {
				break
			}
		}
		if len(pending) != 0 {
			for path, state := range pending {
				h.cache[historicalState{path, state}] = false
			}
			return false, nil
		}
	}
	return true, nil
}

func (h *pathHistory) readRange() error {
	if !validOID(h.pinned) || !validOID(h.remote) {
		return errors.New("expected immutable commit IDs for historical coverage")
	}
	cmd := exec.Command("git", "--no-replace-objects", "-C", h.vault, "merge-base", "--is-ancestor", h.pinned, h.remote)
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			h.commits = [][]string{}
			return nil
		}
		return fmt.Errorf("verify historical range: %w", err)
	}
	// No pathspec or history simplification: a side branch can inherit a
	// wanted file without ever touching it, and merges can write new content.
	out, err := gitOutput(h.vault, "--no-replace-objects", "rev-list", "--parents", h.pinned+".."+h.remote)
	if err != nil {
		return err
	}
	commits := [][]string{}
	for line := range strings.Lines(out) {
		ids := strings.Fields(line)
		for _, id := range ids {
			if !validOID(id) {
				return errors.New("invalid historical commit ID")
			}
		}
		if len(ids) == 0 {
			return errors.New("empty historical commit record")
		}
		commits = append(commits, ids)
	}
	h.commits = commits
	return nil
}

type historyObject struct{ oid, kind string }

// cat-file screens many commit:path pairs in one process and checks object
// existence. Its "missing" result alone cannot distinguish an absent path
// from a missing object, and its object type does not prove executable mode.
func (h *pathHistory) searchBatch(commits [][]string, pending gitTree) error {
	objects := make(map[string]historyObject)
	var queries []string
	for _, ids := range commits {
		for path, want := range pending {
			revs := ids[:1]
			if want.mode == "" {
				revs = ids // An actual deletion needs a parent in which the path existed.
			}
			for _, rev := range revs {
				q := rev + ":" + path
				if _, seen := objects[q]; !seen {
					objects[q] = historyObject{}
					queries = append(queries, q)
				}
			}
		}
	}
	cmd := exec.Command("git", "--no-replace-objects", "-C", h.vault, "cat-file", "--batch-check")
	cmd.Stdin = strings.NewReader(strings.Join(queries, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("inspect historical objects: %w", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(queries) {
		return errors.New("incomplete historical object response")
	}
	for i, q := range queries {
		if lines[i] == q+" missing" {
			continue
		}
		fields := strings.Fields(lines[i])
		if len(fields) != 3 || !validOID(fields[0]) {
			return fmt.Errorf("invalid historical object response for %q", q)
		}
		objects[q] = historyObject{fields[0], fields[1]}
	}

	for _, ids := range commits {
		var candidates []string
		for path, want := range pending {
			object := objects[ids[0]+":"+path]
			switch want.mode {
			case "":
				if object.oid == "" && slices.ContainsFunc(ids[1:], func(parent string) bool {
					return objects[parent+":"+path].oid != ""
				}) {
					candidates = append(candidates, path)
				}
			case "040000":
				if object.kind == "tree" {
					candidates = append(candidates, path)
				}
			default:
				if object.kind == "blob" && object.oid == want.oid {
					candidates = append(candidates, path)
				}
			}
		}
		if len(candidates) == 0 {
			continue
		}
		// -t includes an explicitly requested directory even when another
		// requested path descends into it. Never expand wildcard characters.
		args := []string{"--no-replace-objects", "--literal-pathspecs", "ls-tree", "--full-tree", "--no-abbrev", "-tz", ids[0], "--"}
		listing, err := gitOutput(h.vault, append(args, candidates...)...)
		if err != nil {
			return err
		}
		tree, err := parseTreeListing(listing)
		if err != nil {
			return err
		}
		for _, path := range candidates {
			want := pending[path]
			if want.matches(tree[path]) {
				h.cache[historicalState{path, want}] = true
				delete(pending, path)
			}
		}
	}
	return nil
}
