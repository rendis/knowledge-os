package secret

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

// fake is an in-memory credential store; tests never touch the machine's real one.
type fake struct {
	items map[string]string
	err   error
}

func (f *fake) Set(service, user, value string) error {
	if f.err != nil {
		return f.err
	}
	f.items[service+"\x00"+user] = value
	return nil
}

func (f *fake) Get(service, user string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	v, ok := f.items[service+"\x00"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (f *fake) Delete(service, user string) error {
	if f.err != nil {
		return f.err
	}
	if _, ok := f.items[service+"\x00"+user]; !ok {
		return keyring.ErrNotFound
	}
	delete(f.items, service+"\x00"+user)
	return nil
}

func setup(t *testing.T) *fake {
	t.Helper()
	f := &fake{items: map[string]string{}}
	prev := backend
	backend = f
	t.Cleanup(func() { backend = prev })
	t.Setenv("KOS_SECRETS_FILE", filepath.Join(t.TempDir(), "secrets.json"))
	return f
}

func kos(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	e := Run(args, strings.NewReader(stdin), &out, &errOut)
	return out.String(), errOut.String(), e
}

const value = "not-a-real-value-0123"

func TestSetStoresInBackendAndNeverPrintsTheValue(t *testing.T) {
	f := setup(t)
	out, errOut, e := kos(t, value+"\n", "set", "ims-qa/IMS_CLIENT_SECRET", "--stdin")
	if e != nil {
		t.Fatal(e)
	}
	if got := f.items[service+"\x00ims-qa/IMS_CLIENT_SECRET"]; got != value {
		t.Fatalf("stored %q, want the value without the trailing newline", got)
	}
	if strings.Contains(out+errOut, value) {
		t.Fatalf("output leaks the value: %s %s", out, errOut)
	}
	b, _ := os.ReadFile(os.Getenv("KOS_SECRETS_FILE"))
	if strings.Contains(string(b), value) || !strings.Contains(string(b), "ims-qa/IMS_CLIENT_SECRET") {
		t.Fatalf("index must hold the name only: %s", b)
	}
}

func TestSetRefusesBadInput(t *testing.T) {
	setup(t)
	for name, args := range map[string][]string{
		"no namespace":        {"set", "IMS_CLIENT_SECRET", "--stdin"},
		"bad variable":        {"set", "ims-qa/1BAD", "--stdin"},
		"bad namespace":       {"set", "IMS QA/X", "--stdin"},
		"value as argument":   {"set", "ims-qa/X", value},
		"pipe without flag":   {"set", "ims-qa/X"},
		"two refs":            {"set", "ims-qa/X", "ims-qa/Y", "--stdin"},
		"nested namespace":    {"set", "a/b/X", "--stdin"},
		"uppercase namespace": {"set", "IMS/X", "--stdin"},
	} {
		if _, _, e := kos(t, value, args...); e == nil {
			t.Errorf("%s: accepted %v", name, args)
		}
	}
	if _, _, e := kos(t, "\n", "set", "ims-qa/X", "--stdin"); e == nil {
		t.Error("accepted an empty value")
	}
}

func TestListShowsNamesOnly(t *testing.T) {
	setup(t)
	for _, r := range []string{"ims-qa/IMS_CLIENT_ID", "ims-qa/IMS_CLIENT_SECRET", "other/TOKEN"} {
		if _, _, e := kos(t, value, "set", r, "--stdin"); e != nil {
			t.Fatal(e)
		}
	}
	out, _, e := kos(t, "", "list", "ims-qa")
	if e != nil {
		t.Fatal(e)
	}
	var res struct {
		Secrets []string `json:"secrets"`
	}
	if e := json.Unmarshal([]byte(out), &res); e != nil {
		t.Fatal(e)
	}
	if strings.Join(res.Secrets, ",") != "ims-qa/IMS_CLIENT_ID,ims-qa/IMS_CLIENT_SECRET" || strings.Contains(out, value) {
		t.Fatalf("list: %s", out)
	}
}

func TestDeleteRemovesValueAndName(t *testing.T) {
	f := setup(t)
	kos(t, value, "set", "ims-qa/X", "--stdin")
	if _, _, e := kos(t, "", "delete", "ims-qa/X"); e != nil {
		t.Fatal(e)
	}
	if len(f.items) != 0 {
		t.Fatalf("value left in store: %v", f.items)
	}
	out, _, _ := kos(t, "", "list")
	if strings.Contains(out, "ims-qa/X") {
		t.Fatalf("name left in index: %s", out)
	}
	if _, _, e := kos(t, "", "delete", "ims-qa/X"); e == nil {
		t.Fatal("deleting an unknown reference succeeded")
	}
}

func TestDeleteForgetsAReferenceTheStoreNoLongerHolds(t *testing.T) {
	f := setup(t)
	kos(t, value, "set", "ims-qa/X", "--stdin")
	delete(f.items, service+"\x00ims-qa/X")
	if _, _, e := kos(t, "", "delete", "ims-qa/X"); e != nil {
		t.Fatal(e)
	}
	if out, _, _ := kos(t, "", "list"); strings.Contains(out, "ims-qa/X") {
		t.Fatalf("name left in index: %s", out)
	}
}

// TestHelperProcess is the child process of the exec tests.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("KOS_SECRET_HELPER") != "1" {
		return
	}
	dump := os.Getenv("KOS_SECRET_DUMP")
	os.WriteFile(dump, []byte(os.Getenv("IMS_CLIENT_ID")+"|"+os.Getenv("IMS_CLIENT_SECRET")+"|"+os.Getenv("TOKEN")), 0o600)
	if os.Getenv("KOS_SECRET_EXIT") == "3" {
		os.Exit(3)
	}
	os.Exit(0)
}

