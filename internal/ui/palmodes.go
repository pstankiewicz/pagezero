package ui

import (
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// The modes of the palette. The first character of the text picks one, like
// in VS Code: nothing is a file name, ">" a command, "@" a symbol, ":" a line
// and "$" an address. palRefs is a list somebody else filled (find
// references); it takes no prefix.
type palMode int

const (
	palFiles palMode = iota
	palCommands
	palSymbols
	palLine
	palAddr
	palRefs
)

// palPrefix is the character that picks a mode, "" for files.
func (m palMode) prefix() string {
	switch m {
	case palCommands:
		return ">"
	case palSymbols:
		return "@"
	case palLine:
		return ":"
	case palAddr:
		return "$"
	}
	return ""
}

// palModeOf returns the mode a text selects and the rest of the text.
func palModeOf(q string) (palMode, string) {
	if q == "" {
		return palFiles, ""
	}
	m := palFiles
	switch q[0] {
	case '>':
		m = palCommands
	case '@':
		m = palSymbols
	case ':':
		m = palLine
	case '$':
		m = palAddr
	default:
		return palFiles, q
	}
	return m, strings.TrimLeft(q[1:], " ")
}

// openPalette opens the palette in a mode with its prefix typed, or closes it
// when it is open in that mode already.
func (s *state) openPalette(m palMode) {
	p := &s.pal
	if p.open && p.mode == m {
		s.closePalette()
		return
	}
	s.closeMenus()
	p.open, p.focus = true, true
	p.mode = m
	p.cmdsReady = false // the scripts may have changed
	pre := m.prefix()
	p.ed.SetText(pre)
	p.ed.SetCaret(len(pre), len(pre))
	p.query, p.body, p.sel, p.top = pre, "", 0, 0
	s.refilter()
}

// palLoadCommands lists the commands (and the scripts) with their titles in
// the language of the interface.
func (s *state) palLoadCommands() {
	p := &s.pal
	if p.cmdsReady {
		return
	}
	p.cmdsReady = true
	p.titles, p.cmds, p.cats, p.match, p.alt = p.titles[:0], p.cmds[:0], p.cats[:0], p.match[:0], p.alt[:0]
	p.altEn, p.altT = p.altEn[:0], p.altT[:0]
	p.menus, p.core = p.menus[:0], p.core[:0]
	// English words find a command in any language: its English keywords
	// and title are searched too. The English messages are read once per
	// load and dropped.
	var en *i18n.Localizer
	if !strings.HasPrefix(s.tr.Language().String(), "en") {
		en, _ = i18n.New("en")
	}
	add := func(c ide.Command) {
		title := s.cmdTitle(c)
		menu := s.cmdCategory(c)
		cat := palCategory(menu, title)
		head, _, _ := strings.Cut(string(c), ".")
		p.menus = append(p.menus, menu)
		p.core = append(p.core, !c.IsScript() && (head == "file" || head == "project" || head == "edit"))
		p.titles = append(p.titles, title)
		p.cmds = append(p.cmds, c)
		p.cats = append(p.cats, cat)
		if cat != "" {
			title = cat + " " + title
		}
		p.match = append(p.match, title)
		p.alt = append(p.alt, s.cmdKeywords(c, s.tr))
		var altEn, altT string
		if en != nil {
			altT = s.englishTitle(c, en)
			altEn = strings.TrimSpace(s.cmdKeywords(c, en) + " " + altT)
		}
		p.altEn, p.altT = append(p.altEn, altEn), append(p.altT, altT)
	}
	for _, c := range ide.AllCommands {
		add(c)
	}
	for _, c := range s.scr.order {
		add(c)
	}
}

// englishTitle is the title of c in English, read from en.
func (s *state) englishTitle(c ide.Command, en *i18n.Localizer) string {
	if c.IsScript() {
		return ""
	}
	cur := s.tr
	s.tr = en
	defer func() { s.tr = cur }()
	return s.cmdTitle(c)
}

// cmdKeywords are the words besides its title a command is found by in the
// palette, in the language of tr ("quit" finds Exit, "preferences" finds
// Settings). Most commands have none.
func (s *state) cmdKeywords(c ide.Command, tr *i18n.Localizer) string {
	switch c {
	case ide.CmdFileExit:
		return tr.T("kw_file_exit")
	case ide.CmdSettingsOpen:
		return tr.T("kw_settings_open")
	case ide.CmdFileNewDisk, ide.CmdHWDisk1541:
		return tr.T("kw_disk")
	case ide.CmdRunUltimate, ide.CmdHWTeensyROM:
		return tr.T("kw_cartridge")
	case ide.CmdEditFind, ide.CmdEditFindNext, ide.CmdEditFindPrev, ide.CmdEditFindInFiles:
		return tr.T("kw_find") // B38-P3: ">search" finds Find
	case ide.CmdGitContinue, ide.CmdGitAbort:
		return tr.T("kw_git_op") // the title says "Git Operation"; the words name the operations
	}
	return ""
}

// palAltPenalty is taken off the score of a match in a command's keywords or
// English title, so a title match of the same quality ranks above it.
const palAltPenalty = 20

// palEnglishTitlePenalty is taken off the title bonus of a match in the
// English title shown beside a title of another language (B38-R1).
const palEnglishTitlePenalty = 16

// palCoreMinLen is the shortest pattern that lifts a word of a File or Edit
// title (B38-P4).
const palCoreMinLen = 3

// primaryWords are the words (kw_primary_* of the language and of English)
// that name the main command of the run and debug groups: a pattern of three
// letters or more that starts one of them lifts Build and Run or Start
// Debugging (B38-P2). ">con" is no such word, it finds Continue.
func (s *state) primaryWords(c ide.Command) string {
	switch c {
	case ide.CmdRun:
		return s.tr.T("kw_primary_run")
	case ide.CmdDebug:
		return s.tr.T("kw_primary_debug")
	}
	return ""
}

// primaryMatch says pattern starts one of the words.
func primaryMatch(pattern, words string) bool {
	pat := strings.ToLower(strings.TrimSpace(pattern))
	for _, w := range strings.Fields(strings.ToLower(words)) {
		if strings.HasPrefix(w, pat) {
			return true
		}
	}
	return false
}

// palMinScore is the lowest score a match of three letters or more needs to
// be listed (B32-P4).
const palMinScore = 9

// palQualityBonus is added to the score by the quality of the match (see
// ide.MatchQuality), so a whole word or a word start always ranks above
// letters picked from several words, and a disabled exact row is never pushed
// below a loose enabled one. Each step is wider than a palBand.
var palQualityBonus = [...]int{
	ide.QualityScattered:  0,
	ide.QualityWordStarts: 0,
	ide.QualityContiguous: 32,
	ide.QualityWordPrefix: 64,
}

// palBand is the width of a score band: rows are ordered by band first, and
// the rows that can run come before the ones that cannot only inside a band.
// A loose match must not beat a much better disabled one.
const palBand = 16

// Bonuses for a pattern that is the whole title, starts it, or starts a word
// of it (B35-P2), so ">build" lists Build before "Run Tests" of the Build
// category and ">stop" lists Stop before "SID: Stop". Each is wider than a
// quality step and the category never counts.
const (
	palTitleExact  = 160
	palTitlePrefix = 96
	palTitleWord   = 16
	// palCategory is for a command of the menu the pattern names (">git"
	// lists the Git menu): below a title that starts with the pattern, above
	// a word in a title. palCoreWord lifts a whole word of the title of a
	// File or Edit command ("Open Recent" for ">rec", "Find Next" for
	// ">next") above a category row and, in liftCoreRows, right behind the
	// first row; a title start always ranks first (B37-P1).
	palCategoryBonus = 80
	palCoreWord      = 80
)

// menuBonus is the bonus of the pattern naming the menu of a command: the
// whole name, or three letters or more of its start.
func menuBonus(pattern, menu string) int {
	pat := strings.ToLower(strings.TrimSpace(pattern))
	m := strings.ToLower(menu)
	if pat == "" || m == "" || !strings.HasPrefix(m, pat) || len(pat) < 3 && pat != m {
		return 0
	}
	return palCategoryBonus
}

// titleBonus scores how well pattern fits the title alone.
func titleBonus(pattern, title string) int {
	if title == "" {
		return 0
	}
	pat := strings.ToLower(strings.TrimSpace(pattern))
	t := strings.ToLower(title)
	switch {
	case pat == "":
		return 0
	case t == pat:
		return palTitleExact
	case strings.HasPrefix(t, pat):
		return palTitlePrefix
	}
	if _, pos, ok := ide.Fuzzy(pattern, title); ok && ide.MatchQuality(pattern, title, pos) == ide.QualityWordPrefix {
		return palTitleWord
	}
	return 0
}

// menuNamed says the pattern names a menu (see menuBonus), so browsing that
// menu is not disturbed by the lift of File and Edit words.
func (p *palette) menuNamed(pattern string) bool {
	for _, m := range p.menus {
		if menuBonus(pattern, m) > 0 {
			return true
		}
	}
	return false
}

// rankCommands scores the commands for pattern: the best of the title and
// the (penalised) keywords. It returns at most limit, best first.
func (s *state) rankCommands(pattern string, limit int) []ide.Ranked {
	p := &s.pal
	if pattern == "" {
		return ide.RankFuzzy(pattern, p.match, limit)
	}
	var out []ide.Ranked
	var starts map[int]bool // commands whose title is or starts with the pattern
	var lifted map[int]bool // commands with a lifted File or Edit word; true when it is the whole word
	short := utf8.RuneCountInString(pattern) < 3
	named := p.menuNamed(pattern)
	// B38-P4: the lift of File and Edit words needs a pattern of three
	// letters, so ">w" does not lift every row with the word "w" (Polish
	// "in") above Wytnij and Wklej.
	longEnough := utf8.RuneCountInString(pattern) >= palCoreMinLen
	for i, t := range p.match {
		sc, ok := 0, false
		// try offers one candidate text: its score less pen, plus a bonus
		// for the quality of the match (B33-P1), and for three letters or
		// more a match with letters scattered inside words is dropped (B33-P2).
		try := func(text string, pen int) {
			fs, pos, fok := ide.Fuzzy(pattern, text)
			if !fok {
				return
			}
			q := ide.MatchQuality(pattern, text, pos)
			if q == ide.QualityScattered && !short {
				return
			}
			// An acronym spells words of the title, not its category
			// (">dap" must not find "Debugowanie Anuluj pomiar").
			if q == ide.QualityWordStarts && text == t && p.cats[i] != "" {
				if _, tp, tok := ide.Fuzzy(pattern, p.titles[i]); !tok || ide.MatchQuality(pattern, p.titles[i], tp) < ide.QualityWordStarts {
					return
				}
			}
			if v := fs - pen + palQualityBonus[q]; !ok || v > sc {
				sc, ok = v, true
			}
		}
		try(t, 0)
		if p.alt[i] != "" {
			try(p.alt[i], palAltPenalty)
		}
		// English words in another language count only when the text starts
		// a word there ("build" finds Zbuduj), never as loose letters; a
		// match at the start of the English title is not penalised.
		if p.altEn[i] != "" && wordStartMatch(pattern, p.altEn[i]) {
			pen := palAltPenalty
			if wordStartMatch(pattern, p.altT[i]) && strings.HasPrefix(strings.ToLower(p.altT[i]), strings.ToLower(pattern)) {
				pen = 0
			}
			try(p.altEn[i], pen)
		}
		if ok {
			tb := titleBonus(pattern, p.titles[i])
			// B38-R1: a title start in the English title of another
			// language ranks a little below the same start in the own one.
			enRaw := 0
			if p.altT[i] != "" {
				enRaw = titleBonus(pattern, p.altT[i])
				tb = max(tb, max(enRaw-palEnglishTitlePenalty, 0))
			}
			mb := menuBonus(pattern, p.menus[i])
			// B38-P2: the main commands rank as a title start for a word
			// of their title: ">run" lists Build and Run, ">debug" Start
			// Debugging, before the other "Run ..." and "Debug ..." rows.
			if longEnough && primaryMatch(pattern, s.primaryWords(p.cmds[i])) {
				if titleBonus(pattern, p.titles[i]) == palTitleWord {
					tb = palTitleExact
				} else if enRaw == palTitleWord {
					tb = max(tb, palTitleExact-palEnglishTitlePenalty)
				}
			}
			if tb == palTitleWord && p.core[i] && !named && longEnough {
				tb = palCoreWord
				if lifted == nil {
					lifted = map[int]bool{}
				}
				lifted[i] = hasWholeWord(p.titles[i], pattern) || hasWholeWord(p.altT[i], pattern)
			}
			sc += max(tb, mb)
			if tb >= palTitlePrefix {
				if starts == nil {
					starts = map[int]bool{}
				}
				starts[i] = true
			}
		}
		// Letters scattered over a long title are noise ("run" finding
		// "wyrażenie regularne"): a pattern of three letters or more needs
		// a score of at least palMinScore.
		if ok && (sc >= palMinScore || short) {
			out = append(out, ide.Ranked{Index: i, Score: sc})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	out = titleStartsTogether(out, starts)
	out = s.liftCoreRows(out, lifted)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// titleStartsTogether puts the rows whose title is or starts with the pattern
// in the band of the best of them, ahead of the other rows of that band, so a
// title start with a longer title or a disabled one never ranks below an
// enabled row that does not start with the pattern, and the list can put the
// enabled title starts first (B38-P2). out is sorted by score.
func titleStartsTogether(out []ide.Ranked, starts map[int]bool) []ide.Ranked {
	if len(starts) == 0 {
		return out
	}
	top := -1
	for _, r := range out {
		if starts[r.Index] {
			top = r.Score
			break
		}
	}
	floor := top - top%palBand
	for i, r := range out {
		if starts[r.Index] && r.Score < floor {
			out[i].Score = floor
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ba, bb := a.Score/palBand, b.Score/palBand; ba != bb {
			return ba > bb
		}
		if sa, sb := starts[a.Index], starts[b.Index]; sa != sb {
			return sa
		}
		return a.Score > b.Score
	})
	return out
}

// hasWholeWord says a word of title is the pattern.
func hasWholeWord(title, pattern string) bool {
	pat := strings.ToLower(strings.TrimSpace(pattern))
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if w == pat {
			return true
		}
	}
	return false
}

// liftCoreRows puts the rows with a lifted File or Edit word right behind the
// best row (a title that is or starts with the pattern always ranks first,
// B37-P1), so ">rec" and ">next" list Open Recent and Find Next in the first
// four rows even when four titles start with the pattern. They take the score
// of the best row, which keeps them in its band; the order inside each group
// is kept. When the best row cannot run, only a title with the pattern as a
// whole word is lifted: the list puts rows that can run first in a band, and
// ">con" must list Continue before Show Context Menu.
func (s *state) liftCoreRows(out []ide.Ranked, lifted map[int]bool) []ide.Ranked {
	if len(out) < 3 || len(lifted) == 0 {
		return out
	}
	on, _ := s.cmdState(s.pal.cmds[out[0].Index])
	up := func(r ide.Ranked) bool {
		whole, ok := lifted[r.Index]
		return ok && (on || whole)
	}
	res := make([]ide.Ranked, 0, len(out))
	res = append(res, out[0])
	for _, r := range out[1:] {
		if up(r) {
			r.Score = max(r.Score, out[0].Score)
			res = append(res, r)
		}
	}
	for _, r := range out[1:] {
		if !up(r) {
			res = append(res, r)
		}
	}
	return res
}

// palRemember puts an entry first in the list of recently used ones.
func (s *state) palRemember(e string) {
	if s.sess == nil {
		return
	}
	s.sess.PaletteMRU = ide.PushMRU(s.sess.PaletteMRU, e)
	s.touch()
}

// palRecent returns the recently used entries with the given prefix ("c:" or
// "f:") without the prefix, newest first.
func (s *state) palRecent(pre string) []string {
	if s.sess == nil {
		return nil
	}
	var out []string
	for _, e := range s.sess.PaletteMRU {
		if strings.HasPrefix(e, pre) {
			out = append(out, e[len(pre):])
		}
	}
	return out
}

// refilterCommands lists the commands for the text. Without text the recently
// used ones come first, then the rest in order.
func (s *state) refilterCommands() {
	p := &s.pal
	s.palLoadCommands()
	add := func(i, score int) {
		c := p.cmds[i]
		it := palItem{cmd: c, title: p.titles[i], cat: p.cats[i], shortcut: s.shortcut(c), enabled: true, score: score}
		if on, _ := s.cmdState(c); !on {
			it.enabled, it.reason = false, s.cmdDisabledReason(c)
		}
		p.items = append(p.items, it)
	}
	// Rows that cannot run go below those that can inside a score band, each
	// group in its order; a better band always comes first.
	defer func() {
		sort.SliceStable(p.items, func(i, j int) bool {
			a, b := p.items[i], p.items[j]
			if ba, bb := max(a.score, 0)/palBand, max(b.score, 0)/palBand; ba != bb {
				return ba > bb
			}
			return a.enabled && !b.enabled
		})
	}()
	if p.body != "" {
		for _, r := range s.rankCommands(p.body, palMax) {
			add(r.Index, r.Score)
		}
		return
	}
	recent := s.palRecent("c:")
	seen := make(map[int]bool, len(recent))
	if len(recent) > 0 {
		byID := make(map[string]int, len(p.cmds))
		for i, c := range p.cmds {
			byID[string(c)] = i
		}
		for _, id := range recent {
			if i, ok := byID[id]; ok && !seen[i] {
				seen[i] = true
				add(i, 0)
			}
		}
	}
	for i := range p.cmds {
		if len(p.items) >= palMax {
			break
		}
		if !seen[i] {
			add(i, 0)
		}
	}
}

// refilterFiles lists the project files for the text; "name:40" goes to a
// line. Without text the recently opened ones come first.
func (s *state) refilterFiles() {
	p := &s.pal
	s.ensureIndex()
	p.line = 0
	if p.idx == nil {
		return
	}
	files, _, _ := p.idx.Files()
	name, line := splitLine(p.body)
	p.line = line
	if name != "" {
		for _, r := range ide.RankFuzzy(name, files, palMax) {
			p.items = append(p.items, palItem{title: files[r.Index], enabled: true})
		}
		return
	}
	recent := s.palRecent("f:")
	in := make(map[string]bool, len(recent))
	for _, f := range recent {
		in[f] = false
	}
	for _, f := range files {
		if _, ok := in[f]; ok {
			in[f] = true
		}
	}
	for _, f := range recent {
		if in[f] {
			in[f] = false // once
			p.items = append(p.items, palItem{title: f, enabled: true})
		}
	}
	shown := make(map[string]bool, len(p.items))
	for _, it := range p.items {
		shown[it.title] = true
	}
	for _, f := range files {
		if len(p.items) >= palMax {
			break
		}
		if !shown[f] {
			p.items = append(p.items, palItem{title: f, enabled: true})
		}
	}
}

// refilterLine offers the line typed after ":".
func (s *state) refilterLine() {
	p := &s.pal
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		p.note = s.tr.T("palette_why_file")
		return
	}
	last := t.ed.Buf.Lines()
	n, err := strconv.Atoi(p.body)
	if p.body == "" || err != nil || n < 1 {
		p.note = s.tr.TF("palette_line_hint", map[string]any{"Max": last})
		return
	}
	n = min(n, last)
	p.items = append(p.items, palItem{title: s.tr.TF("palette_line_row", map[string]any{"N": n}), enabled: true, line: n})
}

// refilterAddr offers the address typed after "$".
func (s *state) refilterAddr() {
	p := &s.pal
	if p.body == "" {
		p.note = s.tr.T("goto_addr_prompt")
		return
	}
	// After "$" bare hex digits are hex ("$c000"); every other notation the
	// parser knows (0xC000, %..., a label) is read as typed.
	text := p.body
	if isHexDigits(text) {
		text = "$" + text
	}
	if _, err := ide.ParseGotoAddr(text, s.memEnv()); err != nil {
		p.note = s.tr.TF("goto_addr_invalid", map[string]any{"Text": cutText(p.body, 40)})
		return
	}
	p.items = append(p.items, palItem{title: s.tr.TF("palette_addr_row", map[string]any{"Text": cutText(text, 40)}), enabled: true, arg: text})
}

// cmdDisabledReason says why a command cannot run now, from the one decision
// cmdState makes. It is empty for a command that can run.
func (s *state) cmdDisabledReason(c ide.Command) string {
	on, why := s.cmdState(c)
	if on {
		return ""
	}
	if r := s.specificReason(c); r != "" {
		return r
	}
	switch why {
	case whyProject:
		return s.tr.T("palette_why_project")
	case whySession:
		return s.tr.T("palette_why_session")
	case whyFile:
		return s.tr.T("palette_why_file")
	case whyGfx:
		return s.tr.T("palette_why_gfx")
	case whyC64:
		return s.tr.T("palette_why_c64")
	case whyBuiltin:
		return s.tr.T("why_builtin")
	case whyBusy, whyVIC20, whyEmulat:
		return s.machineWhy(why)
	}
	return s.tr.T("palette_why_generic")
}

func isHexDigits(t string) bool {
	if t == "" {
		return false
	}
	for i := 0; i < len(t); i++ {
		c := t[i]
		if c < '0' || c > '9' && c < 'A' || c > 'F' && c < 'a' || c > 'f' {
			return false
		}
	}
	return true
}

// disabledText is "Title: reason" for a command that cannot run now, the
// text of the status line after a click on its greyed menu row.
func (s *state) disabledText(c ide.Command) string {
	if r := s.cmdDisabledReason(c); r != "" {
		return s.tr.TF("cmd_disabled", map[string]any{"Title": s.cmdTitle(c), "Reason": r})
	}
	return s.cmdTitle(c)
}

// wordStartMatch reports whether pattern appears in text starting at the
// beginning of a word, ignoring case. It is linear in the text for a pattern
// of the capped length.
func wordStartMatch(pattern, text string) bool {
	pat := strings.ToLower(strings.TrimSpace(pattern))
	if pat == "" || len(pat) > 64 {
		return false
	}
	low := strings.ToLower(text)
	for i := 0; i < len(low); i++ {
		if i > 0 {
			prev := rune(low[i-1])
			if unicode.IsLetter(prev) || unicode.IsDigit(prev) {
				continue
			}
		}
		if strings.HasPrefix(low[i:], pat) {
			return true
		}
	}
	return false
}
