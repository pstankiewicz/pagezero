package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/machine"
)

const machineToml = "name = \"g\"\nmachine = \"vic20\"\nexpansion = \"8k\"\n\n[[targets]]\nname = \"main\"\nsources = [\"a.bas\"]\n"

// The commands cover exactly the machines, expansions and video standards
// the model has.
func TestMachineCommandsMatchTheModel(t *testing.T) {
	var ids []string
	for _, m := range ide.MachineCommands {
		ids = append(ids, m.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, machine.IDs()) {
		t.Fatalf("commands %v, machines %v", ids, machine.IDs())
	}
	var exps []string
	for _, m := range ide.ExpansionCommands {
		exps = append(exps, m.ID)
	}
	if !slices.Equal(exps, machine.Expansions(machine.VIC20ID)) {
		t.Fatalf("commands %v, expansions %v", exps, machine.Expansions(machine.VIC20ID))
	}
}

func TestMachineCommandsAndSelectorAgree(t *testing.T) {
	h := projectWindow(t, map[string]string{"pagezero.toml": machineToml, "a.bas": "10 print 1\n"}, "a.bas")
	s := h.s
	if !s.cmdEnabled(ide.Command("machine.c128")) || s.cmdTitle("machine.c128") != "Machine: Commodore 128" {
		t.Fatalf("c128: %v %q", s.cmdEnabled("machine.c128"), s.cmdTitle("machine.c128"))
	}
	if got := s.cmdTitle("machine.exp.8k"); got != "RAM Expansion: +8k" {
		t.Fatalf("title %q", got)
	}
	if got := s.cmdTitle("machine.exp.none"); got != "RAM Expansion: none" {
		t.Fatalf("title %q", got)
	}
	if !s.machineCmdChecked("machine.vic20") || !s.machineCmdChecked("machine.exp.8k") || s.machineCmdChecked("machine.exp.16k") {
		t.Fatal("wrong current choice")
	}
	// Every selector row is greyed exactly when its command is.
	for _, top := range s.machineMenuItems() {
		for _, it := range top.sub() {
			if it.sep || it.act == nil {
				continue
			}
			var cmd ide.Command
			switch {
			case strings.HasPrefix(it.label, "+") || it.label == "none":
				cmd = ide.Command("machine.exp." + strings.TrimPrefix(it.label, "+"))
			case it.label == "PAL" || it.label == "NTSC":
				cmd = ide.Command("machine.video." + strings.ToLower(it.label))
			default:
				continue // machine names differ from the IDs
			}
			if s.cmdEnabled(cmd) == it.disabled {
				t.Errorf("%s: command %v, row disabled %v", cmd, s.cmdEnabled(cmd), it.disabled)
			}
		}
	}
	// A command changes the file like the selector.
	s.runCommand("machine.exp.16k")
	b, _ := os.ReadFile(filepath.Join(s.ws.Project.Root, "pagezero.toml"))
	if !strings.Contains(string(b), `expansion = "16k"`) {
		t.Fatalf("file:\n%s", b)
	}
	// A machine without expansions has no expansion command.
	s.runCommand("machine.c128")
	if on, why := s.cmdState("machine.exp.8k"); on || why != whyVIC20 {
		t.Fatalf("expansion on a C128: %v %q", on, why)
	}
	if s.cmdDisabledReason("machine.exp.8k") != s.tr.T("palette_why_vic20") {
		t.Fatalf("reason %q", s.cmdDisabledReason("machine.exp.8k"))
	}
}

func TestMachineCommandsWhileBusyGiveAReason(t *testing.T) {
	h := projectWindow(t, map[string]string{"pagezero.toml": machineToml, "a.bas": "10 print 1\n"}, "a.bas")
	s := h.s
	s.dbgStatus.Active = true
	defer func() { s.dbgStatus.Active = false }()
	if on, why := s.cmdState("machine.c64"); on || why != whyBusy {
		t.Fatalf("busy: %v %q", on, why)
	}
	if s.cmdDisabledReason("machine.c64") != s.tr.T("tb_machine_busy") {
		t.Fatalf("reason %q", s.cmdDisabledReason("machine.c64"))
	}
	for _, top := range s.machineMenuItems() {
		if top.label != s.tr.T("tb_machine_menu") {
			continue
		}
		items := top.sub()
		if len(items) == 0 || items[0].label != s.tr.T("tb_machine_busy") || !items[0].disabled {
			t.Fatalf("no reason in the submenu: %+v", items[:1])
		}
	}
	s.setMachine("c64", "")
	if s.status != s.tr.T("tb_machine_busy") {
		t.Fatalf("status %q", s.status)
	}
	h.s.runCommand("machine.c64")
	if s.ws.Project.Machine != "vic20" {
		t.Fatalf("machine changed while busy: %q", s.ws.Project.Machine)
	}
}

func TestVideoStandardSaysWhenItApplies(t *testing.T) {
	tr := newHarness(t, "", nil).s.tr
	if got := tr.TF("tb_video_changed", map[string]any{"Video": "NTSC"}); !strings.Contains(got, "next start") {
		t.Fatalf("%q", got)
	}
}
