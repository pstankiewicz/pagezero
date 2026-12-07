package basic

import (
	"strings"
	"testing"
	"time"
)

// The statements of a line are parts of its tokens, not copies, and the
// tokens take no more room than they need: a listing in capitals is a token
// per letter, and copies made a 40 KB program cost over 12 MB.
func TestAssistTokensAreNotCopied(t *testing.T) {
	line := "10 PRINT \"SCORE: \";S%:IF S%>3 THEN GOSUB 70:POKE 53280,1\n"
	p := parseProgram([]byte(strings.Repeat(line, 200)), nil)
	if len(p.lines) != 200 {
		t.Fatalf("%d lines", len(p.lines))
	}
	for _, l := range p.lines {
		if len(l.toks) == 0 || cap(l.toks) != len(l.toks) {
			t.Fatalf("line %d: %d tokens, capacity %d", l.idx, len(l.toks), cap(l.toks))
		}
		n := 0
		for _, st := range l.stmts {
			n += len(st)
			for i := range st {
				if &st[i] != &l.toks[st[i].tokIndex(l)] {
					t.Fatalf("line %d: a statement is a copy", l.idx)
				}
			}
		}
		colons := 0
		for _, tk := range l.toks {
			if tk.kind == tColon {
				colons++
			}
		}
		if n+colons != len(l.toks) || len(l.stmts) != len(l.conds) {
			t.Fatalf("line %d: %d tokens in %d statements, %d colons, %d tokens", l.idx, n, len(l.stmts), colons, len(l.toks))
		}
	}
}

// tokIndex finds a token of a line by its columns (tests only).
func (t atok) tokIndex(l *aLine) int {
	for i, x := range l.toks {
		if x.s == t.s && x.e == t.e && x.kind == t.kind {
			return i
		}
	}
	return -1
}

