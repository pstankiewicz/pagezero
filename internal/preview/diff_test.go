package preview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/toolchain"
)

func writeTree(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMakeDiff(t *testing.T) {
	res := []CompilerResult{
		{Kind: toolchain.CC65, Funcs: []FuncStat{{Name: "main", Bytes: 30, MinCycles: 20, MaxCycles: 21}, {Name: "sum", Bytes: 50, MinCycles: 90, MaxCycles: 96}},
			Total: FuncStat{Bytes: 80, MinCycles: 110, MaxCycles: 117}},
		{Kind: toolchain.Oscar64, Funcs: []FuncStat{{Name: "sum", Bytes: 12, MinCycles: 30, MaxCycles: 30}, {Name: "extra", Bytes: 3, MinCycles: 5, MaxCycles: 5}},
			Total: FuncStat{Bytes: 15, MinCycles: 35, MaxCycles: 35}},
		{Kind: toolchain.LLVMMOS, Err: errors.New("not found")},
	}
	tab := MakeDiff(res)
	if len(tab.Kinds) != 3 || len(tab.Rows) != 3 || len(tab.Totals) != 3 {
		t.Fatalf("%+v", tab)
	}
	if r := tab.Rows[0]; r.Name != "main" || !r.Cells[0].Present || r.Cells[1].Present || r.Cells[2].Present {
		t.Errorf("main: %+v", r)
	}
	if r := tab.Rows[1]; r.Name != "sum" || r.Cells[0].Bytes != 50 || r.Cells[1].Bytes != 12 || r.Cells[1].MaxCycles != 30 {
		t.Errorf("sum: %+v", r)
	}
	if r := tab.Rows[2]; r.Name != "extra" || r.Cells[0].Present || !r.Cells[1].Present {
		t.Errorf("extra: %+v", r)
	}
	if !tab.Totals[0].Present || tab.Totals[0].Bytes != 80 || tab.Totals[2].Present {
		t.Errorf("totals: %+v", tab.Totals)
	}
	if tab.Failed[toolchain.LLVMMOS] == nil || len(tab.Failed) != 1 {
		t.Errorf("failed: %v", tab.Failed)
	}
	// A compiler with errors has no figures either.
	tab = MakeDiff([]CompilerResult{{Kind: toolchain.CC65, Errors: 2, Funcs: []FuncStat{{Name: "x", Bytes: 1}}}})
	if len(tab.Rows) != 0 || tab.Failed[toolchain.CC65] == nil {
		t.Errorf("errors: %+v", tab)
	}
	// The row count is capped.
	var many []FuncStat
	for i := 0; i < MaxDiffRows+10; i++ {
		many = append(many, FuncStat{Name: "f" + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + string(rune('a'+i/676))})
	}
	if tab := MakeDiff([]CompilerResult{{Kind: toolchain.CC65, Funcs: many}}); len(tab.Rows) != MaxDiffRows {
		t.Errorf("%d rows", len(tab.Rows))
	}
	if tab := MakeDiff(nil); len(tab.Rows) != 0 || len(tab.Kinds) != 0 {
		t.Errorf("nil: %+v", tab)
	}
}

func TestCompareWithFakeCompilers(t *testing.T) {
	c := fakeCProvider(t)
	res, err := c.Compare(context.Background(), cReq(), []toolchain.Kind{toolchain.CC65, toolchain.Oscar64, toolchain.LLVMMOS})
	if err != nil || len(res) != 3 {
		t.Fatalf("%v %+v", err, res)
	}
	tab := MakeDiff(res)
	if len(tab.Failed) != 0 || len(tab.Rows) != 2 {
		t.Fatalf("table: %+v", tab)
	}
	for _, r := range tab.Rows {
		for i, cell := range r.Cells {
			if !cell.Present || cell.Bytes == 0 || cell.MinCycles == 0 {
				t.Errorf("%s/%s: %+v", r.Name, tab.Kinds[i], cell)
			}
		}
	}
	if tab.Totals[1].Bytes != 59 {
		t.Errorf("total %+v", tab.Totals[1])
	}

	// A compiler that is not set up gives an error entry, the others go on.
	p, _ := fakeTools(t)
	p.Oscar64 = ""
	c = C{Tools: ToolSource{Programs: func() toolchain.Programs { return p }}}
	res, err = c.Compare(context.Background(), cReq(), []toolchain.Kind{toolchain.Oscar64, toolchain.CC65})
	if err != nil || !errors.Is(res[0].Err, ErrNoTool) || res[1].Err != nil {
		t.Errorf("%v %+v", err, res)
	}
	// A done context stops the comparison.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Compare(ctx, cReq(), []toolchain.Kind{toolchain.CC65}); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}

func waitDiff(t *testing.T, d *Differ) DiffOutcome {
	t.Helper()
	for i := 0; i < 500; i++ {
		if o, ok := d.Take(); ok {
			return o
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no outcome")
	return DiffOutcome{}
}

func TestDiffer(t *testing.T) {
	c := fakeCProvider(t)
	woke := make(chan struct{}, 4)
	d := NewDiffer(c, func() { woke <- struct{}{} })
	defer d.Close()
	d.Start(cReq(), nil) // all three; only some are set up in other setups
	o := waitDiff(t, d)
	if o.Err != nil || len(o.Table.Rows) != 2 || o.Entry != "src/main.c" {
		t.Fatalf("%+v", o)
	}
	select {
	case <-woke:
	default:
		t.Error("no wake")
	}
	if d.Running() {
		t.Error("still running")
	}

	// Stop drops the outcome of a run in progress; the process is killed.
	t.Setenv("FAKE_SLEEP", "1")
	d.Start(cReq(), []toolchain.Kind{toolchain.Oscar64})
	if !d.Running() {
		t.Error("not running")
	}
	d.Stop()
	time.Sleep(300 * time.Millisecond)
	if _, ok := d.Take(); ok || d.Running() {
		t.Error("outcome of a stopped run")
	}
	// A new Start replaces the one in progress.
	d.Start(cReq(), []toolchain.Kind{toolchain.Oscar64})
	t.Setenv("FAKE_SLEEP", "")
	d.Start(cReq(), []toolchain.Kind{toolchain.CC65})
	o = waitDiff(t, d)
	if len(o.Results) != 1 || o.Results[0].Kind != toolchain.CC65 {
		t.Errorf("%+v", o.Results)
	}
	d.Close()
	d.Start(cReq(), nil) // after Close nothing starts
	time.Sleep(100 * time.Millisecond)
	if _, ok := d.Take(); ok {
		t.Error("started after Close")
	}
}

func TestServiceRunsExternalOnDemandOnly(t *testing.T) {
	c := fakeCProvider(t)
	svc := NewService(Config{Providers: append(Builtin(), c), Debounce: 10 * time.Millisecond})
	defer svc.Close()
	svc.SetVisible(true)
	req := cReq()
	req.Options = map[string]string{"compiler": "oscar64"}
	svc.Changed(req) // not trusted: nothing runs
	time.Sleep(150 * time.Millisecond)
	if _, ok := svc.Take(); ok {
		t.Fatal("an external provider ran without a request")
	}
	svc.Refresh(req)
	var o Outcome
	for i := 0; i < 500; i++ {
		var ok bool
		if o, ok = svc.Take(); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if o.Provider != "c" || o.Err != nil || o.Listing == nil || len(o.Listing.Rows) == 0 {
		t.Fatalf("%+v", o)
	}
	svc.SetTrusted(true)
	svc.Changed(req)
	for i := 0; i < 500; i++ {
		if _, ok := svc.Take(); ok {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("trusted folder: no build")
}
