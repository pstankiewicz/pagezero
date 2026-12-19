package ui

// clampSel keeps a list selection inside a list of n rows. An empty list
// gives 0, never -1, so a caller that tests `sel < n` before it indexes can
// never reach a row that does not exist.
func clampSel(i, n int) int { return max(min(i, n-1), 0) }
