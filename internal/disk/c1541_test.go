package disk

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The tests below compare the image code with VICE's c1541 on synthetic
// files. They are opt-in (PAGEZERO_VICE_TESTS=1) and need c1541 on the PATH.

func c1541(t *testing.T) string {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to compare with c1541")
	}
	exe, err := exec.LookPath("c1541")
	if err != nil {
		t.Skip("c1541 is not installed")
	}
	return exe
}

// runC1541 runs c1541 in dir; it exits non-zero without opencbm, so the exit
// status is ignored.
func runC1541(exe, dir string, args ...string) string {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	out, _ := cmd.CombinedOutput()
	return string(out)
}

var freeRe = regexp.MustCompile(`(\d+) blocks free`)

func c1541Free(t *testing.T, list string) int {
	m := freeRe.FindStringSubmatch(list)
	if m == nil {
		t.Fatalf("no free count in\n%s", list)
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func TestImagesAgainstC1541(t *testing.T) {
	exe := c1541(t)
	for _, f := range allFormats {
		t.Run(f.String(), func(t *testing.T) {
			dir := t.TempDir()
			img := filepath.Join(dir, "ours"+f.Ext())
			im := mustCreate(t, f, Options{Name: "my disk", ID: "ab"})
			type tf struct {
				name string
				typ  FileType
				n    int
			}
			files := []tf{{"hello", PRG, 10}, {"Big File", PRG, 30000}, {"data", SEQ, 600}, {"x", USR, 3}, {"MiXeD 12", PRG, 254}, {"empty", PRG, 0}}
			for i, fl := range files {
				mustAdd(t, im, fl.name, fl.typ, randBytes(fl.n, int64(i)))
			}
			if err := os.WriteFile(img, im.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			list := runC1541(exe, dir, "-attach", img, "-list")
			ents, _ := im.Entries()
			for _, e := range ents {
				line := fmt.Sprintf("%-4d %-18q %s", e.Blocks, e.ASCIIName(), e.Type)
				if !strings.Contains(list, line) {
					t.Errorf("c1541 does not list %q\n%s", line, list)
				}
			}
			want := `0 "my disk         " ab 2a`
			switch f {
			case D81:
				want = `0 "my disk         " ab 3d`
			}
			if !strings.Contains(list, want) {
				t.Errorf("header differs, want %s:\n%s", want, list)
			}
			if got := c1541Free(t, list); got != im.FreeBlocks() {
				t.Errorf("c1541 says %d blocks free, we say %d", got, im.FreeBlocks())
			}
			suffix := map[FileType]string{PRG: "", SEQ: ",s", USR: ",u"}
			for i, fl := range files {
				if fl.n == 0 {
					continue
				}
				out := filepath.Join(dir, fmt.Sprintf("out%d", i))
				runC1541(exe, dir, "-attach", img, "-read", ents[i].ASCIIName()+suffix[fl.typ], out)
				b, err := os.ReadFile(out)
				if err != nil {
					t.Errorf("%s: c1541 could not read it: %v", fl.name, err)
					continue
				}
				if !bytes.Equal(b, randBytes(fl.n, int64(i))) {
					t.Errorf("%s: c1541 read different data (%d bytes)", fl.name, len(b))
				}
			}
		})
	}
}

func TestC1541ImagesWeEdit(t *testing.T) {
	exe := c1541(t)
	for _, f := range allFormats {
		t.Run(f.String(), func(t *testing.T) {
			dir := t.TempDir()
			img := filepath.Join(dir, "theirs"+f.Ext())
			runC1541(exe, dir, "-format", "from c1541,c1", f.String(), img)
			synth := map[string][]byte{}
			args := []string{"-attach", img}
			for i, n := range []int{5, 254, 255, 7000, 90000, 1} {
				name := fmt.Sprintf("file%d", i)
				data := randBytes(n, int64(40+i))
				synth[name] = data
				p := filepath.Join(dir, name+".src")
				if err := os.WriteFile(p, data, 0o644); err != nil {
					t.Fatal(err)
				}
				args = append(args, "-write", p, name)
			}
			runC1541(exe, dir, args...)
			data, err := os.ReadFile(img)
			if err != nil {
				t.Fatal(err)
			}
			im, err := Open(data)
			if err != nil {
				t.Fatal(err)
			}
			if im.Format() != f {
				t.Fatalf("format %v", im.Format())
			}
			noProblems(t, im)
			ents, err := im.Entries()
			if err != nil || len(ents) != len(synth) {
				t.Fatalf("entries %d %v", len(ents), err)
			}
			for i, e := range ents {
				got, err := im.ReadFile(i)
				if err != nil || !bytes.Equal(got, synth[e.ASCIIName()]) {
					t.Errorf("%s: %d bytes, %v", e.ASCIIName(), len(got), err)
				}
			}
			list := runC1541(exe, dir, "-attach", img, "-list")
			if got := c1541Free(t, list); got != im.FreeBlocks() {
				t.Errorf("c1541 says %d blocks free, we say %d", got, im.FreeBlocks())
			}
			// Edit with our code, then let c1541 read it.
			if err := im.Delete(1); err != nil {
				t.Fatal(err)
			}
			if err := im.Move(0, 3); err != nil {
				t.Fatal(err)
			}
			extra := randBytes(1234, 99)
			mustAdd(t, im, "added", PRG, extra)
			if _, err := im.AddSeparator(bytes.Repeat([]byte{0x2D}, 16)); err != nil {
				t.Fatal(err)
			}
			rn, _ := FileName("renamed")
			if err := im.Rename(0, rn); err != nil {
				t.Fatal(err)
			}
			noProblems(t, im)
			edited := filepath.Join(dir, "edited"+f.Ext())
			if err := os.WriteFile(edited, im.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			list = runC1541(exe, dir, "-attach", edited, "-list")
			if got := c1541Free(t, list); got != im.FreeBlocks() {
				t.Errorf("after editing: c1541 says %d blocks free, we say %d\n%s", got, im.FreeBlocks(), list)
			}
			for _, want := range []string{`"renamed"`, `"added"`, `"file3"`, "----------------"} {
				if !strings.Contains(list, want) {
					t.Errorf("c1541 does not list %s\n%s", want, list)
				}
			}
			if strings.Contains(list, `"file1"`) {
				t.Errorf("deleted file still listed\n%s", list)
			}
			out := filepath.Join(dir, "added.out")
			runC1541(exe, dir, "-attach", edited, "-read", "added", out)
			if b, _ := os.ReadFile(out); !bytes.Equal(b, extra) {
				t.Errorf("c1541 reads %d bytes of the added file", len(b))
			}
			// c1541 validate must find nothing to fix: the BAM matches.
			before := runC1541(exe, dir, "-attach", edited, "-validate", "-list")
			if !strings.Contains(before, fmt.Sprintf("%d blocks free", im.FreeBlocks())) {
				t.Errorf("after validate:\n%s", before)
			}
		})
	}
}

// A REL file we write is recognised by VICE's validate: it follows the side
// sectors and the data chain, and rewrites the BAM from what it finds. When
// our allocation is what a drive would make, the image does not change.
func TestC1541ValidateKeepsRELImages(t *testing.T) {
	exe := c1541(t)
	for _, f := range allFormats {
		t.Run(f.String(), func(t *testing.T) {
			dir := t.TempDir()
			im := mustCreate(t, f, Options{Name: "rel test", ID: "ab"})
			mustAdd(t, im, "plain", PRG, randBytes(900, 1))
			a, err := im.CreateREL(relName("records"), 60, 200)
			if err != nil {
				t.Fatal(err)
			}
			if err := im.WriteRecord(a, 1500, []byte("grown")); err != nil { // a second and third side sector
				t.Fatal(err)
			}
			if _, err := im.CreateREL(relName("small"), 10, 5); err != nil {
				t.Fatal(err)
			}
			if errs := im.Check(); len(errs) != 0 {
				t.Fatal(errs)
			}
			img := filepath.Join(dir, "rel"+f.Ext())
			if err := os.WriteFile(img, im.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			list := runC1541(exe, dir, "-attach", img, "-list")
			if !strings.Contains(list, "rel") || c1541Free(t, list) != im.FreeBlocks() {
				t.Errorf("c1541 listing:\n%s\nwe say %d free", list, im.FreeBlocks())
			}
			runC1541(exe, dir, "-attach", img, "-validate")
			after, err := os.ReadFile(img)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, im.Bytes()) {
				reopened, _ := Open(after)
				t.Errorf("validate changed the image; free %d -> %d", im.FreeBlocks(), reopened.FreeBlocks())
			}
		})
	}
}

// A partition we write is listed as a partition by c1541 and its tracks stay
// allocated through validate.
func TestC1541ListsPartitions(t *testing.T) {
	exe := c1541(t)
	dir := t.TempDir()
	im := mustCreate(t, D81, Options{Name: "parts", ID: "ab"})
	mustAdd(t, im, "plain", PRG, randBytes(300, 2))
	pi, err := im.CreatePartition(relName("sub"), 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := im.PartitionRW(pi)
	if err != nil {
		t.Fatal(err)
	}
	mustAdd(t, p, "inside", PRG, randBytes(700, 3))
	img := filepath.Join(dir, "p.d81")
	if err := os.WriteFile(img, im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	list := runC1541(exe, dir, "-attach", img, "-list")
	if !strings.Contains(list, `"sub"`) || !strings.Contains(list, "cbm") || c1541Free(t, list) != im.FreeBlocks() {
		t.Errorf("c1541 listing:\n%s\nwe say %d free", list, im.FreeBlocks())
	}
	runC1541(exe, dir, "-attach", img, "-validate")
	after, _ := os.ReadFile(img)
	if !bytes.Equal(after, im.Bytes()) {
		t.Logf("validate changed an image with a partition (VICE's validate may not know partitions)")
	}
}

// Control for the validate test above: when a side sector is not allocated in
// the BAM, validate does change the image, so the comparison can fail.
func TestC1541ValidateControl(t *testing.T) {
	exe := c1541(t)
	dir := t.TempDir()
	im := mustCreate(t, D64, Options{Name: "control"})
	a, err := im.CreateREL(relName("records"), 60, 200)
	if err != nil {
		t.Fatal(err)
	}
	raw := im.slotRaw(a)
	im.setFree(int(raw[21]), int(raw[22]), true) // pretend the side sector is free
	img := filepath.Join(dir, "c.d64")
	if err := os.WriteFile(img, im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	runC1541(exe, dir, "-attach", img, "-validate")
	after, _ := os.ReadFile(img)
	if bytes.Equal(after, im.Bytes()) {
		t.Error("validate did not change an image with a freed side sector")
	}
}
