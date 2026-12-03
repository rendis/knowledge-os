// Package secret keeps local credentials in the operating system's credential store and hands them to
// one process at a time. Vaults record only references (`namespace/VARIABLE`); values never reach a file.
package secret

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/zalando/go-keyring"
	"golang.org/x/term"
)

const Usage = `kos secret — local credentials in the OS credential store; files hold only their names

set REF [--stdin]          store a value: asked without echo, or read from a pipe with --stdin
list [NAMESPACE]           the stored references, never their values
delete REF                 remove a value and its reference
exec NAMESPACE|REF... -- COMMAND [ARGS...]
                           run COMMAND with each reference as an environment variable (its VARIABLE
                           part), in that process only; kos prints nothing of the values

REF is NAMESPACE/VARIABLE, for example ims-qa/IMS_CLIENT_SECRET. Store: macOS Keychain, Windows
Credential Manager, Linux Secret Service. Without one, kos fails: it keeps no secret in files.`

// service groups every kos item in the credential store; the account is the reference.
const service = "kos"

// Store is the credential store; go-keyring's provider by default, a fake in tests.
type Store interface {
	Set(service, user, value string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type osStore struct{}

func (osStore) Set(s, u, v string) error        { return keyring.Set(s, u, v) }
func (osStore) Get(s, u string) (string, error) { return keyring.Get(s, u) }
func (osStore) Delete(s, u string) error        { return keyring.Delete(s, u) }

var backend Store = osStore{}

// ExitError carries the exit code of the command `exec` ran.
type ExitError struct{ Code int }

func (e ExitError) Error() string { return fmt.Sprintf("command exited with code %d", e.Code) }

var (
	namespaceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	variableRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// parse splits a reference into its namespace and environment variable.
func parse(ref string) (string, string, error) {
	ns, v, ok := strings.Cut(ref, "/")
	if !ok || !namespaceRe.MatchString(ns) || !variableRe.MatchString(v) {
		return "", "", fmt.Errorf("reference %q must be NAMESPACE/VARIABLE: a lowercase namespace (a-z, 0-9, . _ -) and an environment variable name", ref)
	}
	return ns, v, nil
}

func unavailable(e error) error {
	return fmt.Errorf("OS credential store unavailable (%v): kos keeps no file fallback for secrets; use the macOS Keychain, the Windows Credential Manager or a Linux Secret Service (gnome-keyring, KeePassXC) in an unlocked session", e)
}

// Run executes `kos secret ARGS`.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		_, e := fmt.Fprintln(stdout, Usage)
		return e
	}
	switch args[0] {
	case "set":
		return set(args[1:], stdin, stdout, stderr)
	case "list":
		return list(args[1:], stdout)
	case "delete":
		return remove(args[1:], stdout)
	case "exec":
		return run(args[1:], stdin, stdout, stderr)
	}
	return fmt.Errorf("unknown secret command %q; use kos secret --help", args[0])
}

func set(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	pipe := false
	var refs []string
	for _, a := range args {
		if a == "--stdin" {
			pipe = true
		} else {
			refs = append(refs, a)
		}
	}
	if len(refs) != 1 {
		return errors.New("usage: kos secret set NAMESPACE/VARIABLE [--stdin]; the value is never an argument")
	}
	ref := refs[0]
	if _, _, e := parse(ref); e != nil {
		return e
	}
	value, e := read(ref, pipe, stdin, stderr)
	if e != nil {
		return e
	}
	if value == "" {
		return errors.New("empty value: nothing stored")
	}
	if e := backend.Set(service, ref, value); e != nil {
		if errors.Is(e, keyring.ErrSetDataTooBig) {
			return fmt.Errorf("value too large for the OS credential store: %w", e)
		}
		return unavailable(e)
	}
	idx, e := load()
	if e != nil {
		return e
	}
	idx[ref] = true
	if e := save(idx); e != nil {
		return e
	}
	return emit(stdout, map[string]any{"ref": ref, "status": "stored", "store": "os"})
}

// read takes the value from a terminal without echo, or from a pipe when --stdin says so.
func read(ref string, pipe bool, stdin io.Reader, stderr io.Writer) (string, error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprintf(stderr, "value for %s (not shown): ", ref)
		b, e := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stderr)
		return string(b), e
	}
	if !pipe {
		return "", errors.New("stdin is not a terminal: run `kos secret set` in your own terminal, or pass --stdin to read the value from a pipe (for example a password manager's CLI)")
	}
	b, e := io.ReadAll(io.LimitReader(stdin, 64<<10))
	if e != nil {
		return "", e
	}
	s := strings.TrimSuffix(string(b), "\n")
	return strings.TrimSuffix(s, "\r"), nil
}

