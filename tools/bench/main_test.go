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
	good := write("good.json", `{"first_frame_ms":150,"peak_rss_bytes":50000000,"idle_ms":10000,"idle_cpu_ms":5,"idle_frames":0,"process_cpu_ms":170,"go_version":"go1"}`)
	if _, err := readReport(good); err != nil {
		t.Errorf("good report: %v", err)
	}
	bad := map[string]string{
		"unknown field": `{"peak_rss_bytes":1,"extra":1}`,
		"negative":      `{"peak_rss_bytes":1,"idle_cpu_ms":-1}`,
		"no rss":        `{"first_frame_ms":1}`,
		"not json":      `peak_rss_bytes=1`,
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
	if _, err := loadBudgets("budgets.toml"); err != nil {
		t.Fatal(err)
	}
}
