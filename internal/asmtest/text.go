package asmtest

import (
	"strings"

	"pagezero/internal/toolchain"
)

// Translator is the part of the i18n localizer that Message needs.
type Translator interface {
	T(id string) string
	TF(id string, data map[string]any) string
}

// Message translates a row made by Problems (a row of the 6502 test runner)
// into the language of tr; ok is false for other rows. Each ID is written out
// so the locale check can see it is used.
func Message(tr Translator, p toolchain.Diagnostic) (string, bool) {
	if !strings.HasPrefix(p.Key, "t65_") {
		return "", false
	}
	a := p.ArgList()
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	d := map[string]any{"Name": arg(0), "Value": p.Arg}
	switch p.Key {
	case ErrName:
		return tr.T("t65_err_name"), true
	case ErrCall:
		return tr.T("t65_err_call"), true
	case ErrItem:
		return tr.TF("t65_err_item", d), true
	case ErrValue:
		return tr.TF("t65_err_value", d), true
	case ErrLong:
		return tr.TF("t65_err_long", d), true
	case ErrMany:
		return tr.TF("t65_err_many", d), true
	case ErrBytes:
		return tr.TF("t65_err_bytes", d), true
	case ErrTwice:
		return tr.TF("t65_err_twice", d), true
	case ErrPlace:
		return tr.TF("t65_err_place", d), true
	case ErrTooMany:
		return tr.TF("t65_err_items", d), true
	case ErrNoItems:
		return tr.T("t65_err_noitems"), true
	case "t65_pass":
		d["Cycles"] = arg(1)
		return tr.TF("t65_pass", d), true
	case "t65_fail":
		d["Cycles"] = arg(1)
		var det []string
		for i := 2; i+3 < len(a); i += 4 {
			what := a[i]
			if what == "cycles" {
				what = tr.T("t65_what_cycles")
			}
			md := map[string]any{"What": what, "Got": a[i+1], "Want": a[i+2]}
			switch a[i+3] {
			case HintROM:
				det = append(det, tr.TF("t65_mismatch_rom", md))
			case HintIO:
				det = append(det, tr.TF("t65_mismatch_io", md))
			default:
				det = append(det, tr.TF("t65_mismatch", md))
			}
		}
		d["Details"] = strings.Join(det, "; ")
		return tr.TF("t65_fail", d), true
	case CodeLimit:
		d["Limit"], d["PC"] = arg(1), arg(2)
		return tr.TF("t65_limit", d), true
	case CodeJam:
		d["Opcode"], d["PC"] = arg(1), arg(2)
		return tr.TF("t65_jam", d), true
	case CodeBRK:
		d["PC"] = arg(1)
		return tr.TF("t65_brk", d), true
	case CodeEmpty:
		d["PC"] = arg(1)
		return tr.TF("t65_empty", d), true
	case CodeUnderROM:
		d["PC"], d["ROM"] = arg(1), arg(2)
		return tr.TF("t65_under_rom", d), true
	case CodeROM:
		d["PC"], d["ROM"] = arg(1), arg(2)
		return tr.TF("t65_rom", d), true
	case CodeLabel:
		d["Label"] = arg(1)
		return tr.TF("t65_label", d), true
	case CodeAmbiguous:
		d["Label"] = arg(1)
		return tr.TF("t65_ambiguous", d), true
	case CodeRange:
		d["Text"], d["Num"] = arg(1), arg(2)
		return tr.TF("t65_range", d), true
	case CodeBudget:
		d["Total"] = arg(1)
		return tr.TF("t65_budget", d), true
	case CodeCanceled:
		return tr.TF("t65_canceled", d), true
	}
	return "", false
}
