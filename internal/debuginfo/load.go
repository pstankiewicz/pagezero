package debuginfo

import (
	"fmt"
	"io"

	"pagezero/internal/fsutil"
)

// Format names a file format a Builder can read.
type Format int

// The formats.
const (
	ACMEReport    Format = iota + 1 // acme --report
	Tass64Listing                   // 64tass -L --line-numbers
	VICELabels                      // VICE "al C:xxxx .name" (ACME, 64tass, KickAssembler, ld65 -Ln)
	Ld65DbgFile                     // ld65 --dbgfile
	KickDebugDump                   // KickAssembler -debugdump
	ZPAsmDebug                      // zpasm debug file (see zpasm.Result.DebugFile)
	Oscar64Debug                    // oscar64 -g JSON debug file (.dbj; read from its source, not from a run)
	ELFDwarf                        // linked ELF file with DWARF (llvm-mos; tested on built files only)
	DASMListing                     // dasm -l
	DASMSymbols                     // dasm -s
)

func (f Format) String() string {
	switch f {
	case ACMEReport:
		return "ACME report"
	case Tass64Listing:
		return "64tass listing"
	case VICELabels:
		return "VICE labels"
	case Ld65DbgFile:
		return "ld65 debug file"
	case KickDebugDump:
		return "KickAssembler debug dump"
	case ZPAsmDebug:
		return "zpasm debug file"
	case Oscar64Debug:
		return "oscar64 debug file"
	case ELFDwarf:
		return "ELF DWARF file"
	case DASMListing:
		return "DASM listing"
	case DASMSymbols:
		return "DASM symbols"
	}
	return "unknown format"
}

// Parse reads data in the given format into the Builder.
func (b *Builder) Parse(f Format, data []byte) error {
	if len(data) > MaxFileSize {
		return fmt.Errorf("%s is %d MB, over the %d MB limit", f, len(data)>>20, MaxFileSize>>20)
	}
	switch f {
	case ACMEReport:
		b.ParseACMEReport(data)
	case Tass64Listing:
		b.ParseTass64Listing(data)
	case VICELabels:
		b.ParseVICELabels(data)
	case Ld65DbgFile:
		b.ParseLd65DbgFile(data)
	case KickDebugDump:
		b.ParseKickDebugDump(data)
	case ZPAsmDebug:
		b.ParseZPAsmDebug(data)
	case Oscar64Debug:
		b.ParseOscar64Debug(data)
	case ELFDwarf:
		b.ParseELFDwarf(data)
	case DASMListing:
		b.ParseDASMListing(data)
	case DASMSymbols:
		b.ParseDASMSymbols(data)
	default:
		return fmt.Errorf("unknown debug info format %d", int(f))
	}
	return nil
}

// ReadFile reads a file of at most MaxFileSize bytes.
func ReadFile(path string) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileSize {
		return nil, fmt.Errorf("%s is over the %d MB a debug file may have", f.Name(), MaxFileSize>>20)
	}
	return data, nil
}

// LoadFile reads the file at path in the given format. An error (a missing
// file, one that is too big) leaves the Builder as it was and is also noted
// as a warning in the Info, so a caller that only shows the Info still
// learns about it.
func (b *Builder) LoadFile(f Format, path string) error {
	data, err := ReadFile(path)
	if err == nil {
		err = b.Parse(f, data)
	}
	if err != nil {
		b.Warn(fmt.Sprintf("%s: %v", f, err))
	}
	return err
}
