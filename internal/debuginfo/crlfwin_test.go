package debuginfo

import (
	"reflect"
	"strings"
	"testing"
)

// CRLF line ends and Windows paths in the DASM, KickAssembler and ld65 files:
// a file written on Windows must give the same map as its LF form.

func TestDASMCRLFAndWindowsPaths(t *testing.T) {
	rows := []string{
		`------- FILE src\main.asm LEVEL 1 PASS 2`,
		dasmRow(4, 0x1000, false, ' ', []byte{0xa9, 0}, "start lda #0"),
		`------- FILE C:\Users\u\proj\src\lib.asm LEVEL 2 PASS 2`,
		tabit(dasmRow(1, 0x1002, false, ' ', []byte{0x60}, "util rts")),
		`------- FILE src\main.asm`,
		dasmRow(9, 0x1003, false, ' ', []byte{0x4c, 0, 0x10}, "jmp start"),
	}
	r := Resolver{Root: `C:\Users\u\proj`, FoldCase: true}
	lf := parse(t, r, DASMListing, strings.Join(rows, "\n")+"\n")
	crlf := parse(t, r, DASMListing, strings.Join(rows, "\r\n")+"\r\n")
	want := "1000-1002 src/main.asm:4\n1002-1003 src/lib.asm:1\n1003-1006 src/main.asm:9\n"
	for name, in := range map[string]*Info{"LF": lf, "CRLF": crlf} {
		if got := dump(in); got != want {
			t.Errorf("%s: got\n%swant\n%s", name, got, want)
		}
	}
	sym := "--- Symbol List (sorted by symbol)\r\nstart                    1000 \r\nborder                   d020 (R )\r\n--- End of Symbol List.\r\n"
	in := parse(t, r, DASMSymbols, sym)
	for n, a := range map[string]uint16{"start": 0x1000, "border": 0xD020} {
		if s, ok := in.Lookup(n); !ok || s.Addr != a {
			t.Errorf("%s: %+v %v", n, s, ok)
		}
	}
}

func TestDASMPathsOutsideRootAreDropped(t *testing.T) {
	data := "------- FILE ..\\..\\evil.asm LEVEL 1 PASS 2\r\n" +
		dasmRow(1, 0x1000, false, ' ', []byte{0xea}, "nop") + "\r\n" +
		"------- FILE D:\\other\\a.asm LEVEL 1 PASS 2\r\n" +
		dasmRow(1, 0x1001, false, ' ', []byte{0xea}, "nop") + "\r\n"
	in := parse(t, Resolver{Root: `C:\Users\u\proj`, FoldCase: true}, DASMListing, data)
	if in.NumLines() != 0 {
		t.Errorf("lines outside the project were kept: %q", dump(in))
	}
}

func TestKickDumpCRLFAndWindowsPaths(t *testing.T) {
	dump := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\r\n<C64debugger version=\"1.0\">\r\n<Sources>\r\n" +
		"0,C:\\Users\\u\\proj\\main.asm\r\n1,C:\\Users\\u\\proj\\inc\\lib.asm\r\n2,D:\\elsewhere\\x.asm\r\n3,..\\..\\evil.asm\r\n</Sources>\r\n" +
		"<Segment name=\"Default\" values=\"start,end,file_index,line1,col1,line2,col2\">\r\n" +
		"$0801,$080c,0,1,1,1,40\r\n$080d,$0810,1,2,5,2,20\r\n$0811,$0812,2,1,1,1,9\r\n$0813,$0814,3,1,1,1,9\r\n</Segment>\r\n</C64debugger>\r\n"
	in := parse(t, Resolver{Root: `C:\Users\u\proj`, FoldCase: true}, KickDebugDump, dump)
	want := "0801-080D main.asm:1\n080D-0811 inc/lib.asm:2\n"
	if got := dumpInfo(in); got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

// dumpInfo is dump under a name the local variable above does not shadow.
func dumpInfo(in *Info) string { return dump(in) }

// ld65 escapes a backslash in a name as two.
func TestLd65CRLFAndWindowsPaths(t *testing.T) {
	text := "version\tmajor=2,minor=0\r\n" +
		"file\tid=0,name=\"src\\\\game.s\",size=1,mtime=0x0,mod=0\r\n" +
		"file\tid=1,name=\"C:\\\\Users\\\\u\\\\proj\\\\src\\\\sub.s\",size=1,mtime=0x0,mod=1\r\n" +
		"file\tid=2,name=\"D:\\\\sdk\\\\lib.s\",size=1,mtime=0x0,mod=2\r\n" +
		"file\tid=3,name=\"..\\\\..\\\\evil.s\",size=1,mtime=0x0,mod=3\r\n" +
		"seg\tid=0,name=\"CODE\",start=0x000810,size=0x0020,addrsize=absolute,type=ro\r\n" +
		"span\tid=0,seg=0,start=0,size=3\r\nspan\tid=1,seg=0,start=3,size=1\r\n" +
		"span\tid=2,seg=0,start=4,size=1\r\nspan\tid=3,seg=0,start=5,size=1\r\n" +
		"line\tid=0,file=0,line=3,type=1,span=0\r\nline\tid=1,file=1,line=2,span=1\r\n" +
		"line\tid=2,file=2,line=5,span=2\r\nline\tid=3,file=3,line=1,span=3\r\n"
	r := Resolver{Root: `C:\Users\u\proj`, FoldCase: true, Exists: func(string) bool { return true }}
	in := parse(t, r, Ld65DbgFile, text)
	if got := in.AddrsOf("src/game.s", 3); !reflect.DeepEqual(got, []Range{{0x810, 0x813}}) {
		t.Errorf("game.s:3 = %v", got)
	}
	if got := in.AddrsOf("src/sub.s", 2); !reflect.DeepEqual(got, []Range{{0x813, 0x814}}) {
		t.Errorf("sub.s:2 = %v", got)
	}
	if !reflect.DeepEqual(in.Files(), []string{"src/game.s", "src/sub.s"}) {
		t.Errorf("files %v", in.Files())
	}
}