// findings returns the findings of a code, as "line:col".
func findingsOf(src, code string) []Finding {
	var out []Finding
	for _, f := range Assist([]byte(src), nil) {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

func TestAssistRules(t *testing.T) {
	cases := []struct {
		name, src, code string
		line            int // 1-based line of the first finding; 0: none wanted
		key             string
	}{
		// names
		{"same variable", "10 score1=1:scale=2\n20 print scale\n", CodeSameVariable, 1, "bas_same_var"},
		{"names apart", "10 sa=1:sb=2\n", CodeSameVariable, 0, ""},
		{"suffix apart", "10 sc=1:sc$=\"\":sc%=2\n", CodeSameVariable, 0, ""},
		{"keyword in name", "10 fort=1\n", CodeKeywordName, 1, "bas_keyword_name"},
		{"no keyword in name", "10 for t=1 to 2:next\n", CodeKeywordName, 0, ""},
		// loops
		{"next without any for", "10 print\n20 next\n", CodeNextWithoutFor, 2, "bas_next_no_for_any"},
		{"next of a variable no for sets", "10 for i=1 to 2\n20 next j\n", CodeNextWithoutFor, 2, "bas_next_no_for"},
		{"next with its for", "10 for i=1 to 2\n20 next i\n", CodeNextWithoutFor, 0, ""},
		{"loops cross", "10 for i=1 to 2\n20 for j=1 to 2\n30 next i\n40 next j\n", CodeNextCross, 3, "bas_next_cross"},
		{"loops nest", "10 for i=1 to 2\n20 for j=1 to 2\n30 next j\n40 next i\n", CodeNextCross, 0, ""},
		{"next j,i", "10 for i=1 to 2:for j=1 to 2:next j,i\n", CodeNextCross, 0, ""},
		{"eleven loops", "10 for a=1 to 2:for b=1 to 2:for c=1 to 2:for d=1 to 2:for e=1 to 2:for f=1 to 2\n" +
			"20 for g=1 to 2:for h=1 to 2:for i=1 to 2:for j=1 to 2:for k=1 to 2\n30 next\n", CodeForDepth, 2, "bas_for_depth"},
		{"ten loops", "10 for a=1 to 2:for b=1 to 2:for c=1 to 2:for d=1 to 2:for e=1 to 2:for f=1 to 2\n" +
			"20 for g=1 to 2:for h=1 to 2:for i=1 to 2:for j=1 to 2\n30 next\n", CodeForDepth, 0, ""},
		{"for again resets", "10 for i=1 to 2:for i=1 to 3:for i=1 to 4:for i=1 to 5:for i=1 to 6:for i=1 to 7\n" +
			"20 for i=1 to 2:for i=1 to 2:for i=1 to 2:for i=1 to 2:for i=1 to 2\n30 next\n", CodeForDepth, 0, ""},
		// subroutines and flow
		{"recursion", "10 gosub 100\n20 end\n100 gosub 100\n110 return\n", CodeGosubRecursion, 3, "bas_gosub_recursive"},
		{"no recursion", "10 gosub 100\n20 end\n100 gosub 200\n110 return\n200 return\n", CodeGosubRecursion, 0, ""},
		{"return in main", "10 print\n20 return\n", CodeReturnNoGosub, 2, "bas_return_main"},
		{"return in sub", "10 gosub 100\n20 end\n100 return\n", CodeReturnNoGosub, 0, ""},
		{"fall into sub", "10 gosub 100\n20 print\n100 print\n110 return\n", CodeFallInto, 2, "bas_fall_into"},
		{"end before sub", "10 gosub 100\n20 end\n100 print\n110 return\n", CodeFallInto, 0, ""},
		{"if then end is no end", "10 gosub 100\n20 if a then end\n100 return\n", CodeFallInto, 2, "bas_fall_into"},
		{"unreachable", "10 goto 40\n20 print\n30 print\n40 end\n", CodeUnreachable, 2, "bas_unreachable"},
		{"after end", "10 end\n20 print\n", CodeUnreachable, 2, "bas_unreachable"},
		{"reachable by goto", "10 goto 30\n20 end\n30 goto 20\n", CodeUnreachable, 0, ""},
		{"data after end is fine", "10 read a:end\n20 data 1\n", CodeUnreachable, 0, ""},
		{"on goto runs on", "10 on x goto 30\n20 end\n30 end\n", CodeUnreachable, 0, ""},
		{"if goto runs on", "10 if x goto 30\n20 end\n30 end\n", CodeUnreachable, 0, ""},
		{"no flow in dialect", "#dialect simons\n10 end\n20 print\n", CodeUnreachable, 0, ""},
		{"line after gosub runs", "10 gosub 30\n20 end\n30 return\n", CodeUnreachable, 0, ""},
		// arrays
		{"array without dim", "10 a(11)=1\n", CodeArrayNoDim, 1, "bas_array_no_dim"},
		{"array within ten", "10 a(10)=1\n", CodeArrayNoDim, 0, ""},
		{"array index past dim", "10 dim a(5)\n20 a(6)=1\n", CodeArrayNoDim, 2, "bas_array_bound"},
		{"array with dim", "10 dim a(20)\n20 a(20)=1\n", CodeArrayNoDim, 0, ""},
		{"dim later counts", "10 goto 30\n20 a(15)=1:end\n30 dim a(20):goto 20\n", CodeArrayNoDim, 0, ""},
		{"index from a variable", "10 a(i)=1\n", CodeArrayNoDim, 0, ""},
		{"dim twice", "10 dim a(5)\n20 dim a(6)\n", CodeRedim, 2, "bas_redim"},
		{"dim after use", "10 a(1)=1\n20 dim a(5)\n", CodeRedim, 2, "bas_dim_after_use"},
		{"dims of two arrays", "10 dim a(5),b(5)\n", CodeRedim, 0, ""},
		// DEF FN
		{"fn without def", "10 print fn f(1)\n", CodeFnUndefined, 1, "bas_fn_undefined"},
		{"fn with def", "10 def fn f(x)=x*2\n20 print fn f(1)\n", CodeFnUndefined, 0, ""},
		{"fn of two letters", "10 def fn ab(x)=x\n20 print fn abc(1)\n", CodeFnUndefined, 0, ""},
		// constants
		{"poke value", "10 poke 1024,256\n", CodeRange, 1, "bas_byte"},
		{"poke address", "10 poke 65536,1\n", CodeRange, 1, "bas_address"},
		{"poke fine", "10 poke 53280,0:poke 65535,255\n", CodeRange, 0, ""},
		{"negative address", "10 x=peek(-1)\n", CodeRange, 1, "bas_address"},
		{"sys address", "10 sys 70000\n", CodeRange, 1, "bas_address"},
		{"wait mask", "10 wait 198,256\n", CodeRange, 1, "bas_byte"},
		{"chr$", "10 print chr$(300)\n", CodeRange, 1, "bas_byte"},
		{"chr$ fine", "10 print chr$(147)\n", CodeRange, 0, ""},
		{"overflow", "10 x=2e38\n", CodeRange, 1, "bas_overflow"},
		{"no overflow", "10 x=1.7e38\n", CodeRange, 0, ""},
		{"integer range", "10 a%=32768\n", CodeRange, 1, "bas_int_range"},
		{"integer fine", "10 a%=-32768\n", CodeRange, 0, ""},
		{"division by zero", "10 x=5/0\n", CodeRange, 1, "bas_div_zero"},
		{"division by 0.5", "10 x=5/0.5\n", CodeRange, 0, ""},
		{"zero in a string", "10 print \"5/0\"\n", CodeRange, 0, ""},
		{"poke in rem", "10 rem poke 1,300\n", CodeRange, 0, ""},
		// READ and DATA
		{"read without data", "10 read a\n", CodeOutOfData, 1, "bas_no_data"},
		{"reads more than data", "10 for i=1 to 4:read a:next\n20 data 1,2,3\n", CodeOutOfData, 1, "bas_out_of_data"},
		{"reads as many", "10 for i=1 to 3:read a:next\n20 data 1,2,3\n", CodeOutOfData, 0, ""},
		{"read count unknown", "10 for i=1 to n:read a:next\n20 data 1,2,3\n", CodeOutOfData, 0, ""},
		{"restore", "10 read a,b:restore:read c,d\n20 data 1,2\n", CodeOutOfData, 0, ""},
		{"goto makes it unknown", "10 read a,b\n20 goto 10\n30 data 1,2\n", CodeOutOfData, 0, ""},
		{"strings in data", "10 read a$,b$\n20 data \"x,y\",z\n", CodeOutOfData, 0, ""},
		// types
		{"string to number", "10 a=\"x\"\n", CodeTypeMismatch, 1, "bas_type_str_to_num"},
		{"number to string", "10 a$=5\n", CodeTypeMismatch, 1, "bas_type_num_to_str"},
		{"string function", "10 a=chr$(65)\n", CodeTypeMismatch, 1, "bas_type_str_to_num"},
		{"comparison is a number", "10 a=a$=\"x\"\n", CodeTypeMismatch, 0, ""},
		{"types agree", "10 a$=chr$(65)+b$:a=len(a$):a(1)=2:a$(1)=\"x\"\n", CodeTypeMismatch, 0, ""},
		{"array element", "10 a$(1)=3\n", CodeTypeMismatch, 1, "bas_type_num_to_str"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := findingsOf(c.src, c.code)
			if c.line == 0 {
				if len(got) != 0 {
					t.Fatalf("want none, got %v", got)
				}
				return
			}
			if len(got) == 0 {
				t.Fatalf("want %s on line %d, got none (all: %v)", c.code, c.line, Assist([]byte(c.src), nil))
			}
			f := got[0]
			if f.Line+1 != c.line || f.Key != c.key {
				t.Fatalf("got %v key %s, want line %d key %s", f.Diagnostic, f.Key, c.line, c.key)
			}
			if f.Message == "" || strings.Contains(f.Message, "%!") || f.Why == "" || strings.Contains(f.Why, "%!") {
				t.Fatalf("message %q why %q", f.Message, f.Why)
			}
			if _, ok := english[f.WhyKey]; !ok {
				t.Fatalf("why key %q has no text", f.WhyKey)
			}
		})
	}
}

// applyFix makes the edits of a fix, as the editor does.
func applyFix(src string, f Fix) string {
	out := src
	for i := len(f.Edits) - 1; i >= 0; i-- {
		e := f.Edits[i]
		out = out[:e.Start] + e.Text + out[e.End:]
	}
	return out
}

func TestAssistFixes(t *testing.T) {
	cases := []struct {
		name, src, code, title, want string
	}{
		{"rename same variable", "10 sc=1:scale=2\n20 print scale\n30 print sc\n", CodeSameVariable, "Rename SCALE to S",
			"10 sc=1:s=2\n20 print s\n30 print sc\n"},
		{"rename keyword in name", "10 fort=1\n20 print fort\n", CodeKeywordName, "Rename FORT to F",
			"10 f=1\n20 print f\n"},
		{"rename keeps the suffix", "10 done$=\"x\"\n20 print done$\n", CodeKeywordName, "Rename DONE$ to DA$",
			"10 da$=\"x\"\n20 print da$\n"},
		{"nearest line", "10 goto 25\n20 end\n30 end\n", CodeTarget, "Jump to line 20 instead",
			"10 goto 20\n20 end\n30 end\n"},
		{"create line for goto", "10 goto 25\n20 end\n30 end\n", CodeTarget, "Create line 25 (REM)",
			"10 goto 25\n20 end\n25 rem\n30 end\n"},
		{"create a subroutine at the end", "10 gosub 100\n20 end\n", CodeTarget, "Create line 100 (RETURN)",
			"10 gosub 100\n20 end\n100 return\n"},
		{"insert end as a line", "10 gosub 100\n20 print\n100 print\n110 return\n", CodeFallInto, "End the program after line 20",
			"10 gosub 100\n20 print\n30 end\n100 print\n110 return\n"},
		{"insert end in the line", "10 gosub 21\n20 print\n21 return\n", CodeFallInto, "End the program after line 20",
			"10 gosub 21\n20 print:end\n21 return\n"},
		{"add dim", "10 a(15)=1:a(3)=2\n20 print a(12)\n", CodeArrayNoDim, "Add DIM A(15) at the start",
			"10 dim a(15):a(15)=1:a(3)=2\n20 print a(12)\n"},
		{"add dim of two dimensions", "10 b(2,20)=1\n", CodeArrayNoDim, "Add DIM B(10,20) at the start",
			"10 dim b(10,20):b(2,20)=1\n"},
		{"add dim as a line when the first is jumped to", "10 a(15)=1\n20 goto 10\n", CodeArrayNoDim, "Add DIM A(15) at the start",
			"9 dim a(15)\n10 a(15)=1\n20 goto 10\n"},
		{"def fn", "10 print fn f(1)\n", CodeFnUndefined, "Add DEF FNF(X)=X at the start",
			"10 def fnf(x)=x:print fn f(1)\n"},
		{"low byte", "10 poke 1024,300\n", CodeRange, "Use 44 (the low byte)", "10 poke 1024,44\n"},
		{"wrap in val", "10 a=b$\n", CodeTypeMismatch, "Write VAL(B$)", "10 a=val(b$)\n"},
		{"wrap in str$", "10 a$=5\n", CodeTypeMismatch, "Write STR$(5)", "10 a$=str$(5)\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var fix *Fix
			for _, f := range findingsOf(c.src, c.code) {
				for k := range f.Fixes {
					if f.Fixes[k].Title == c.title {
						fix = &f.Fixes[k]
					}
				}
			}
			if fix == nil {
				var titles []string
				for _, f := range Assist([]byte(c.src), nil) {
					for _, x := range f.Fixes {
						titles = append(titles, f.Code+": "+x.Title)
					}
				}
				t.Fatalf("no fix %q; fixes: %q", c.title, titles)
			}
			if got := applyFix(c.src, *fix); got != c.want {
				t.Fatalf("got\n%q\nwant\n%q", got, c.want)
			}
			// the fixed program no longer has the finding there
			for _, f := range Assist([]byte(c.want), nil) {
				if f.Code == c.code && f.Key != "bas_same_var" && c.code != CodeTarget {
					t.Errorf("still %v", f.Diagnostic)
				}
			}
		})
	}
}

