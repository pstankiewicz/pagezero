package debuginfo

import "testing"

func TestResolve(t *testing.T) {
	unix := Resolver{Root: "/home/u/proj", Dir: "/home/u/proj/src"}
	win := Resolver{Root: `C:\Users\u\proj`, FoldCase: true}
	unc := Resolver{Root: `\\srv\share\proj`, FoldCase: true}
	cases := []struct {
		r    Resolver
		raw  string
		want string // "" = refused
	}{
		{unix, "main.asm", "src/main.asm"},
		{unix, "./inc/../main.asm", "src/main.asm"},
		{unix, "../lib/x.asm", "lib/x.asm"},
		{unix, "../../out.asm", ""}, // above the project
		{unix, "../../proj2/x.asm", ""},
		{unix, "/home/u/proj/a/b.asm", "a/b.asm"},
		{unix, "/home/u/proj/../other/b.asm", ""},
		{unix, "/home/u/proj", ""}, // the folder itself
		{unix, "/home/u/projx/a.asm", ""},
		{unix, "/etc/passwd", ""},
		{unix, `inc\lib.asm`, "src/inc/lib.asm"}, // a Windows listing opened here
		{unix, `C:\proj\a.asm`, ""},              // another OS's absolute path
		{unix, "", ""},
		{unix, "a\x00b", ""},
		{unix, "a\nb", ""},
		{unix, "C:name", ""},
		{win, `C:\Users\u\proj\src\Main.asm`, "src/Main.asm"},
		{win, `c:/users/U/PROJ/src/Main.asm`, "src/Main.asm"}, // drive and folders fold case
		{win, `src\Main.asm`, "src/Main.asm"},
		{win, `C:\\Users\\u\\proj\\src\\Main.asm`, "src/Main.asm"}, // escaped backslashes
		{win, `D:\Users\u\proj\a.asm`, ""},
		{win, `C:\Users\u\proj\..\x.asm`, ""},
		{win, `C:\Users\u\projx\a.asm`, ""},
		{win, `/Users/u/proj/a.asm`, ""},
		{unc, `\\srv\share\proj\a.asm`, "a.asm"},
		{unc, `\\other\share\proj\a.asm`, ""},
		{unc, `/srv/share/proj/a.asm`, ""},
	}
	for _, c := range cases {
		got, ok := c.r.Resolve(c.raw)
		if c.want == "" && ok || c.want != "" && (!ok || got != c.want) {
			t.Errorf("Resolve(%q) with root %q = %q, %v; want %q", c.raw, c.r.Root, got, ok, c.want)
		}
	}
	long := make([]byte, maxPath+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, ok := unix.Resolve(string(long)); ok {
		t.Error("an overlong path was accepted")
	}
}

func TestResolveSkipAndExists(t *testing.T) {
	r := Resolver{
		Root: "/proj", Skip: []string{"build/obj", `gen\`},
		Exists: func(rel string) bool { return rel != "runtime/popa.s" },
	}
	for raw, ok := range map[string]bool{
		"game.c": true, "build/obj/game.c.s": false, "build/objects/x.s": true, "build/obj": false,
		"gen/a.s": false, "generated/a.s": true, "runtime/popa.s": false,
	} {
		if _, got := r.Resolve(raw); got != ok {
			t.Errorf("Resolve(%q) = %v, want %v", raw, got, ok)
		}
	}
	if _, ok := (Resolver{Root: "relative"}).Resolve("a"); ok {
		t.Error("a relative Root must not resolve anything")
	}
}
