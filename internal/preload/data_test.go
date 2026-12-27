package preload

import (
	"errors"
	"strings"
	"testing"

	"pagezero/internal/toolchain"
)

func TestFromData(t *testing.T) {
	b, err := FromData(0xCF2D, " 46\t32\r\nfF ")
	if err != nil || b.Addr != 0xCF2D || string(b.Data) != "F2\xff" {
		t.Fatalf("%+v %v", b, err)
	}
	if _, err := FromData(0xFFFF, "01"); err != nil {
		t.Errorf("last byte: %v", err)
	}
	if _, err := FromData(0xCFFF, strings.Repeat("00 ", MaxDataBytes)); err == nil {
		t.Error("4096 bytes at $CFFF reach the I/O area")
	}
	if _, err := FromData(0x1000, strings.Repeat("00 ", MaxDataBytes)); err != nil {
		t.Errorf("4096 bytes: %v", err)
	}
	for key, c := range map[string]struct {
		addr int
		text string
	}{
		"preload_bad_address":  {-1, "01"},
		"preload_bad_address ": {0x10000, "01"},
		"preload_bad_bytes":    {0, "1"},
		"preload_bad_bytes ":   {0, "0x01"},
		"preload_bad_bytes  ":  {0, "0102"},
		"preload_bad_bytes   ": {0, "zz"},
		"preload_no_bytes":     {0, " \n"},
		"preload_data_big":     {0, strings.Repeat("00 ", MaxDataBytes+1)},
		"preload_past":         {0xFFFF, "01 02"},
		"preload_io":           {0xD000, "01"},
		"preload_io ":          {0xCFFF, "01 02"},
	} {
		_, err := FromData(c.addr, c.text)
		var k *toolchain.Keyed
		if !errors.As(err, &k) || k.Key != strings.TrimSpace(key) {
			t.Errorf("%q at %d: %v (want %s)", c.text, c.addr, err, key)
		}
	}
}