func TestAssistNoRenameInsideWord(t *testing.T) {
	// SC of SCORE (SC OR E) is no name of its own to rename
	for _, f := range findingsOf("10 score=1:scale=2\n", CodeSameVariable) {
		for _, x := range f.Fixes {
			for _, e := range x.Edits {
				if e.Start == 3 {
					t.Fatalf("renames SC inside SCORE: %v", x)
				}
			}
		}
	}
}

func TestAssistFreshNameAvoidsKeywordsAndUsedNames(t *testing.T) {
	p := parseProgram([]byte("10 t=1:ta=2:tb=3\n"), V2)
	n, ok := p.freshName('t')
	if !ok || n == "t" || n == "ta" || n == "tb" || n == "ti" || n == "to" {
		t.Fatalf("fresh %q", n)
	}
}

func TestAssistCRLF(t *testing.T) {
	src := "10 poke 1024,300\r\n20 poke 1024,300\r\n"
	got := findingsOf(src, CodeRange)
	if len(got) != 2 || got[1].Line != 1 {
		t.Fatalf("%v", got)
	}
	if out := applyFix(src, got[1].Fixes[0]); out != "10 poke 1024,300\r\n20 poke 1024,44\r\n" {
		t.Fatalf("%q", out)
	}
}

func TestAssistLinear(t *testing.T) {
	// The time of 6000 lines against 1500: about 4 times as long when the
	// checks are linear, 16 when quadratic. A ratio, so that a slow machine
	// or the race detector does not fail it.
	took := func(n int) time.Duration {
		var b strings.Builder
		for i := 1; i <= n; i++ {
			b.WriteString(itoaTest(i*10) + " gosub " + itoaTest((i%50+1)*10) + ":a(" + itoaTest(i%20) + ")=x/0:for i=1 to 2:read q\n")
		}
		src := []byte(b.String())
		best := time.Duration(1 << 62)
		for range 2 {
			start := time.Now()
			Assist(src, nil)
			best = min(best, time.Since(start))
		}
		return best
	}
	small, big := took(1500), took(6000)
	if big > 10*small+50*time.Millisecond {
		t.Fatalf("1500 lines took %v, 6000 took %v", small, big)
	}
}

