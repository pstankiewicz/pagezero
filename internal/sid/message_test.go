package sid

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// parserMessageCalls finds every call of malformed and warnf in the source of
// the package and returns the message IDs (the first argument), which must be
// string literals.
func parserMessageCalls(t *testing.T) map[string]int {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		tree, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			name := ""
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			if name != "malformed" && name != "warnf" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Errorf("%s: %s needs a literal message ID", fset.Position(call.Pos()), name)
				return true
			}
			id, _ := strconv.Unquote(lit.Value)
			ids[id]++
			return true
		})
	}
	return ids
}

// Every message the parsers can make is translated in each language, and
// MessageText knows its ID.
func TestParserMessagesTranslated(t *testing.T) {
	ids := parserMessageCalls(t)
	if len(ids) < 20 {
		t.Fatalf("only %d message IDs found in the source", len(ids))
	}
	known := map[string]bool{}
	for _, id := range MessageIDs {
		known[id] = true
	}
	for id := range ids {
		if !known[id] {
			t.Errorf("message %q is made by the parser but is not in MessageIDs", id)
		}
	}
	for id := range known {
		if ids[id] == 0 {
			t.Errorf("message %q is in MessageIDs but no parser makes it", id)
		}
	}
	for _, lang := range []string{"en", "pl"} {
		l, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for id := range ids {
			got := MessageText(l, Message{ID: id, Args: []any{1, 2, 3, 4}, Text: "english"})
			if got == "" || got == "sid_m_"+id || got == "english" {
				t.Errorf("%s: message %q has no text (%q)", lang, id, got)
			}
			if strings.Contains(got, "{{") || strings.Contains(got, "<no value>") {
				t.Errorf("%s: message %q has an unfilled value: %q", lang, id, got)
			}
		}
	}
}

// Polish texts differ from English ones: a copied English text is a missing
// translation.
func TestParserMessagesPolishDiffer(t *testing.T) {
	en, _ := i18n.New("en")
	pl, _ := i18n.New("pl")
	for _, id := range MessageIDs {
		m := Message{ID: id, Args: []any{"1", "2", "3", "4"}}
		if MessageText(en, m) == MessageText(pl, m) {
			t.Errorf("message %q is the same in English and Polish", id)
		}
	}
}

// An ID that MessageText does not know gives the English text, not the ID.
func TestMessageTextUnknownID(t *testing.T) {
	pl, _ := i18n.New("pl")
	if got := MessageText(pl, Message{ID: "nope", Text: "plain english"}); got != "plain english" {
		t.Errorf("unknown ID gave %q", got)
	}
}

// The errors of the package are translated, and a real parse error shows its
// message in the language.
func TestErrorTextLanguages(t *testing.T) {
	pl, _ := i18n.New("pl")
	for _, err := range []error{
		ErrNotSID, ErrMalformed, ErrUnsupported, ErrNoSong, ErrNotStarted, ErrNoRoom,
		ErrFrameLimit, ErrPosition, ErrBadLoop, ErrNoBASICROM, ErrNoChip,
		fmt.Errorf("%w: x", ErrPosition), &JamError{PC: 0x1234, Frame: 7},
	} {
		got := ErrorText(pl, err)
		if got == "" || got == err.Error() || strings.HasPrefix(got, "sid_") {
			t.Errorf("%v: Polish text is %q", err, got)
		}
	}
	_, err := Parse([]byte("PSID\x00\x02\x00\x7c"))
	if err == nil {
		t.Fatal("a short header parsed")
	}
	var fe *FormatError
	if !errors.As(err, &fe) || !errors.Is(err, ErrMalformed) {
		t.Fatalf("not a FormatError: %v", err)
	}
	if got := ErrorText(pl, err); got == err.Error() {
		t.Errorf("Polish text of a short header is %q", got)
	}
}
