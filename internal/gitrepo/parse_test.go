package gitrepo

import (
	"runtime"
	"strings"
	"testing"
)

func nul(parts ...string) []byte { return []byte(strings.Join(parts, "\x00") + "\x00") }

func TestParseStatus(t *testing.T) {
	data := nul(
		"# branch.oid 0123456789abcdef0123456789abcdef01234567",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +2 -1",
		"1 .M N... 100644 100644 100644 aaaa bbbb src/a file.asm",
		"1 M. N... 100644 100644 100644 aaaa bbbb b.asm",
		"1 MM N... 100644 100644 100644 aaaa bbbb both.asm",
		"1 A. N... 000000 100644 100644 0000 bbbb new.asm",
		"1 .D N... 100644 100644 000000 aaaa bbbb gone.asm",
		"2 R. N... 100644 100644 100644 aaaa bbbb R100 renamed.asm",
		"old name.asm",
		"u UU N... 100644 100644 100644 100644 aaaa bbbb cccc conflict.asm",
		"? untracked dir/x.txt",
		"! ignored.o",
	)
	st, err := ParseStatus(data)
	if err != nil {
		t.Fatal(err)
	}
	if st.Branch != "main" || st.Upstream != "origin/main" || !st.HasAB || st.Ahead != 2 || st.Behind != 1 || st.Detached || st.Initial {
		t.Errorf("header: %+v", st)
	}
	names := func(es []Entry) string {
		var b strings.Builder
		for _, e := range es {
			b.WriteString(string(e.Code) + ":" + e.Path)
			if e.Orig != "" {
				b.WriteString("<" + e.Orig)
			}
			b.WriteString("|")
		}
		return b.String()
	}
	if got, want := names(st.Staged), "M:b.asm|M:both.asm|A:new.asm|R:renamed.asm<old name.asm|"; got != want {
		t.Errorf("staged %q, want %q", got, want)
	}
	if got, want := names(st.Unstaged), "M:src/a file.asm|M:both.asm|D:gone.asm|"; got != want {
		t.Errorf("unstaged %q, want %q", got, want)
	}
	if got, want := names(st.Untracked), "?:untracked dir/x.txt|"; got != want {
		t.Errorf("untracked %q, want %q", got, want)
	}
	if got, want := names(st.Conflicted), "U:conflict.asm|"; got != want {
		t.Errorf("conflicted %q, want %q", got, want)
	}
	if st.Total() != 9 || st.Clean() {
		t.Errorf("total %d clean %v", st.Total(), st.Clean())
	}
}

func TestParseStatusHeaders(t *testing.T) {
	st, err := ParseStatus(nul("# branch.oid (initial)", "# branch.head (detached)"))
	if err != nil || !st.Initial || !st.Detached || st.Branch != "" || !st.Clean() {
		t.Fatalf("%+v %v", st, err)
	}
	if st, err := ParseStatus(nil); err != nil || !st.Clean() {
		t.Fatalf("empty: %+v %v", st, err)
	}
}