func child(t *testing.T) (string, []string) {
	t.Helper()
	dump := filepath.Join(t.TempDir(), "env")
	t.Setenv("KOS_SECRET_HELPER", "1")
	t.Setenv("KOS_SECRET_DUMP", dump)
	return dump, []string{"--", os.Args[0], "-test.run=TestHelperProcess"}
}

func TestExecInjectsOnlyIntoTheChild(t *testing.T) {
	setup(t)
	kos(t, "id-1", "set", "ims-qa/IMS_CLIENT_ID", "--stdin")
	kos(t, value, "set", "ims-qa/IMS_CLIENT_SECRET", "--stdin")
	kos(t, "other", "set", "other/TOKEN", "--stdin")
	dump, cmd := child(t)
	out, errOut, e := kos(t, "", append([]string{"exec", "ims-qa"}, cmd...)...)
	if e != nil {
		t.Fatal(e, errOut)
	}
	b, _ := os.ReadFile(dump)
	if string(b) != "id-1|"+value+"|" {
		t.Fatalf("child saw %q", b)
	}
	if strings.Contains(out+errOut, value) || os.Getenv("IMS_CLIENT_SECRET") != "" {
		t.Fatal("value leaked outside the child")
	}
	if _, _, e := kos(t, "", append([]string{"exec", "ims-qa/IMS_CLIENT_ID", "other/TOKEN"}, cmd...)...); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(dump); string(b) != "id-1||other" {
		t.Fatalf("child saw %q", b)
	}
}

func TestExecReturnsTheChildExitCode(t *testing.T) {
	setup(t)
	kos(t, value, "set", "ims-qa/IMS_CLIENT_SECRET", "--stdin")
	_, cmd := child(t)
	t.Setenv("KOS_SECRET_EXIT", "3")
	_, _, e := kos(t, "", append([]string{"exec", "ims-qa"}, cmd...)...)
	var x ExitError
	if !errors.As(e, &x) || x.Code != 3 {
		t.Fatalf("got %v, want exit code 3", e)
	}
}

func TestExecRefusesBeforeRunning(t *testing.T) {
	f := setup(t)
	kos(t, value, "set", "a/TOKEN", "--stdin")
	kos(t, value, "set", "b/TOKEN", "--stdin")
	kos(t, value, "set", "c/GONE", "--stdin")
	delete(f.items, service+"\x00c/GONE")
	dump, cmd := child(t)
	for name, args := range map[string][]string{
		"unknown namespace": append([]string{"exec", "nobody"}, cmd...),
		"unknown reference": append([]string{"exec", "a/MISSING"}, cmd...),
		"duplicate name":    append([]string{"exec", "a", "b"}, cmd...),
		"missing in store":  append([]string{"exec", "c"}, cmd...),
		"no command":        {"exec", "a", "--"},
		"no separator":      {"exec", "a", os.Args[0]},
	} {
		if _, _, e := kos(t, "", args...); e == nil {
			t.Errorf("%s: accepted %v", name, args)
		}
		if _, e := os.Stat(dump); e == nil {
			t.Fatalf("%s: command ran", name)
		}
	}
}

func TestUnavailableStoreFailsWithoutFileFallback(t *testing.T) {
	f := setup(t)
	f.err = errors.New("dbus: no session bus")
	_, _, e := kos(t, value, "set", "ims-qa/X", "--stdin")
	if e == nil || !strings.Contains(e.Error(), "credential store") || !strings.Contains(e.Error(), "no file") {
		t.Fatalf("got %v", e)
	}
	if _, e := os.Stat(os.Getenv("KOS_SECRETS_FILE")); e == nil {
		t.Fatal("index written although the store refused the value")
	}
}
