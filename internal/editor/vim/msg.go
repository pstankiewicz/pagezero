package vim

// MsgID identifies a message of the Vim mode. The window translates it (the
// engine has no texts of its own, so it stays free of the i18n package).
type MsgID uint8

const (
	MsgNone MsgID = iota
	// Errors.
	MsgPatternNotFound   // E486, S: the pattern
	MsgNoPrevPattern     // E35
	MsgNoPrevSubstitute  // E35 for :s and &
	MsgNotEditorCommand  // E492, S: the command
	MsgUnknownOption     // E518, S: the option
	MsgInvalidArgument   // E474, S: the argument
	MsgTrailing          // E488, S: the text
	MsgArgRequired       // E471
	MsgInvalidRange      // E16
	MsgMarkNotSet        // E20
	MsgInvalidMark       // E78
	MsgNothingInRegister // E353, S: the register
	MsgReadOnly          // E21
	MsgNoMapping         // E31
	MsgRecursiveMapping  // E223
	MsgPatternBackref    // S: the item; RE2 has no back references
	MsgPatternLookaround // S: the item
	MsgPatternUnsupported
	MsgPatternUnmatched
	MsgPatternInvalid
	MsgPatternTooLong
	MsgPatternEveryLine // S: the pattern (:v found it in every line)
	MsgUnknownKey       // S: a key of vim.toml PageZero does not know
	MsgVimrcUnreadable  // S: the .vimrc vim.toml names
	MsgTooManyLines     // the .vimrc is too long
	MsgNoPrevCommand    // E34
	MsgFilterFailed     // S: what the command said, or its exit status
	MsgFilterTimeout    // N: seconds
	MsgFilterTooBig     // the text or the output of a filter is over the cap
	MsgFilterNotText    // the output of a filter is not text
	MsgFilterRunning    // S: the command (it runs in the background; Esc stops it)
	MsgFilterBusy       // a command is still running
	MsgFilterCancelled  // the command was stopped
	MsgFilterStale      // the text changed while the command ran; its output is dropped
	MsgNotSupported     // S: a Vimscript or other command PageZero does not have
	MsgSearchHitBottom  // search hit BOTTOM, continuing at TOP
	MsgSearchHitTop     // search hit TOP, continuing at BOTTOM
	// Information.
	MsgSubstitutions // N substitutions on N2 lines
	MsgMatches       // N matches on N2 lines (:s with the n flag)
	MsgConfirm       // replace with S (y/n/a/q/l/^E/^Y)?
	MsgFewerLines    // N fewer lines
	MsgMoreLines     // N more lines
	MsgYankedLines   // N lines yanked
	MsgLinesMoved    // N lines moved
	MsgOldestChange  // Already at oldest change
	MsgNewestChange  // Already at newest change
	MsgOption        // S: "  tabstop=8"
	MsgLineNumber    // N
	MsgPrint         // S: a line of text (":p", ":g/x/")
	MsgList          // S: a listing (registers, marks, jumps, maps)
	MsgConfig        // N: how many problems the configuration has
	MsgClipboard     // the clipboard is being read
	MsgFiltered      // N lines filtered
)

// Msg is a message for the status bar.
type Msg struct {
	ID    MsgID
	S     string
	N, N2 int
}

// Error reports whether the message is an error.
func (m Msg) Error() bool { return m.ID >= MsgPatternNotFound && m.ID <= MsgNotSupported }
