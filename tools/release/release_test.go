package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestFormatVersion(t *testing.T) {
	cases := []struct {
		describe string
		hasTag   bool
		want     string
	}{
		{"abc1234", false, baseVersion + "-dev+abc1234"},
		{"abc1234-dirty", false, baseVersion + "-dev+abc1234.dirty"},
		{"v1.2.3", true, "1.2.3"},
		{"v1.2.3-4-gabc1234-dirty", true, "1.2.3-4-gabc1234-dirty"},
	}
	for _, c := range cases {
		if got := formatVersion(c.describe, c.hasTag); got != c.want {
			t.Errorf("formatVersion(%q, %v) = %q, want %q", c.describe, c.hasTag, got, c.want)
		}
	}
}

func TestNumericAndDebVersion(t *testing.T) {
	if got := numericVersion("0.3.0-dev+abc"); got != "0.3.0" {
		t.Errorf("numericVersion = %q", got)
	}
	if got := parseVersion4("1.22.3-rc1"); got != [4]uint16{1, 22, 3, 0} {
		t.Errorf("parseVersion4 = %v", got)
	}
	if got := parseVersion4("1.2.3.4.5"); got != [4]uint16{1, 2, 3, 4} {
		t.Errorf("parseVersion4 five parts = %v", got)
	}
	if got := debVersion("0.3.0-dev+abc1234.dirty"); got != "0.3.0~dev+abc1234.dirty" {
		t.Errorf("debVersion = %q", got)
	}
	if got := debVersion("1.0.0-3-gabc"); got != "1.0.0~3.gabc" {
		t.Errorf("debVersion tag = %q", got)
	}
}

func TestInfoPlist(t *testing.T) {
	p := infoPlist("0.3.0-dev+abc&1")
	for _, want := range []string{
		"<string>dev.pagezero.PageZero</string>",
		"<key>CFBundleShortVersionString</key>\n\t<string>0.3.0</string>",
		"<key>NSHighResolutionCapable</key>\n\t<true/>",
		"public.app-category.developer-tools",
		"<key>LSMinimumSystemVersion</key>\n\t<string>" + macMinVersion + "</string>",
		"<string>pagezero</string>",
		"abc&amp;1",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("Info.plist lacks %q", want)
		}
	}
}

