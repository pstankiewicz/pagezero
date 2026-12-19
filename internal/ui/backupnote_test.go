package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Opening a file with a hidden backup of an interrupted save next to it names
// the backup and offers to open or delete it; Delete asks first.
func TestOpenFileNamesItsBackup(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	main := filepath.Join(root, "src", "main.asm")
	bak := filepath.Join(root, "src", ".main.asm.pagezero-bak-4711")
	other := filepath.Join(root, "src", ".irq.asm.pagezero-bak-1")
	for _, p := range []string{bak, other} {
		if err := os.WriteFile(p, []byte("old text\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !h.s.openPath(main) {
		t.Fatal("not opened")
	}
	tt := h.s.toastByKey("backup:" + bak)
	if tt == nil || len(tt.acts) != 2 || !strings.Contains(tt.text, ".main.asm.pagezero-bak-4711") {
		t.Fatalf("toast %+v", tt)
	}
	if h.s.toastByKey("backup:"+other) != nil {
		t.Fatal("the backup of another file is named")
	}
	tt.acts[1].act() // Delete Backup
	if h.s.modal == nil {
		t.Fatal("no question before the delete")
	}
	if _, err := os.Stat(bak); err != nil {
		t.Fatalf("deleted without asking: %v", err)
	}
	last := h.s.modal.btns[0]
	if !last.cancel || !last.def {
		t.Fatal("Cancel is not the default")
	}
	h.s.modal.btns[1].act()
	if _, err := os.Stat(bak); !os.IsNotExist(err) {
		t.Fatalf("backup still there: %v", err)
	}
	tt.acts[0].act() // Open Backup of a deleted file: no crash
}

func TestOpenBackupFromToast(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	bak := filepath.Join(root, "src", ".irq.asm.pagezero-bak-9")
	os.WriteFile(bak, []byte("saved copy\n"), 0o644)
	h.s.openPath(filepath.Join(root, "src", "irq.asm"))
	tt := h.s.toastByKey("backup:" + bak)
	if tt == nil {
		t.Fatal("no toast")
	}
	tt.acts[0].act()
	if od := h.s.cur; od == nil || od.doc.Path != bak {
		t.Fatalf("backup not shown: %+v", od)
	}
}

// A folder opened with a backup in it names the backup.
func TestOpenFolderNamesBackup(t *testing.T) {
	root := demoProject(t)
	bak := filepath.Join(root, ".main.asm.pagezero-bak-12")
	os.WriteFile(bak, []byte("old\n"), 0o644)
	os.WriteFile(filepath.Join(root, ".x.asm.pagezero-bak-13"), []byte("old\n"), 0o644)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	var found *toast
	for _, tt := range h.s.toasts.list {
		if strings.HasPrefix(tt.key, "backup:") {
			found = tt
		}
	}
	if found == nil || !strings.Contains(found.text, "1 more") {
		t.Fatalf("toast %+v", found)
	}
}

func TestBackupOwner(t *testing.T) {
	h := newHarness(t, "", nil)
	if got := h.s.backupOwner("/d/.main.asm.pagezero-bak-12"); got != "main.asm" {
		t.Fatalf("got %q", got)
	}
}