func list(args []string, stdout io.Writer) error {
	if len(args) > 1 {
		return errors.New("usage: kos secret list [NAMESPACE]")
	}
	idx, e := load()
	if e != nil {
		return e
	}
	out := []string{}
	for ref := range idx {
		if ns, _, _ := strings.Cut(ref, "/"); len(args) == 0 || ns == args[0] {
			out = append(out, ref)
		}
	}
	sort.Strings(out)
	return emit(stdout, map[string]any{"secrets": out})
}

func remove(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: kos secret delete NAMESPACE/VARIABLE")
	}
	ref := args[0]
	if _, _, e := parse(ref); e != nil {
		return e
	}
	idx, e := load()
	if e != nil {
		return e
	}
	e = backend.Delete(service, ref)
	switch {
	case errors.Is(e, keyring.ErrNotFound) && !idx[ref]:
		return fmt.Errorf("no secret %s", ref)
	case e != nil && !errors.Is(e, keyring.ErrNotFound):
		return unavailable(e)
	}
	delete(idx, ref)
	if e := save(idx); e != nil {
		return e
	}
	return emit(stdout, map[string]any{"ref": ref, "status": "deleted"})
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep < 1 || sep == len(args)-1 {
		return errors.New("usage: kos secret exec NAMESPACE|REF... -- COMMAND [ARGS...]")
	}
	idx, e := load()
	if e != nil {
		return e
	}
	refs := []string{}
	for _, sel := range args[:sep] {
		if strings.Contains(sel, "/") {
			if _, _, e := parse(sel); e != nil {
				return e
			}
			refs = append(refs, sel)
			continue
		}
		n := len(refs)
		for ref := range idx {
			if strings.HasPrefix(ref, sel+"/") {
				refs = append(refs, ref)
			}
		}
		if len(refs) == n {
			return fmt.Errorf("no secrets in namespace %s; `kos secret list` shows the stored references", sel)
		}
	}
	sort.Strings(refs)
	env := map[string]string{}
	from := map[string]string{}
	for _, ref := range refs {
		_, name, _ := parse(ref)
		if prev, ok := from[name]; ok && prev != ref {
			return fmt.Errorf("%s and %s both set %s; select one of them", prev, ref, name)
		}
		v, e := backend.Get(service, ref)
		if errors.Is(e, keyring.ErrNotFound) {
			return fmt.Errorf("no secret %s in the OS credential store; store it with `kos secret set %s`", ref, ref)
		}
		if e != nil {
			return unavailable(e)
		}
		from[name], env[name] = ref, v
	}
	cmd := exec.Command(args[sep+1], args[sep+2:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); env[k] == "" {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	e = cmd.Run()
	var x *exec.ExitError
	if errors.As(e, &x) {
		return ExitError{Code: x.ExitCode()}
	}
	return e
}

// File is the index of stored references (names only): KOS_SECRETS_FILE, else the user's
// configuration directory. The credential store cannot list its items on every OS.
func File() string {
	if p := os.Getenv("KOS_SECRETS_FILE"); p != "" {
		return p
	}
	dir, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(dir, "knowledge-os", "secrets.json")
}

type index struct {
	Secrets []string `json:"secrets"`
}

func load() (map[string]bool, error) {
	out := map[string]bool{}
	b, e := os.ReadFile(File())
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil {
		return nil, e
	}
	var idx index
	if e := json.Unmarshal(b, &idx); e != nil {
		return nil, fmt.Errorf("%s: %w", File(), e)
	}
	for _, r := range idx.Secrets {
		out[r] = true
	}
	return out, nil
}

func save(m map[string]bool) error {
	p := File()
	if p == "" {
		return errors.New("no configuration directory for the secret index")
	}
	idx := index{Secrets: []string{}}
	for r := range m {
		idx.Secrets = append(idx.Secrets, r)
	}
	sort.Strings(idx.Secrets)
	if e := os.MkdirAll(filepath.Dir(p), 0o700); e != nil {
		return e
	}
	b, _ := json.MarshalIndent(idx, "", "  ")
	tmp := p + ".tmp"
	if e := os.WriteFile(tmp, append(b, '\n'), 0o600); e != nil {
		return e
	}
	return os.Rename(tmp, p)
}

func emit(out io.Writer, v any) error {
	e := json.NewEncoder(out)
	e.SetIndent("", "  ")
	return e.Encode(v)
}
