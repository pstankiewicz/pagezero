package builtin

import (
	"bytes"
	"testing"
)

func TestSBASICDialectBuild(t *testing.T) {
	for _, c := range []struct {
		name, toml, src, dialect string
		token                    []byte
	}{
		{"directive", "sources = [\"a.sbas\"]\n", "#dialect simons\nhires 0,1\nloop2:\n  goto loop2\n", "simons", []byte{0x64, 0x01}},
		{"target key", "dialect = \"tsb\"\nsources = [\"a.sbas\"]\n", "cls\nend\n", "tsb", []byte{0x64, 0x3c}},
		{"v2", "sources = [\"a.sbas\"]\n", "print 1\n", "", nil},
	} {
		p := newProject(t, "[[targets]]\n"+c.toml, map[string]string{"a.sbas": c.src})
		res := buildTarget(t, p)
		if !res.OK || res.Dialect != c.dialect {
			t.Errorf("%s: ok=%v dialect=%q %v", c.name, res.OK, res.Dialect, res.Diagnostics)
			continue
		}
		if c.token != nil && !bytes.Contains(readPRG(t, p.Root), c.token) {
			t.Errorf("%s: no % x in the program", c.name, c.token)
		}
	}
}
