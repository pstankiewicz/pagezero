package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMedian(t *testing.T) {
	if got := median([]float64{3, 1, 2}); got != 2 {
		t.Errorf("odd: got %v", got)
	}
	if got := median([]float64{4, 1, 3, 2}); got != 2.5 {
		t.Errorf("even: got %v", got)
	}
}

func TestReadReport(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("good.json", `{"first_frame_ms":150,"memory_bytes":50000000,"idle_ms":10000,"idle_cpu_ms":5,"idle_frames":0,"process_cpu_ms":170,"go_version":"go1"}`)
	if _, err := readReport(good); err != nil {
		t.Errorf("good report: %v", err)
	}
	split := write("split.json", `{"memory_bytes":50000000,"key_handoff_p50_ms":200,"key_handoff_p99_ms":210,"key_after_p50_ms":1,"key_after_p99_ms":2}`)
	if r, err := readReport(split); err != nil || r.KeyHandoffP50 != 200 || r.KeyAfterP99 != 2 {
		t.Errorf("split report: %+v, %v", r, err)
	}
	bad := map[string]string{
		"unknown field": `{"memory_bytes":1,"extra":1}`,
		"negative":      `{"memory_bytes":1,"idle_cpu_ms":-1}`,
		"no memory":     `{"first_frame_ms":1}`,
		"not json":      `memory_bytes=1`,
		"too large":     `{"go_version":"` + strings.Repeat("x", maxReportBytes) + `"}`,
	}
	for name, s := range bad {
		if _, err := readReport(write(strings.ReplaceAll(name, " ", "_")+".json", s)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestLimitedWriter(t *testing.T) {
	var sb strings.Builder
	w := &limitedWriter{w: &sb, n: 4}
	for _, s := range []string{"ab", "cdef", "gh"} {
		if n, err := w.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	if sb.String() != "abcd" {
		t.Errorf("kept %q, want abcd", sb.String())
	}
}

func TestBudgetFile(t *testing.T) {
	base, why, err := loadBudgets("budgets.toml", "")
	if err != nil || why != "" {
		t.Fatalf("base: %v %q", err, why)
	}
	for _, r := range []string{"linux-amd64", "linux-arm64", "macos-amd64", "no-such-runner"} {
		if _, _, err := loadBudgets("budgets.toml", r); err != nil {
			t.Errorf("%s: %v", r, err)
		}
	}
	mac, why, _ := loadBudgets("budgets.toml", "macos-amd64")
	if mac.StartupMS != 2*base.StartupMS || mac.RAMNoProjectMB != base.RAMNoProjectMB || why == "" {
		t.Errorf("macos-amd64 override: %+v %q", mac, why)
	}
}

func TestBudgetOverrideNeedsReason(t *testing.T) {
	p := filepath.Join(t.TempDir(), "b.toml")
	data := "startup_ms = 1\nram_no_project_mb = 1\nbinary_mb = 1\nidle_cpu_percent = 0\nidle_fps = 0\nopen_1mb_ms = 1\nkey_p99_ms = 1\nram_project_mb = 1\ninstaller_mb = 1\n[runner.x]\nstartup_ms = 2\n"
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadBudgets(p, "x"); err == nil {
		t.Error("override without reason accepted")
	}
}
