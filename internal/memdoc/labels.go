package memdoc

// layerLabel is the translated name of a layer. Every ID is written out so
// that the locale check sees it is used.
func (l Labels) layerLabel(x Layer) string {
	switch x {
	case LayerBASIC:
		return l.T("memdoc_layer_basic")
	case LayerKERNAL:
		return l.T("memdoc_layer_kernal")
	case LayerChar:
		return l.T("memdoc_layer_char")
	case LayerIO:
		return l.T("memdoc_layer_io")
	case LayerColor:
		return l.T("memdoc_layer_color")
	case LayerExpIO:
		return l.T("memdoc_layer_expio")
	case LayerCart:
		return l.T("memdoc_layer_cart")
	case LayerROMBank:
		return l.T("memdoc_layer_rombank")
	case LayerDOS:
		return l.T("memdoc_layer_dos")
	}
	return l.T("memdoc_layer_ram")
}

// bankingNote is the translated banking note of a machine (Source.Banking).
// Every ID is written out so that the locale check sees it is used.
func (l Labels) bankingNote(id string, data map[string]any) string {
	switch id {
	case "memdoc_banking_plus4":
		return l.TF("memdoc_banking_plus4", data)
	case "memdoc_banking_c128":
		return l.TF("memdoc_banking_c128", data)
	case "memdoc_banking_x16":
		return l.TF("memdoc_banking_x16", data)
	case "memdoc_banking_mega65":
		return l.TF("memdoc_banking_mega65", data)
	}
	return ""
}

// kindLabel is the translated name of a kind of cell; "" for an unknown one.
func (l Labels) kindLabel(k string) string {
	switch k {
	case "reg":
		return l.T("memdoc_kind_reg")
	case "ptr":
		return l.T("memdoc_kind_ptr")
	case "var":
		return l.T("memdoc_kind_var")
	case "vec":
		return l.T("memdoc_kind_vec")
	case "buf":
		return l.T("memdoc_kind_buf")
	case "stack":
		return l.T("memdoc_kind_stack")
	case "screen":
		return l.T("memdoc_kind_screen")
	case "color":
		return l.T("memdoc_kind_color")
	case "sprptr":
		return l.T("memdoc_kind_sprptr")
	case "free":
		return l.T("memdoc_kind_free")
	case "unused":
		return l.T("memdoc_kind_unused")
	case "sys":
		return l.T("memdoc_kind_sys")
	case "basic":
		return l.T("memdoc_kind_basic")
	case "code":
		return l.T("memdoc_kind_code")
	case "data":
		return l.T("memdoc_kind_data")
	case "table":
		return l.T("memdoc_kind_table")
	case "jmp":
		return l.T("memdoc_kind_jmp")
	case "exp":
		return l.T("memdoc_kind_exp")
	case "cart":
		return l.T("memdoc_kind_cart")
	case "chargen":
		return l.T("memdoc_kind_chargen")
	}
	return ""
}

// accessLabel is the translated access mode of a register.
func (l Labels) accessLabel(a Access) string {
	switch a {
	case ReadOnly:
		return l.T("memdoc_access_ro")
	case WriteOnly:
		return l.T("memdoc_access_wo")
	case ReadWrite:
		return l.T("memdoc_access_rw")
	}
	return ""
}

// Kinds lists every kind of cell the data uses, for the tests.
var Kinds = []string{"reg", "ptr", "var", "vec", "buf", "stack", "screen", "color", "sprptr", "free", "unused", "sys", "basic", "code", "data", "table", "jmp", "exp", "cart", "chargen"}
