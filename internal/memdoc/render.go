package memdoc

import (
	"strconv"
	"strings"
)

// Labels translates the words of the rendered documentation (the layer
// names, the table headings). Tr gets a message ID and the data of its
// {{.Name}} placeholders; nil gives the ID itself.
type Labels struct {
	Tr func(id string, data map[string]any) string
}

// T translates a message without data.
func (l Labels) T(id string) string { return l.TF(id, nil) }

// TF translates a message with data.
func (l Labels) TF(id string, data map[string]any) string {
	if l.Tr == nil {
		return id
	}
	return l.Tr(id, data)
}

// Options says how a cell is rendered.
type Options struct {
	Lang string // "en" or "pl"
	L    Labels
	// Compact gives the short form of the hover: the title, the first
	// sentence and one line about the processor port.
	Compact bool
}

// Hex4 is an address as $XXXX.
func Hex4(v uint16) string { return hex4(v) }

// Title is the one-line name of a cell: "$D020 EXTCOL", or just the address
// when the cell has no code name.
func (c Cell) Title() string {
	if n := c.Name(); n != "" {
		return hex4(c.Addr) + " " + n
	}
	return hex4(c.Addr)
}

// Markdown renders the documentation of a cell in the small markdown subset
// of the hovers: **bold**, `code`, paragraphs and | tables |.
func (s *Set) Markdown(c Cell, o Options) string {
	var b strings.Builder
	l := o.L
	b.WriteString("**" + hex4(c.Addr) + " · " + strconv.Itoa(int(c.Addr)))
	if n := c.Name(); n != "" {
		b.WriteString(" · " + n)
	}
	b.WriteString("**")
	if c.Chip != "" {
		b.WriteString(" · " + c.Chip)
	}
	// The layer the CPU sees at power-on comes first.
	docs := s.orderedDocs(c)
	if len(docs) == 0 {
		return strings.TrimRight(b.String(), "\n")
	}
	primary := docs[0]
	if o.Compact {
		b.WriteString("\n\n" + s.compactBody(c, primary, o))
		if line := s.rolesLine(c, o); line != "" {
			b.WriteString("\n\n" + line)
		}
		return b.String()
	}
	if len(primary.Entry.Aliases) > 0 {
		b.WriteString("\n\n" + l.TF("memdoc_aliases", map[string]any{"Names": strings.Join(primary.Entry.Aliases, ", ")}))
	}
	if c.Mirror != nil {
		b.WriteString("\n\n" + l.TF("memdoc_mirror", map[string]any{
			"Addr": hex4(c.Folded), "Chip": c.Chip, "Period": int(c.Mirror.Period), "Last": hex4(c.Mirror.Hi)}))
	}
	for i, d := range docs {
		b.WriteString("\n\n")
		b.WriteString(s.layerBody(c, d, i == 0, o))
	}
	if r := s.rolesTable(c, o); r != "" {
		b.WriteString("\n\n" + r)
	}
	if _, ok := c.Doc(LayerCart); ok {
		b.WriteString("\n\n" + l.T("memdoc_cart_note"))
	}
	return b.String()
}

// orderedDocs lists the layer docs of a cell with the layer that the CPU
// sees after power-on first, then the other layers in layer order. The
// cartridge layer, which no processor port setting selects, comes last.
func (s *Set) orderedDocs(c Cell) []LayerDoc {
	var first Layer
	for _, r := range c.Roles {
		if r.Port == c.DefaultPort {
			first = r.Read
		}
	}
	var out []LayerDoc
	if d, ok := c.Doc(first); ok {
		out = append(out, d)
	}
	for _, d := range c.Docs {
		if d.Layer != first {
			out = append(out, d)
		}
	}
	return out
}

// firstSentence is the text up to its first full stop followed by a space.
func firstSentence(s string) string {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '.' && s[i+1] == ' ' {
			return s[:i+1]
		}
	}
	return s
}

// compactBody is the short text of the hover.
func (s *Set) compactBody(c Cell, d LayerDoc, o Options) string {
	e := d.Entry
	var b strings.Builder
	if k := s.kindLine(c, d, o, true); k != "" {
		b.WriteString(k + "\n")
	}
	b.WriteString(firstSentence(e.Text(o.Lang)))
	if len(e.Fields) > 0 {
		var names []string
		for _, f := range e.Fields {
			if f.Name != "" {
				names = append(names, f.Name+" ("+f.Bits()+")")
			}
		}
		if len(names) > 0 && len(names) <= 8 {
			b.WriteString("\n" + o.L.TF("memdoc_bits_line", map[string]any{"Bits": strings.Join(names, ", ")}))
		}
	}
	return b.String()
}

// kindLine says what kind of cell it is, with the position inside the entry.
func (s *Set) kindLine(c Cell, d LayerDoc, o Options, withLayer bool) string {
	e := d.Entry
	l := o.L
	var parts []string
	if withLayer {
		parts = append(parts, l.layerLabel(d.Layer))
	}
	if e.Kind != "" {
		parts = append(parts, l.kindLabel(e.Kind))
	}
	if e.Access != AccessNone {
		parts = append(parts, l.accessLabel(e.Access))
	}
	if p := s.positionLine(d, o); p != "" {
		parts = append(parts, p)
	}
	return strings.Join(parts, " · ")
}

