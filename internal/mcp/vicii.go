package mcp

import (
	"strings"

	"pagezero/internal/vice"
)

// viciiModelProp is the vicii_model argument of run and game_test.
var viciiModelProp = map[string]any{
	"type": "string", "enum": vice.VICIIModels,
	"description": "VIC-II chip of the emulated C64 (VICE -VICIImodel). PAL: 6569 (the classic), 6569r1, 8565 (the C64C chip; " +
		"grey dots where a write to a VIC register such as $D020 lands, and other differences in colours and sprite timing); " +
		"6572 is PAL-N. NTSC: 6567 (65 cycles a line, 263 lines), 8562 (NTSC C64C), 6567r56a (the early NTSC chip, " +
		"64 cycles a line, 262 lines). An NTSC model changes the line count and the cycles a line, so raster timing, " +
		"interrupt lines and frame counts differ from PAL, and it sets video \"ntsc\" (a video \"pal\" with an NTSC model is refused, " +
		"and the other way round). Default: VICE's chip for the video standard (the IDE setting emulator.vicii_model when set). " +
		"Part of the options a reused VICE must have been started with, so a running VICE with another chip is replaced.",
}

// parseVICIIModel checks the vicii_model argument (exact, case folded) and
// the video standard it goes with. It returns the model and the video the
// model implies when video is empty; msg is the refusal. video is "pal",
// "ntsc" or empty. PAL-N (6572) counts as PAL.
func parseVICIIModel(model, video string) (m, v, msg string) {
	m = strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return "", video, ""
	}
	if !vice.ValidVICIIModel(m) {
		return "", video, "vicii_model is one of " + strings.Join(vice.VICIIModels, ", ") + "."
	}
	want := "pal"
	if vice.VICIIModelNTSC(m) {
		want = "ntsc"
	}
	if video != "" && video != want {
		return "", video, "vicii_model " + m + " is a " + strings.ToUpper(want) + " chip, but video is \"" + video + "\". Leave video out or set it to \"" + want + "\"."
	}
	return m, want, ""
}
