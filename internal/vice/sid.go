package vice

import (
	"fmt"
	"strconv"
)

// MaxExtraSIDs is the number of SID chips VICE can have besides the one at
// $D400: the range of -sidextra in x64sc 3.10 ("-sidextra <amount> (0..3)").
const MaxExtraSIDs = 3

// ValidSIDAddress reports whether VICE accepts addr as the base address of
// an extra SID chip (-sid2address and the following): a multiple of $20 from
// $D420 to $D7E0 or from $DE00 to $DFE0, the list in the output of
// "x64sc -help". $D400 is the first chip and is not an extra one.
func ValidSIDAddress(addr uint16) bool {
	if addr%0x20 != 0 {
		return false
	}
	return addr >= 0xD420 && addr <= 0xD7E0 || addr >= 0xDE00 && addr <= 0xDFE0
}

// SIDArgs returns the options that give VICE the extra SID chips at the
// addresses ("-sidextra 2 -sid2address 0xd420 -sid3address 0xd440"). It
// refuses more than MaxExtraSIDs chips, an address VICE does not take and a
// chip listed twice.
func SIDArgs(chips []uint16) ([]string, error) {
	if len(chips) == 0 {
		return nil, nil
	}
	if len(chips) > MaxExtraSIDs {
		return nil, fmt.Errorf("vice: %d extra SID chips, VICE has at most %d", len(chips), MaxExtraSIDs)
	}
	a := []string{"-sidextra", strconv.Itoa(len(chips))}
	for i, c := range chips {
		if !ValidSIDAddress(c) {
			return nil, fmt.Errorf("vice: $%04X is not an address VICE takes for a SID chip", c)
		}
		for _, o := range chips[:i] {
			if o == c {
				return nil, fmt.Errorf("vice: the SID chip at $%04X is listed twice", c)
			}
		}
		a = append(a, fmt.Sprintf("-sid%daddress", i+2), fmt.Sprintf("0x%04x", c))
	}
	return a, nil
}
