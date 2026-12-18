package ui

import "time"

// rowDoubleClick is the longest gap between two clicks on the same row that
// still counts as a double click.
const rowDoubleClick = 400 * time.Millisecond

// rowClicks tells a double click on a list row from two single clicks. A
// click selects the row; a double click acts on it, as Enter does. The zero
// value is ready to use.
type rowClicks struct {
	row  int
	at   time.Time
	seen bool
}

// click records a click on the row at time now and reports whether it
// completes a double click. After a double click the next click starts a new
// pair, so a third click does not act again.
func (c *rowClicks) click(row int, now time.Time) bool {
	if c.seen && c.row == row && now.Sub(c.at) < rowDoubleClick {
		c.seen = false
		return true
	}
	c.row, c.at, c.seen = row, now, true
	return false
}

// reset forgets the last click (the list changed, or another button was
// used).
func (c *rowClicks) reset() { c.seen = false }
