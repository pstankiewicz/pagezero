package format

import "testing"

const sbSrc = "PRINT   \"hello  world\"\nIF a>1 THEN\nprint 1\nELSE\nfor i=1 to 3\nprint i\nnext\nend if\ndo while x\n  print 'c\nloop\nsub foo(a)\nprint a\nend sub\nlabel: print 1\ndata 1,  2\nasm\n  a9 00\nend asm\n"

const sbWant = "print \"hello  world\"\nif a>1 then\n  print 1\nelse\n  for i=1 to 3\n    print i\n  next\nend if\ndo while x\n  print 'c\nloop\nsub foo(a)\n  print a\nend sub\nlabel: print 1\ndata 1,  2\nasm\n  a9 00\nend asm\n"

func TestSBasic(t *testing.T) {
	got := string(SBasic([]byte(sbSrc), BasicOptions{}))
	if got != sbWant {
		t.Fatalf("got:\n%s\nwant:\n%s", got, sbWant)
	}
}

func TestSBasicIdempotentAndCase(t *testing.T) {
	once := SBasic([]byte(sbSrc), BasicOptions{KeywordCase: "upper", Indent: 4})
	twice := SBasic(once, BasicOptions{KeywordCase: "upper", Indent: 4})
	if string(once) != string(twice) {
		t.Fatalf("not idempotent:\n%s\n%s", once, twice)
	}
	if got := string(SBasic([]byte("if a then\r\nprint \"x\"\r\nend if\r\n"), BasicOptions{KeywordCase: "keep"})); got != "if a then\r\n  print \"x\"\r\nend if\r\n" {
		t.Fatalf("CRLF/keep: %q", got)
	}
}

func TestSBasicVersion2Blocks(t *testing.T) {
	src := "function f(a)\nlocal b\nselect case a\ncase 1, 2\nb = 1\ncase else\nrepeat\nb = b + 1\nuntil b > 3\nend select\nreturn b\nend function\nproc p()\nwhile x\nx = x - 1\nend while\nend proc\ncase = 1\n"
	want := "function f(a)\n  local b\n  select case a\n    case 1, 2\n      b = 1\n    case else\n      repeat\n        b = b + 1\n      until b > 3\n  end select\n  return b\nend function\nproc p()\n  while x\n    x = x - 1\n  end while\nend proc\ncase = 1\n"
	got := string(SBasic([]byte(src), BasicOptions{}))
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if again := string(SBasic([]byte(got), BasicOptions{})); again != got {
		t.Fatalf("not idempotent:\n%s", again)
	}
}

func TestSBasicContinuationAndAsm(t *testing.T) {
	src := "if a then\nprint 1, \\\n2\nend if\n"
	got := string(SBasic([]byte(src), BasicOptions{}))
	if got != "if a then\n  print 1, \\\n    2\nend if\n" {
		t.Fatalf("got %q", got)
	}
}

func TestBasicV2(t *testing.T) {
	src := "  10    print \"a \"  \n20PRINT x\n30 print \"open  \n; note\n40\n"
	want := "10 print \"a \"\n20 PRINT x\n30 print \"open  \n; note\n40\n"
	got := string(Basic([]byte(src)))
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if string(Basic([]byte(got))) != got {
		t.Fatal("not idempotent")
	}
}
