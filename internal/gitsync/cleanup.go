package gitsync

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"knowledge-os/internal/config"
)

type cleanupEntry struct {
	Name         string `json:"name"`
	Action       string `json:"action"`
	Reason       string `json:"reason"`
	BranchAction string `json:"branch_action"`
	BranchReason string `json:"branch_reason"`
}

type cleanupReport []cleanupEntry

// A later start or fast-forward can fail after a successful sweep.
func (report cleanupReport) reportFailure(out io.Writer, result *error) {
	if *result != nil {
		_ = emit(out, map[string]any{"cleanup": report, "error": (*result).Error()})
	}
}

// Keep concurrent kos commands from checkpointing, reusing a name or sweeping
// a run while another command owns it. The OS releases the lock on process exit.
func lockSync(vault string) (*flock.Flock, error) {
	dir, err := git(vault, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "kos-sync.lock")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("invalid sync lock")
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	lock := flock.New(path)
	// A hung command (a stalled fetch) must not block every later one forever.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 100*time.Millisecond)
	if err != nil || !ok {
		_ = lock.Close()
		return nil, errors.New("another kos sync command is running on this vault; retry when it ends")
	}
	return lock, nil
}

func validOID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// Cache the immutable trees shared by runs during this sweep.
type sweep struct {
	vault     string
	bases     map[string]string
	trees     map[string]gitTree
	blobs     map[string]bool
	histories map[[2]string]*pathHistory
	preview   bool
}

func (s *sweep) tree(oid string) (gitTree, error) {
	if tree, ok := s.trees[oid]; ok {
		return tree, nil
	}
	tree, err := loadTree(s.vault, oid)
	if err == nil {
		err = verifyBlobs(s.vault, tree, s.blobs)
	}
	if err == nil {
		s.trees[oid] = tree
	}
	return tree, err
}

func (s *sweep) coverage(pinned, base string) (pathCoverage, error) {
	original, err := s.tree(pinned)
	if err != nil {
		return pathCoverage{}, err
	}
	remote, err := s.tree(base)
	if err != nil {
		return pathCoverage{}, err
	}
	key := [2]string{pinned, base}
	history := s.histories[key]
	if history == nil {
		history = newPathHistory(s.vault, pinned, base)
		s.histories[key] = history
	}
	return pathCoverage{original, remote, len(pinned), history}, nil
}

func sweepRuns(vault, store string, bases map[string]string, dryRun bool) (cleanupReport, error) {
	report := cleanupReport{}
	info, err := os.Lstat(store)
	if errors.Is(err, fs.ErrNotExist) {
		return report, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("sync run store must be a directory")
	}
	entries, err := os.ReadDir(store)
	if err != nil {
		return nil, err
	}
	s := sweep{vault: vault, bases: bases, trees: make(map[string]gitTree), blobs: make(map[string]bool), histories: make(map[[2]string]*pathHistory), preview: dryRun}
	for _, entry := range entries {
		name := entry.Name()
		result := cleanupEntry{Name: name, Action: "kept", Reason: "unrecognized run directory", BranchAction: "kept", BranchReason: "branch not inspected"}
		dir := filepath.Join(store, name)
		switch {
		case entry.IsDir() && slugRE.MatchString(name):
			s.inspectRun(dir, &result)
		case entry.IsDir() && strings.HasPrefix(name, ".retired-"):
			parts := strings.SplitN(strings.TrimPrefix(name, ".retired-"), "-", 3)
			if len(parts) == 3 && validOID(parts[0]) && validOID(parts[1]) && slugRE.MatchString(parts[2]) {
				result.Name = parts[2]
				result.BranchReason = "retirement recovery does not own a branch"
				s.resumeRemoval(dir, parts[0], parts[1], &result)
			}
		}
		report = append(report, result)
	}
	return report, nil
}

func (s *sweep) inspectRun(dir string, result *cleanupEntry) {
	run, err := readCleanupRun(dir)
	if err != nil {
		result.Reason = err.Error()
		return
	}
	// Lite runs retire on their own after start and pull; prune owns legacy full drafts.
	if !run.legacy() {
		result.Reason = "lite run; retired automatically once published"
		return
	}
	ref := "refs/heads/sync/" + result.Name
	head := inspectBranch(s.vault, ref, result)
	base, fetched := s.bases[run.BaseBranch]
	if !fetched {
		base, _ = upstream(s.vault, run.BaseBranch)
		s.bases[run.BaseBranch] = base
	}
	if base == "" {
		result.Reason = "could not fetch the run's remote base"
		return
	}
	coverage, err := s.coverage(run.Base, base)
	if err != nil {
		result.Reason = "could not read reference trees"
		return
	}
	proof, err := coverage.draftProof(filepath.Join(dir, "draft"), false)
	if err != nil {
		result.Reason = "could not verify draft or remote history"
		return
	}
	if proof == "" {
		result.Reason = "draft contains a path state unconfirmed in the recorded base or remote history"
		return
	}
	parked := filepath.Join(filepath.Dir(dir), ".retired-"+run.Base+"-"+base+"-"+result.Name)
	if _, err := os.Lstat(parked); !errors.Is(err, fs.ErrNotExist) {
		result.Reason = "previous retirement is still pending"
		return
	}
	if head != "" {
		s.retireBranch(result, ref, head, base, coverage)
	}
	result.Reason = proof
	if s.preview {
		result.Action = "would_delete"
		return
	}

	// Decide the ref first. A crash before the rename leaves an ordinary run
	// that can be inspected again, even if its ref has already been deleted.
	if err := os.Rename(dir, parked); err != nil {
		result.Reason = "could not isolate the draft for removal"
		return
	}
	s.finishRemoval(parked, run.Base, &run, coverage, result)
}

