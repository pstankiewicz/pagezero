package disk

import (
	"errors"
	"testing"
)

func TestCheckFileName(t *testing.T) {
	for _, in := range []string{"hello,s", "x*", "a:b", "q?", "{$2c}x", "{$3a}"} {
		n, err := ParseName(in)
		if err != nil {
			t.Fatalf("ParseName(%q): %v", in, err)
		}
		if err := CheckFileName(n); !errors.Is(err, ErrNameChar) {
			t.Errorf("CheckFileName(%q) = %v", in, err)
		}
	}
	for _, in := range []string{"hello", "game v2", "{$c0}{$c0}"} {
		n, err := ParseName(in)
		if err != nil || CheckFileName(n) != nil {
			t.Errorf("%q: %v %v", in, err, CheckFileName(n))
		}
	}
}
