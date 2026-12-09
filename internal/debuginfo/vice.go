package debuginfo

import "bytes"

// ParseVICELabels reads a VICE monitor label file: lines such as
//
//	al C:0810 .start        (ACME, 64tass, KickAssembler)
//	al 80d .start           (64tass)
//	al 000810 .start        (ld65 -Ln)
//
// The address may have a memory space prefix ("C:"); the name starts with a
// dot, which is dropped. Other lines (VICE has many commands) are ignored.
func (b *Builder) ParseVICELabels(data []byte) {
	skipped := eachLine(data, func(_ int, line []byte) bool {
		cmd, rest := nextField(line)
		if string(cmd) != "al" {
			return true
		}
		addrText, rest := nextField(rest)
		nameText, rest := nextField(rest)
		if len(addrText) == 0 || len(nameText) == 0 || len(rest) > 0 {
			return true
		}
		if i := bytes.LastIndexByte(addrText, ':'); i >= 0 {
			addrText = addrText[i+1:]
		}
		addrText = bytes.TrimPrefix(addrText, []byte("$")) // TRSE writes "al  $0810 .name"
		addr, ok := parseHex(addrText)
		if !ok || addr > 0xFFFF {
			return true
		}
		if nameText[0] == '.' {
			nameText = nameText[1:]
		}
		if len(nameText) == 0 || len(nameText) > maxName {
			return true
		}
		b.AddSymbol(Symbol{Name: string(nameText), Addr: uint16(addr)})
		return true
	})
	if skipped > 0 {
		b.Warn("label file: skipped overlong lines")
	}
}