// positionLine tells which cell of a range it is: the byte of a pointer, the
// row and column of a screen cell, the sprite of a pointer, the pixel row of
// a glyph, the stack pointer value.
func (s *Set) positionLine(d LayerDoc, o Options) string {
	e, l := d.Entry, o.L
	off := d.Offset()
	switch e.Kind {
	case "screen", "color":
		if e.Len() >= 1000 {
			return l.TF("memdoc_row_col", map[string]any{"Row": off / 40, "Col": off % 40})
		}
	case "sprptr":
		return l.TF("memdoc_sprite_ptr", map[string]any{"N": off})
	case "chargen":
		return l.TF("memdoc_glyph", map[string]any{"Code": (int(d.Addr)-int(e.Lo))/8 + glyphBase(e), "Row": off % 8})
	case "stack":
		return l.TF("memdoc_stack", map[string]any{"SP": "$" + hex2(int(d.Addr)-0x100)})
	}
	if e.Len() == 2 && (e.Kind == "ptr" || e.Kind == "vec") {
		if off == 0 {
			return l.T("memdoc_low_byte")
		}
		return l.T("memdoc_high_byte")
	}
	if e.Len() > 1 {
		return l.TF("memdoc_offset", map[string]any{"N": off + 1, "Total": e.Len(), "Range": hex4(e.Lo) + "-" + hex4(e.Hi)})
	}
	return ""
}

// glyphBase is the screen code of the first glyph of a character ROM entry:
// the reversed halves start at 128.
func glyphBase(e *Entry) int {
	if (int(e.Lo)-0xD000)/0x400%2 == 1 {
		return 128
	}
	return 0
}

func hex2(v int) string {
	const d = "0123456789ABCDEF"
	return string([]byte{d[v>>4&15], d[v&15]})
}

// layerBody describes one layer of a cell: its heading, the text and the
// bits of a register.
func (s *Set) layerBody(c Cell, d LayerDoc, primary bool, o Options) string {
	e, l := d.Entry, o.L
	var b strings.Builder
	head := l.layerLabel(d.Layer)
	b.WriteString("**" + head + "**")
	if e.Name != "" {
		b.WriteString(" · " + e.Name)
	}
	if k := s.kindLine(c, d, o, false); k != "" {
		b.WriteString("\n" + k)
	}
	b.WriteString("\n" + e.Text(o.Lang))
	if len(e.Fields) > 0 {
		b.WriteString("\n\n| " + l.T("memdoc_col_bits") + " | " + l.T("memdoc_col_name") + " | " + l.T("memdoc_col_meaning") + " |\n|---|---|---|\n")
		for _, f := range e.Fields {
			n := f.Name
			if n == "" {
				n = "-"
			}
			b.WriteString("| " + f.Bits() + " | " + n + " | " + f.Text(o.Lang) + " |\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// groupRoles lists, for each layer the CPU can see, the port values that
// select it, in the order of the first port value.
func groupRoles(c Cell) (order []Layer, ports map[Layer][]int) {
	ports = map[Layer][]int{}
	for _, r := range c.Roles {
		if _, seen := ports[r.Read]; !seen {
			order = append(order, r.Read)
		}
		ports[r.Read] = append(ports[r.Read], int(r.Port))
	}
	return order, ports
}

// portList writes port values as "0, 4" or "5-7".
func portList(ps []int) string {
	var parts []string
	for i := 0; i < len(ps); {
		j := i
		for j+1 < len(ps) && ps[j+1] == ps[j]+1 {
			j++
		}
		switch {
		case j == i:
			parts = append(parts, strconv.Itoa(ps[i]))
		case j == i+1:
			parts = append(parts, strconv.Itoa(ps[i]), strconv.Itoa(ps[j]))
		default:
			parts = append(parts, strconv.Itoa(ps[i])+"-"+strconv.Itoa(ps[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// rolesLine is the one-line summary of the hover: which layer shows for
// which values of the processor port. Empty when only one layer can show.
func (s *Set) rolesLine(c Cell, o Options) string {
	if s.banking != "" {
		return "" // one configuration only; the full text has the note
	}
	order, ports := groupRoles(c)
	if len(order) < 2 {
		return ""
	}
	var parts []string
	for _, l := range order {
		parts = append(parts, o.L.layerLabel(l)+" "+portList(ports[l]))
	}
	return o.L.TF("memdoc_roles_line", map[string]any{"List": strings.Join(parts, " · ")})
}

// rolesTable is the table of all eight settings of the processor port.
func (s *Set) rolesTable(c Cell, o Options) string {
	if len(c.Roles) == 0 {
		return ""
	}
	l := o.L
	if s.banking != "" {
		order, _ := groupRoles(c)
		return l.bankingNote(s.banking, map[string]any{"Layer": l.layerLabel(order[0])})
	}
	if order, _ := groupRoles(c); len(order) == 1 {
		// The same layer in every setting: one line says so.
		return l.TF("memdoc_always", map[string]any{"Layer": l.layerLabel(order[0])})
	}
	var b strings.Builder
	b.WriteString("**" + l.T("memdoc_roles_title") + "**\n\n")
	b.WriteString("| $01 | " + l.T("memdoc_col_lines") + " | " + l.T("memdoc_col_read") + " | " + l.T("memdoc_col_write") + " |\n|---|---|---|---|\n")
	for _, r := range c.Roles {
		bits := []string{"0", "0", "0"}
		for i := 0; i < 3; i++ {
			if r.Port>>uint(i)&1 != 0 {
				bits[i] = "1"
			}
		}
		first := strconv.Itoa(int(r.Port))
		if r.Port == c.DefaultPort {
			// A bold cell marks the row of the power-on setting.
			first = "**" + first + " (" + l.T("memdoc_default") + ")**"
		}
		b.WriteString("| " + first + " | " + bits[0] + " " + bits[1] + " " + bits[2] + " | " + l.layerLabel(r.Read) + " | " + l.layerLabel(r.Write) + " |\n")
	}
	b.WriteString("\n" + l.T("memdoc_roles_note"))
	return b.String()
}