func itoaTest(n int) string {
	return strings.TrimSpace(strings.Repeat(" ", 0) + func() string {
		s := ""
		if n == 0 {
			return "0"
		}
		for n > 0 {
			s = string(rune('0'+n%10)) + s
			n /= 10
		}
		return s
	}())
}

func TestAssistTooBig(t *testing.T) {
	src := []byte("10 poke 1,300\n" + strings.Repeat("rem\n", MaxAssistBytes/4+1))
	for _, f := range Assist(src, nil) {
		if f.Code == CodeRange {
			t.Fatal("a source over the limit got the assistant's checks")
		}
	}
}

// FuzzAssist checks that no text breaks the assistant and that every fix is
// well formed: edits inside the source, sorted, not overlapping.
func FuzzAssist(f *testing.F) {
	seedFuzz(f)
	for _, s := range []string{
		"10 gosub 100\n20 print\n100 gosub 100\n110 return\n", "10 a(15)=1:dim a(3)\n", "10 for i=1 to 5:read a:next\n20 data 1,\"2\",\n",
		"10 poke 1024,300:x=1/0:a%=99999:a$=5\n", "10 on x gosub 10,20,30\n20 next\n", "10 print fn x(1)\n20 goto 5\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		for _, fd := range Assist(src, nil) {
			if fd.Line < 0 || fd.Col < 0 || fd.End < fd.Col {
				t.Fatalf("bad place %v", fd.Diagnostic)
			}
			for _, x := range fd.Fixes {
				prev := 0
				for _, e := range x.Edits {
					if e.Start < prev || e.End < e.Start || e.End > len(src) {
						t.Fatalf("bad edit %v of %q in %d bytes", e, x.Title, len(src))
					}
					prev = e.End
				}
			}
		}
		AssistChecks(src, Simons, AllChecks)
	})
}
