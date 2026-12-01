package gitsync

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gofrs/flock"
)

type treeEntry struct{ mode, oid string }
type gitTree map[string]treeEntry

// Directories represent a path type. Compare their child paths independently,
// so a directory may contain entries from both revisions.
func loadTree(vault, revision string) (gitTree, error) {
	listing, err := gitOutput(vault, "--no-replace-objects", "ls-tree", "--full-tree", "--no-abbrev", "-rtz", revision)
	if err != nil {
		return nil, err
	}
	return parseTreeListing(listing)
}

func parseTreeListing(listing string) (gitTree, error) {
	tree := make(gitTree)
	for record := range strings.SplitSeq(strings.TrimSuffix(listing, "\x00"), "\x00") {
		if record == "" {
			continue
		}
		header, path, ok := strings.Cut(record, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || !validPRPath(path) || !validOID(fields[2]) {
			return nil, fmt.Errorf("invalid Git tree entry %q", record)
		}
		if _, exists := tree[path]; exists {
			return nil, fmt.Errorf("duplicate Git tree path %q", path)
		}
		entry := treeEntry{fields[0], fields[2]}
		switch entry.mode {
		case "040000":
			entry.oid = ""
		case "100644", "100755", "120000":
		default:
			return nil, fmt.Errorf("unsupported Git mode %s for %q", entry.mode, path)
		}
		tree[path] = entry
	}
	return tree, nil
}

// A tree entry can still name a missing blob. Verify object availability
// before using the tree to retire a copy. Each shared blob is checked once.
func verifyBlobs(vault string, tree gitTree, verified map[string]bool) error {
	pending := make(map[string]bool)
	for _, entry := range tree {
		if entry.oid != "" && !verified[entry.oid] {
			pending[entry.oid] = true
		}
	}
	if len(pending) == 0 {
		return nil
	}
	var input strings.Builder
	for oid := range pending {
		input.WriteString(oid + "\n")
	}
	cmd := exec.Command("git", "--no-replace-objects", "-C", vault, "cat-file", "--batch-check=%(objecttype)")
	cmd.Stdin = strings.NewReader(input.String())
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	if string(out) != strings.Repeat("blob\n", len(pending)) {
		return fmt.Errorf("a referenced Git blob is unavailable")
	}
	for oid := range pending {
		verified[oid] = true
	}
	return nil
}

// Git records executable bits. A regular file observed on Windows can
// demonstrate its blob identity but the filesystem cannot distinguish the modes.
func (want treeEntry) matches(found treeEntry) bool {
	if want.mode == "regular" {
		return (found.mode == "100644" || found.mode == "100755") && want.oid == found.oid
	}
	return want == found
}

type pathCoverage struct {
	pinned, remote gitTree
	oidLength      int
	history        *pathHistory
}

// A nonempty proof describes why every path is reproducible. Query history
// only for states neither endpoint proves, in one set for the whole draft.
func (c pathCoverage) proof(tree gitTree, partial bool) (string, error) {
	if tree == nil {
		return "", nil
	}
	wanted := make(gitTree)
	for path, state := range tree {
		if !state.matches(c.pinned[path]) && !state.matches(c.remote[path]) {
			wanted[path] = state
		}
	}
	if !partial {
		for path := range c.pinned {
			_, atTip := c.remote[path]
			_, present := tree[path]
			if atTip && !present {
				wanted[path] = treeEntry{}
			}
		}
	}
	if len(wanted) == 0 {
		return "all path states match the recorded or fetched base", nil
	}
	if c.history == nil {
		return "", nil
	}
	covered, err := c.history.covers(wanted)
	if err != nil || !covered {
		return "", err
	}
	return "intermediate remote history covers the path states missing from both bases", nil
}

func (c pathCoverage) draftProof(draft string, partial bool) (string, error) {
	tree, err := readDraftTree(draft, c.oidLength)
	if err != nil {
		return "", err
	}
	return c.proof(tree, partial)
}

// Include empty directories, symlinks and ignored files. Never follow a draft
// symlink to obtain file content.
func readDraftTree(draft string, oidLength int) (gitTree, error) {
	info, err := os.Lstat(draft)
	if err != nil || !info.IsDir() {
		return nil, err
	}
	root, err := os.OpenRoot(draft)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return nil, err
	}
	tree := make(gitTree)
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == "." {
			return err
		}
		if !validPRPath(path) {
			return fmt.Errorf("unsupported draft path %q", path)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if skip, err := idleCaseLock(draft, path, info); err != nil || skip {
			return err
		}
		mode := info.Mode()
		if mode.IsDir() {
			tree[path] = treeEntry{mode: "040000"}
			return nil
		}
		var gitMode string
		switch {
		case mode&fs.ModeSymlink != 0:
			gitMode = "120000"
		case !mode.IsRegular():
			return fmt.Errorf("unsupported draft entry %q", path)
		case runtime.GOOS == "windows":
			gitMode = "regular"
		case mode&0o100 != 0:
			gitMode = "100755"
		default:
			gitMode = "100644"
		}
		sum, err := draftBlobID(root, filepath.FromSlash(path), info, oidLength)
		if err != nil {
			return err
		}
		tree[path] = treeEntry{gitMode, sum}
		return nil
	})
	return tree, err
}

// Hash the same raw bytes that exportCommit writes, without Git clean filters.
func draftBlobID(root *os.Root, path string, info fs.FileInfo, oidLength int) (string, error) {
	var h hash.Hash
	switch oidLength {
	case 2 * sha1.Size:
		h = sha1.New()
	case 2 * sha256.Size:
		h = sha256.New()
	default:
		return "", fmt.Errorf("unsupported Git object ID length %d", oidLength)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := root.Readlink(path)
		if err != nil {
			return "", err
		}
		target = filepath.ToSlash(target)
		fmt.Fprintf(h, "blob %d\x00%s", len(target), target)
	} else {
		f, err := root.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		opened, err := f.Stat()
		if err != nil {
			return "", err
		}
		if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
			return "", fmt.Errorf("draft path %q changed during comparison", path)
		}
		fmt.Fprintf(h, "blob %d\x00", opened.Size())
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// A case command run against the draft leaves its lock under
// .investigations/.locks (see cases.caseLock). An empty lock no process holds
// carries no author work, so it does not keep a run. Any other file under
// .investigations still counts.
func idleCaseLock(draft, path string, info fs.FileInfo) (bool, error) {
	switch {
	case path == ".investigations" || path == ".investigations/.locks":
		return info.IsDir(), nil
	case !caseLockName(path) || !info.Mode().IsRegular() || info.Size() != 0:
		return false, nil
	}
	lock := flock.New(filepath.Join(draft, filepath.FromSlash(path)))
	ok, err := lock.TryLock()
	if err != nil || !ok {
		return false, err
	}
	return true, lock.Unlock()
}

func caseLockName(path string) bool {
	name, ok := strings.CutPrefix(path, ".investigations/.locks/")
	hex, ok2 := strings.CutSuffix(name, ".lock")
	return ok && ok2 && len(hex) == 64 && strings.Trim(hex, "0123456789abcdef") == ""
}
