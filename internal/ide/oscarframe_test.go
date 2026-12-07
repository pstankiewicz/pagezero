package ide

import (
	"encoding/hex"
	"testing"

	"pagezero/internal/debuginfo"
)

// Real code of oscar64 1.32.273 at -O0: a recursive function with a frame on
// the software stack (SP, $23) and one with a large frame that has a frame
// pointer (FP, $25), their bodies starting at the first source line of the
// debug file.
const (
	oscarRecCode = "38a523e90a8523b002c624a006a554912388a5539123a00cb12385430aaac8b12385442a85548a1865438553a0079123a55465448554c89123a00eb123a00991238d4d09aaa54430330543f02f38a543e901a0029123a544e900c89123e88ac8912320ae0818a51b6553851b8d4d09a0079123a51c6554c89123d009a5538d4d09851ba554851ca006b123855488b123855318a523690a85239002e62460"
	oscarBigCode = "38a523e9348523a524e9018524a003a5259123c8a52691238888b9530091238810f818a52369068525a5246900852638a523e9038523b002c624a525851fa626e88620a030b11f8547a00091250a851b982a061b2aaaa51b65478553a02c911f8a69008554c8911fa54769018555a02b911f1865478d7609a547f02938e901a0029123209708a525851f18a51b6553a8a5546900aa18a5266901852098a02c911f8ac8911fa02cb11f8d7609a555851b18a523690385239002e624a003b1238525c8b12385268888b1239953008810f818a52369348523a5246901852460"
)

func TestOscarFrame(t *testing.T) {
	rec, _ := hex.DecodeString(oscarRecCode)
	f := debuginfo.Function{Name: "rec", Start: 0x08AE, End: 0x08AE + uint16(len(rec)), Body: 0x08C4}
	st := oscarFrame(rec, f, 0x23, true)
	if !st.known || len(st.gaps) != 1 {
		t.Fatalf("rec: %+v", st)
	}
	local := debuginfo.Local{Class: "stack", HasOffset: true, HasFrameReg: true, FrameReg: 0x23}
	// start of the function: the stack pointer is not lowered yet
	for _, c := range []struct {
		pc   uint16
		want bool
	}{
		{0x08AE, false}, {0x08C3, false}, {0x08C4, true}, {0x0928, true}, {0x0940, true},
		{0x0945, true}, {0x0947, false}, {0x094B, false}, // from after STA SP: the epilogue
	} {
		if got := st.ready(local, c.pc); got != c.want {
			t.Errorf("rec ready at $%04X = %v, want %v (gaps %v)", c.pc, got, c.want, st.gaps)
		}
	}

	big, _ := hex.DecodeString(oscarBigCode)
	f = debuginfo.Function{Name: "big", Start: 0x0897, End: 0x0897 + uint16(len(big)), Body: 0x08D1}
	st = oscarFrame(big, f, 0x25, true)
	if !st.known || len(st.gaps) != 1 {
		t.Fatalf("big: %+v", st)
	}
	local.FrameReg = 0x25
	if st.ready(local, 0x08D0) || !st.ready(local, 0x08D1) || !st.ready(local, 0x0950) || st.ready(local, 0x0960) {
		t.Errorf("big: gaps %v", st.gaps)
	}
	if st.ready(local, st.gaps[0][0]) || !st.ready(local, st.gaps[0][0]-1) {
		t.Errorf("big: epilogue edge, gaps %v", st.gaps)
	}
}

func TestOscarFrameRefuses(t *testing.T) {
	rec, _ := hex.DecodeString(oscarRecCode)
	f := debuginfo.Function{Name: "rec", Start: 0x08AE, End: 0x08AE + uint16(len(rec)), Body: 0x08C4}
	if st := oscarFrame(rec, f, 0x23, false); st.known {
		t.Error("a cut function is trusted")
	}
	f.Body = 0
	if st := oscarFrame(rec, f, 0x23, true); st.known {
		t.Error("no body start is trusted")
	}
	f.Body = 0x08C4
	if st := oscarFrame(rec[:len(rec)-1], f, 0x23, true); st.known {
		t.Error("a function without its return is trusted")
	}
	if st := oscarFrame(rec, f, 0, true); st.known {
		t.Error("register 0 accepted")
	}
}