func TestNSISScript(t *testing.T) {
	s := nsisScript(nsisParams{
		Version: "0.3.0-dev+x", Version4: [4]uint16{0, 3, 0, 0}, Arch: "amd64",
		Icon: `/a/$b/pagezero.ico`, OutFile: "/out/setup.exe",
		StageFiles: []string{"pagezero.exe", "LICENSE"},
	})
	for _, want := range []string{
		"RequestExecutionLevel user",
		`InstallDir "$LOCALAPPDATA\Programs\PageZero"`,
		`CreateShortcut "$SMPROGRAMS\PageZero\PageZero.lnk"`,
		`WriteUninstaller "$INSTDIR\Uninstall.exe"`,
		`File "pagezero.exe"`,
		`/a/$$b/pagezero.ico`,
		`VIProductVersion "0.3.0.0"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("script lacks %q", want)
		}
	}
}

func TestLicenseFileNames(t *testing.T) {
	for name, want := range map[string]bool{
		"LICENSE": true, "LICENSE.md": true, "COPYING": true, "NOTICE": true,
		"license.txt": true, "main.go": false, "README.md": false,
	} {
		if isLicenseFile(name) != want {
			t.Errorf("isLicenseFile(%q) != %v", name, want)
		}
	}
}

func TestRenderLicenses(t *testing.T) {
	dir := t.TempDir()
	mod := filepath.Join(dir, "mod")
	goroot := filepath.Join(dir, "goroot")
	for _, d := range []string{mod, goroot} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(mod, "LICENSE"), []byte("MIT text\n"), 0o644)
	os.WriteFile(filepath.Join(mod, "x.go"), []byte("package x"), 0o644)
	os.WriteFile(filepath.Join(goroot, "LICENSE"), []byte("BSD text\n"), 0o644)
	got, err := renderLicenses([]module{
		{Path: "z.example/none", Version: "v1.0.0"},
		{Path: "a.example/lib", Version: "v2.0.0", Dir: mod},
	}, goroot)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a.example/lib v2.0.0", "MIT text", "BSD text", "z.example/none v1.0.0", "GPL-3.0-or-later"} {
		if !strings.Contains(got, want) {
			t.Errorf("licenses lack %q", want)
		}
	}
	if strings.Contains(got, "package x") {
		t.Error("licenses include a source file")
	}
}

func TestThirdPartyLicensesFromRepo(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	got, err := thirdPartyLicenses(root)
	if err != nil {
		t.Skipf("module cache incomplete: %v", err)
	}
	for _, want := range []string{"gioui.org v0.10.3", "github.com/BurntSushi/toml", "The Go distribution"} {
		if !strings.Contains(got, want) {
			t.Errorf("repo licenses lack %q", want)
		}
	}
	for _, bad := range []string{"kernal", "basic.rom", "chargen"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(bad)) {
			t.Errorf("licenses mention %q", bad)
		}
	}
}

func TestParseICO(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	ico, err := os.ReadFile(filepath.Join(root, "assets", "icons", "pagezero.ico"))
	if err != nil {
		t.Skip(err)
	}
	entries, err := parseICO(ico)
	if err != nil || len(entries) == 0 {
		t.Fatalf("parseICO: %v, %d entries", err, len(entries))
	}
	if _, err := parseICO(ico[:10]); err == nil {
		t.Error("truncated .ico accepted")
	}
}

// rsrc is a reader of the resource directory tree of a PE image.
type rsrc struct {
	t    *testing.T
	f    *pe.File
	data []byte // .rsrc section
	rva  uint32 // its virtual address
}

type leaf struct {
	typ, id, lang uint32
	data          []byte
}

func newRsrc(t *testing.T, f *pe.File) *rsrc {
	s := f.Section(".rsrc")
	if s == nil {
		t.Fatal("no .rsrc section")
	}
	d, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	return &rsrc{t: t, f: f, data: d, rva: s.VirtualAddress}
}

func (r *rsrc) leaves() []leaf {
	var out []leaf
	le := binary.LittleEndian
	entries := func(at uint32) (ids, offs []uint32) {
		n := uint32(le.Uint16(r.data[at+12:])) + uint32(le.Uint16(r.data[at+14:]))
		for i := uint32(0); i < n; i++ {
			e := at + 16 + 8*i
			ids = append(ids, le.Uint32(r.data[e:]))
			offs = append(offs, le.Uint32(r.data[e+4:]))
		}
		return
	}
	tids, toffs := entries(0)
	for i, typ := range tids {
		nids, noffs := entries(toffs[i] &^ 0x80000000)
		for j, id := range nids {
			lids, loffs := entries(noffs[j] &^ 0x80000000)
			for k, lang := range lids {
				de := loffs[k]
				rva, size := le.Uint32(r.data[de:]), le.Uint32(r.data[de+4:])
				if rva < r.rva || rva-r.rva+size > uint32(len(r.data)) {
					r.t.Fatalf("resource %d/%d data RVA %#x outside .rsrc (%#x, %d bytes)", typ, id, rva, r.rva, len(r.data))
				}
				out = append(out, leaf{typ, id, lang, r.data[rva-r.rva : rva-r.rva+size]})
			}
		}
	}
	return out
}

// versionStrings reads the string table of a version resource.
func versionStrings(t *testing.T, blob []byte) (map[string]string, uint32) {
	le := binary.LittleEndian
	readKey := func(at int) (string, int) {
		var u []uint16
		for ; ; at += 2 {
			c := le.Uint16(blob[at:])
			if c == 0 {
				return string(utf16.Decode(u)), at + 2
			}
			u = append(u, c)
		}
	}
	if int(le.Uint16(blob[0:])) != len(blob) {
		t.Fatalf("VS_VERSIONINFO wLength %d, blob %d", le.Uint16(blob[0:]), len(blob))
	}
	key, p := readKey(6)
	if key != "VS_VERSION_INFO" {
		t.Fatalf("root key %q", key)
	}
	p = (p + 3) &^ 3
	if le.Uint32(blob[p:]) != 0xFEEF04BD {
		t.Fatal("bad fixed file info signature")
	}
	fileMS := le.Uint32(blob[p+8:])
	p += 52
	out := map[string]string{}
	// Walk the children: StringFileInfo > StringTable > String.
	var walk func(at, end int, depth int)
	walk = func(at, end, depth int) {
		for at = (at + 3) &^ 3; at+6 <= end; at = (at + 3) &^ 3 {
			length := int(le.Uint16(blob[at:]))
			vlen := int(le.Uint16(blob[at+2:]))
			k, q := readKey(at + 6)
			q = (q + 3) &^ 3
			switch {
			case k == "StringFileInfo" || k == "040904B0":
				walk(q, at+length, depth+1)
			case k == "VarFileInfo":
			default:
				if depth == 2 {
					var u []uint16
					for i := 0; i < vlen; i++ {
						u = append(u, le.Uint16(blob[q+2*i:]))
					}
					out[k] = strings.TrimRight(string(utf16.Decode(u)), "\x00")
				}
			}
			at += length
		}
	}
	walk(p, len(blob), 0)
	return out, fileMS
}

// TestSysoBuildsIntoExe builds a tiny Windows program with the generated
// .syso for both architectures and reads the resources back from the
// executable the Go linker produced.
func TestSysoBuildsIntoExe(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Windows executables")
	}
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	ico, err := os.ReadFile(filepath.Join(root, "assets", "icons", "pagezero.ico"))
	if err != nil {
		t.Skip(err)
	}
	icoEntries, _ := parseICO(ico)
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module tiny\n\ngo 1.21\n"), 0o644)
			os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644)
			syso, err := windowsSyso(arch, ico, winVersionInfo("0.3.0-dev+abc1234"))
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(dir, "rsrc_windows_"+arch+".syso"), syso, 0o644)
			exe := filepath.Join(dir, "tiny.exe")
			cmd := exec.Command("go", "build", "-o", exe, ".")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("go build: %v\n%s", err, out)
			}
			f, err := pe.Open(exe)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			leaves := newRsrc(t, f).leaves()

			var icons, groups int
			var verBlob []byte
			var group []byte
			for _, l := range leaves {
				switch l.typ {
				case rtIcon:
					icons++
					if !bytes.HasPrefix(l.data, []byte("\x89PNG")) {
						t.Errorf("icon %d is not PNG data", l.id)
					}
				case rtGroupIcon:
					groups++
					group = l.data
				case rtVersion:
					verBlob = l.data
				}
			}
			if icons != len(icoEntries) || groups != 1 {
				t.Fatalf("got %d icons and %d groups, want %d and 1", icons, groups, len(icoEntries))
			}
			if got := int(binary.LittleEndian.Uint16(group[4:])); got != len(icoEntries) {
				t.Errorf("group lists %d icons, want %d", got, len(icoEntries))
			}
			// Each group entry refers to an icon that exists with that size.
			for i := 0; i < len(icoEntries); i++ {
				e := group[6+14*i:]
				id := binary.LittleEndian.Uint16(e[12:])
				size := binary.LittleEndian.Uint32(e[8:])
				found := false
				for _, l := range leaves {
					if l.typ == rtIcon && l.id == uint32(id) && uint32(len(l.data)) == size {
						found = true
					}
				}
				if !found {
					t.Errorf("group entry %d points to missing icon %d", i, id)
				}
			}
			if verBlob == nil {
				t.Fatal("no version resource")
			}
			strs, fileMS := versionStrings(t, verBlob)
			want := map[string]string{
				"ProductName": "PageZero", "FileVersion": "0.3.0-dev+abc1234",
				"ProductVersion": "0.3.0-dev+abc1234", "OriginalFilename": "pagezero.exe",
				"CompanyName": "PageZero",
			}
			for k, v := range want {
				if strs[k] != v {
					t.Errorf("version string %s = %q, want %q", k, strs[k], v)
				}
			}
			if fileMS != 3 {
				t.Errorf("fixed file version MS = %#x", fileMS)
			}
		})
	}
}

func TestVersionLineOK(t *testing.T) {
	for _, tc := range []struct {
		got  string
		want bool
	}{
		{"pagezero 1.10.0", true},
		{"pagezero 1.10.0 (commit ad27ce0ff178, 2026-12-25T16:30:23Z)", true},
		{"pagezero 1.10.0 (commit ad27ce0ff178, 2026-12-25T16:30:23Z, modified)\n", true},
		{"pagezero 1.10.0x", false},
		{"pagezero 1.10.0 (unclosed", false},
		{"pagezero 1.9.0", false},
		{"other 1.10.0", false},
	} {
		if got := versionLineOK(tc.got, "1.10.0"); got != tc.want {
			t.Errorf("versionLineOK(%q) = %v", tc.got, got)
		}
	}
}

func TestVCSLdflags(t *testing.T) {
	if got := (vcsInfo{}).ldflags(); got != nil {
		t.Errorf("empty: %v", got)
	}
	got := strings.Join(vcsInfo{commit: "abc", date: "2026-12-25T16:30:23Z", dirty: true}.ldflags(), " ")
	want := "-X pagezero/internal/buildinfo.commit=abc -X pagezero/internal/buildinfo.date=2026-12-25T16:30:23Z -X pagezero/internal/buildinfo.dirty=true"
	if got != want {
		t.Errorf("got %q", got)
	}
	if got := utcTime("2026-12-25T17:30:23+01:00"); got != "2026-12-25T16:30:23Z" {
		t.Errorf("utcTime: %q", got)
	}
	if utcTime("junk") != "" {
		t.Error("junk")
	}
}