func TestParseStatusRejectsGarbage(t *testing.T) {
	for _, bad := range []string{
		"x what",
		"1 .M N... 100644 100644 100644 aaaa bbbb", // no path
		"1 ZZ N... 100644 100644 100644 aaaa bbbb p",
		"1 .. N... 100644 100644 100644 aaaa bbbb p",
		"2 R. N... 100644 100644 100644 aaaa bbbb R100 p", // no original path
		"? ",
		"# branch.ab +x -1",
		"# branch.ab 1 2",
	} {
		if _, err := ParseStatus([]byte(bad + "\x00")); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestParseStatusIsCapped(t *testing.T) {
	var b strings.Builder
	for i := 0; i < MaxEntries+50; i++ {
		b.WriteString("? f")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString("\x00")
	}
	st, err := ParseStatus([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Untracked) != MaxEntries || !st.Truncated {
		t.Fatalf("%d entries, truncated %v", len(st.Untracked), st.Truncated)
	}
}

func TestParseStatusCleansBranchName(t *testing.T) {
	st, err := ParseStatus(nul("# branch.head ma\x01in"))
	if err != nil || strings.ContainsRune(st.Branch, 1) {
		t.Fatalf("%q %v", st.Branch, err)
	}
}

func FuzzParseStatus(f *testing.F) {
	f.Add(nul("# branch.oid abc", "# branch.head main", "# branch.ab +1 -2", "1 .M N... 100644 100644 100644 a b p", "? u"))
	f.Add(nul("2 R. N... 100644 100644 100644 a b R100 new", "old"))
	f.Add(nul("u UU N... 1 2 3 4 a b c p"))
	f.Add([]byte("1 "))
	f.Fuzz(func(t *testing.T, data []byte) {
		st, err := ParseStatus(data)
		if err != nil {
			return
		}
		if st.Total() > MaxEntries*2 { // an entry may be staged and unstaged
			t.Fatalf("%d entries", st.Total())
		}
		for _, g := range [][]Entry{st.Staged, st.Unstaged, st.Untracked, st.Conflicted} {
			for _, e := range g {
				if e.Path == "" || e.Code == 0 {
					t.Fatalf("bad entry %+v", e)
				}
			}
		}
	})
}

func TestParseLog(t *testing.T) {
	h1 := strings.Repeat("a", 40)
	h2 := strings.Repeat("b", 40)
	data := []byte(h1 + "\x1fAnn\x1f1700000000\x1fHEAD -> main, origin/main\x1fFix the thing\x00" +
		"\n" + h2 + "\x1fBob \x1b[31m\x1f1600000000\x1f\x1fSecond\x00" +
		"zz\x1fx\x00" + // broken record
		"nothex\x1fA\x1f1\x1f\x1fS\x00")
	cs := ParseLog(data, 10)
	if len(cs) != 2 {
		t.Fatalf("%d commits: %+v", len(cs), cs)
	}
	if cs[0].Hash != h1 || cs[0].Author != "Ann" || cs[0].Time.Unix() != 1700000000 || cs[0].Refs != "HEAD -> main, origin/main" || cs[0].Subject != "Fix the thing" || cs[0].Short() != "aaaaaaaa" {
		t.Errorf("first: %+v", cs[0])
	}
	if strings.ContainsRune(cs[1].Author, 0x1b) {
		t.Errorf("control character kept: %q", cs[1].Author)
	}
	if got := ParseLog(data, 1); len(got) != 1 {
		t.Errorf("limit: %d", len(got))
	}
}

func FuzzParseLog(f *testing.F) {
	f.Add([]byte(strings.Repeat("a", 40) + "\x1fA\x1f1\x1fr\x1fs\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, c := range ParseLog(data, 50) {
			if ValidHash(c.Hash) != nil {
				t.Fatalf("hash %q", c.Hash)
			}
		}
	})
}

func TestParseBranches(t *testing.T) {
	data := []byte("*\x1frefs/heads/main\x1fmain\x1forigin/main\x1fahead 1\x1fabc1234\x1fFirst\n" +
		" \x1frefs/heads/dev\x1fdev\x1f\x1f\x1fdef5678\x1fSecond\n" +
		" \x1frefs/remotes/origin/HEAD\x1forigin\x1f\x1f\x1fabc1234\x1fFirst\n" +
		" \x1frefs/remotes/origin/main\x1forigin/main\x1f\x1f\x1fabc1234\x1fFirst\n" +
		" \x1frefs/heads/-x\x1f-x\x1f\x1f\x1fabc\x1fbad name\n" +
		"junk\n" +
		" \x1frefs/tags/v1\x1fv1\x1f\x1f\x1fabc\x1ftag\n")
	bs := ParseBranches(data)
	if len(bs) != 3 {
		t.Fatalf("%d branches: %+v", len(bs), bs)
	}
	if !bs[0].Current || bs[0].Name != "main" || bs[0].Upstream != "origin/main" || bs[0].Track != "ahead 1" || bs[0].Remote {
		t.Errorf("main: %+v", bs[0])
	}
	if !bs[2].Remote || bs[2].Name != "origin/main" {
		t.Errorf("remote: %+v", bs[2])
	}
}

func FuzzParseBranches(f *testing.F) {
	f.Add([]byte("*\x1frefs/heads/main\x1fmain\x1f\x1f\x1fabc\x1fs\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, b := range ParseBranches(data) {
			if ValidRef(b.Name) != nil || strings.HasPrefix(b.Name, "-") {
				t.Fatalf("name %q", b.Name)
			}
		}
	})
}

func TestValidators(t *testing.T) {
	okPaths := []string{"a.asm", "src/main.asm", "dir with space/x y.bin", "ünï/ç.s"}
	badPaths := []string{"", "/etc/passwd", "../x", "a/../b", "a//b", "a/./b", "a\\b", "x\ny", "a\x00b", ".git/config", "a/.GIT/x", "\xff", "a/"}
	if runtime.GOOS == "windows" {
		badPaths = append(badPaths, "C:/x", "a:b")
	} else {
		okPaths = append(okPaths, "a:b", "C:/x")
	}
	for _, p := range okPaths {
		if err := ValidPath(p); err != nil {
			t.Errorf("path %q: %v", p, err)
		}
	}
	for _, p := range badPaths {
		if err := ValidPath(p); err == nil {
			t.Errorf("path %q accepted", p)
		}
	}
	okRefs := []string{"main", "feature/x", "v1.0", "origin/main", "fix_it-2", "ü"}
	badRefs := []string{"", "-x", "--help", "-", "a b", "a..b", "a~1", "a^", "a:b", "a?", "a*", "a[", "a\\b", "/a", "a/", "a.", "a.lock", "a/.b", "@", "a@{1}", "a//b", "x\x01", "-D"}
	for _, r := range okRefs {
		if err := ValidRef(r); err != nil {
			t.Errorf("ref %q: %v", r, err)
		}
	}
	for _, r := range badRefs {
		if err := ValidRef(r); err == nil {
			t.Errorf("ref %q accepted", r)
		}
	}
	for _, u := range []string{"https://example.com/a/b.git", "ssh://git@host/x", "git@github.com:me/x.git", "/tmp/repo", `C:\repos\x`, "file:///tmp/x", "../x"} {
		if err := ValidURL(u); err != nil {
			t.Errorf("url %q: %v", u, err)
		}
	}
	for _, u := range []string{"", "-oProxyCommand=x", "--upload-pack=x", "ext::sh -c id", "ext::sh%20-c%20id", "fd::3", "https://a b", "ftp://x/y", "x\ny", "ext::"} {
		if err := ValidURL(u); err == nil {
			t.Errorf("url %q accepted", u)
		}
	}
	for h, ok := range map[string]bool{"abcd": true, "0123456789abcdef": true, "abc": false, "ABCD": false, "-abc1": false, "abcg": false, "": false} {
		if (ValidHash(h) == nil) != ok {
			t.Errorf("hash %q: %v", h, ok)
		}
	}
	if ValidMessage("") == nil || ValidMessage("  \n") == nil || ValidMessage("a\x00b") == nil || ValidMessage("fine") != nil {
		t.Error("message validation")
	}
	for in, want := range map[string]string{
		"https://github.com/a/b.git": "b", "git@host:me/repo.git": "repo", "/tmp/x/": "x", `C:\r\proj`: "proj", "https://h/p/": "p",
	} {
		if got := RepoNameFromURL(in); got != want {
			t.Errorf("RepoNameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzValidators(f *testing.F) {
	for _, s := range []string{"main", "-x", "a/../b", "ext::x", "C:\\x", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if ValidRef(s) == nil && (strings.HasPrefix(s, "-") || strings.ContainsAny(s, " \x00\n")) {
			t.Fatalf("ref %q", s)
		}
		if ValidPath(s) == nil {
			for _, el := range strings.Split(s, "/") {
				if el == ".." || el == "" {
					t.Fatalf("path %q", s)
				}
			}
		}
		if ValidURL(s) == nil && (strings.HasPrefix(s, "-") || strings.HasPrefix(strings.ToLower(s), "ext::")) {
			t.Fatalf("url %q", s)
		}
	})
}

func TestCleanMessage(t *testing.T) {
	in := "fatal: bad\x1b[31m thing\r\nhint: one\n\n" + strings.Repeat("line\n", 40)
	out := Clean(in)
	if strings.ContainsRune(out, 0x1b) || strings.Count(out, "\n") > maxMessageLines+1 || len(out) > maxMessage+8 {
		t.Errorf("not cleaned: %q", out)
	}
	if !strings.HasPrefix(out, "fatal: bad?[31m thing\nhint: one\n") {
		t.Errorf("start: %q", out)
	}
	if got := Clean(strings.Repeat("x", 5000)); len(got) > maxMessage+8 {
		t.Errorf("long line: %d", len(got))
	}
}

func TestPullMode(t *testing.T) {
	for in, want := range map[string]PullMode{"": PullFFOnly, "ff-only": PullFFOnly, "Rebase": PullRebase, " merge ": PullMerge} {
		if got, ok := ParsePullMode(in); !ok || got != want {
			t.Errorf("%q: %v %v", in, got, ok)
		}
	}
	if _, ok := ParsePullMode("squash"); ok {
		t.Error("squash accepted")
	}
}
