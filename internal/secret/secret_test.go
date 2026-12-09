package secret

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestFake(t *testing.T) {
	f := &Fake{}
	if _, err := f.Get("s", "a"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := f.Set("s", "a", "pw"); err != nil {
		t.Fatal(err)
	}
	if v, err := f.Get("s", "a"); err != nil || v != "pw" {
		t.Fatal(v, err)
	}
	if err := f.Set("s", "a", "pw2\n"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if err := f.Delete("s", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get("s", "a"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestUnsupported(t *testing.T) {
	u := Unsupported()
	if Supported(u) || Supported(nil) || !Supported(&Fake{}) {
		t.Fatal("Supported is wrong")
	}
	if err := u.Set("s", "a", "x"); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestChecks(t *testing.T) {
	for _, s := range []string{"", strings.Repeat("x", MaxLen+1), "a\x00b", "a\rb"} {
		if checkSecret(s) == nil {
			t.Errorf("secret %q accepted", s)
		}
	}
	for _, s := range []string{"", "a/b", "a\nb", strings.Repeat("x", 129)} {
		if checkName(s) == nil {
			t.Errorf("name %q accepted", s)
		}
	}
	if checkSecret("pass word") != nil || checkName("PageZero") != nil {
		t.Error("good value refused")
	}
}

// testService is used only by the real-keychain test, which cleans up.
const testService = "PageZero-test-do-not-keep"

// TestRealStore uses the real credential store of this system. It runs only
// with PAGEZERO_KEYCHAIN_TESTS=1 and touches only testService.
func TestRealStore(t *testing.T) {
	if os.Getenv("PAGEZERO_KEYCHAIN_TESTS") == "" {
		t.Skip("set PAGEZERO_KEYCHAIN_TESTS=1 to test the real credential store")
	}
	s := Default()
	if !Supported(s) {
		t.Skip("no credential store on this system")
	}
	t.Cleanup(func() { _ = s.Delete(testService, "t1") })
	_ = s.Delete(testService, "t1")
	if _, err := s.Get(testService, "t1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("before: %v", err)
	}
	if err := s.Set(testService, "t1", "first pw"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(testService, "t1", "second ąę pw"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Get(testService, "t1"); err != nil || v != "second ąę pw" {
		t.Fatalf("got %q, %v", v, err)
	}
	if err := s.Delete(testService, "t1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(testService, "t1"); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := s.Get(testService, "t1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after: %v", err)
	}
}
