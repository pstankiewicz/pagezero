package tools

import "errors"

// D018Setup is the VIC-II setup that puts the screen and the character set
// at given addresses.
type D018Setup struct {
	// Value is what goes into $D018.
	Value int
	// Bank is the VIC bank (0 to 3) both addresses are in and BankBits the
	// low bits of $DD00 that select it.
	Bank, BankBits int
}

// Errors of D018For.
var (
	ErrD018Charset = errors.New("the character set must start at a multiple of $0800")
	ErrD018Screen  = errors.New("the screen must start at a multiple of $0400")
	ErrD018Bank    = errors.New("the screen and the character set must be in the same 16K VIC bank")
)

// D018For returns the $D018 value for a character set at charset and a screen
// at screen. Addresses are as the CPU sees them. The character ROM images at
// $1000 and $9000 are not special-cased: the value is the same.
func D018For(charset, screen int) (D018Setup, error) {
	if charset < 0 || charset > 0xFFFF || charset%0x800 != 0 {
		return D018Setup{}, ErrD018Charset
	}
	if screen < 0 || screen > 0xFFFF || screen%0x400 != 0 {
		return D018Setup{}, ErrD018Screen
	}
	if charset>>14 != screen>>14 {
		return D018Setup{}, ErrD018Bank
	}
	bank := charset >> 14
	v := ((screen&0x3FFF)>>10)<<4 | ((charset&0x3FFF)>>11)<<1
	return D018Setup{Value: v, Bank: bank, BankBits: 3 - bank}, nil
}