func inspectBranch(vault, ref string, result *cleanupEntry) string {
	raw, err := gitOutput(vault, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(symref)%00%(worktreepath)", ref)
	if err != nil {
		result.BranchReason = "could not inspect branch"
		return ""
	}
	if raw == "" {
		result.BranchAction = "absent"
		result.BranchReason = "no local sync branch"
		return ""
	}
	fields := strings.Split(strings.TrimSuffix(raw, "\n"), "\x00")
	if len(fields) != 4 || fields[0] != ref || !validOID(fields[1]) || fields[2] != "" || fields[3] != "" {
		result.BranchReason = "branch is ambiguous, symbolic or checked out"
		return ""
	}
	result.BranchReason = "run is being kept"
	return fields[1]
}

func (s *sweep) retireBranch(result *cleanupEntry, ref, head, base string, coverage pathCoverage) {
	if _, err := git(s.vault, "--no-replace-objects", "merge-base", "--is-ancestor", head, base); err == nil {
		result.BranchReason = "head is in the fetched remote base"
	} else {
		candidate, err := s.tree(head)
		if err != nil {
			result.BranchReason = "could not verify candidate tree"
			return
		}
		proof, err := coverage.proof(candidate, false)
		if err != nil {
			result.BranchReason = "could not verify candidate history"
			return
		}
		if proof == "" {
			result.BranchReason = "branch contains a path state unconfirmed in the recorded base or remote history"
			return
		}
		result.BranchReason = proof
	}
	if s.preview {
		result.BranchAction = "would_delete"
		return
	}
	if _, err := git(s.vault, "update-ref", "--no-deref", "-d", ref, head); err != nil {
		result.BranchReason = "could not retire the expected branch head"
		return
	}
	result.BranchAction = "deleted"
}

// A parked copy was complete and covered before retirement. An interrupted
// recursive unlink can leave missing paths. Verify every remaining entry against
// the same immutable trees before continuing, even when the remote has moved.
func (s *sweep) resumeRemoval(dir, pinned, base string, result *cleanupEntry) {
	result.Reason = "could not verify interrupted removal"
	coverage, err := s.coverage(pinned, base)
	if err != nil {
		return
	}
	s.finishRemoval(dir, pinned, nil, coverage, result)
}

// Removing run.json commits the deletion after a complete check in the parked
// directory. Only then may a retry accept paths already unlinked by kos.
func (s *sweep) finishRemoval(dir, pinned string, expected *prRun, coverage pathCoverage, result *cleanupEntry) {
	meta := filepath.Join(dir, "run.json")
	_, err := os.Lstat(meta)
	partial := errors.Is(err, fs.ErrNotExist) && expected == nil
	if !partial {
		run, err := readCleanupRun(dir)
		if err != nil || run.Base != pinned || (expected != nil && !reflect.DeepEqual(*expected, run)) {
			result.Reason = "parked run metadata is unverifiable"
			return
		}
	} else {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) > 1 || (len(entries) == 1 && (entries[0].Name() != "draft" || !entries[0].IsDir())) {
			result.Reason = "unexpected contents in partially removed run"
			return
		}
		if len(entries) == 0 {
			result.Reason = "verified removal left an empty directory"
			s.removeCopy(dir, true, result)
			return
		}
	}
	proof, err := coverage.draftProof(filepath.Join(dir, "draft"), partial)
	if err != nil || proof == "" {
		result.Reason = "parked draft contains unverifiable content"
		if !partial && !s.preview {
			live := filepath.Join(filepath.Dir(dir), result.Name)
			if _, err := os.Lstat(live); errors.Is(err, fs.ErrNotExist) {
				if os.Rename(dir, live) == nil {
					return
				}
			}
			result.Reason += "; preserved in " + filepath.Base(dir)
		}
		return
	}
	result.Reason = proof
	s.removeCopy(dir, partial, result)
}

func (s *sweep) removeCopy(dir string, partial bool, result *cleanupEntry) {
	if s.preview {
		result.Action = "would_delete"
		return
	}
	if !partial {
		if err := os.Remove(filepath.Join(dir, "run.json")); err != nil {
			result.Reason = "could not commit the removal; parked copy preserved"
			return
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		result.Action = "incomplete"
		result.Reason = "will retry interrupted removal"
		return
	}
	result.Action = "deleted"
}

func readCleanupRun(dir string) (prRun, error) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 || entries[0].Name() != "draft" || !entries[0].IsDir() ||
		entries[1].Name() != "run.json" || !entries[1].Type().IsRegular() {
		return prRun{}, errors.New("incomplete run or unexpected files in the run directory")
	}
	return loadRunMetadata(dir)
}

func loadRunMetadata(dir string) (prRun, error) {
	var run prRun
	body, err := os.ReadFile(filepath.Join(dir, "run.json"))
	if err != nil || json.Unmarshal(body, &run) != nil || !config.ValidBranch(run.BaseBranch) || !validOID(run.Base) {
		return prRun{}, errors.New("invalid run metadata")
	}
	return run, nil
}
