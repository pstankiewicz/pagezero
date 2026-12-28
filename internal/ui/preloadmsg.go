package ui

import (
	"errors"
	"strings"

	"pagezero/internal/toolchain"
)

// preloadMessage translates the errors of a run's preload (keys preload_*,
// see internal/preload and internal/ide/preload.go). args are shown as
// {{.Arg1}}, {{.Arg2}} and so on. Each ID is written out so the locale check
// can see it is used.
func (s *state) preloadMessage(key string, args []string) (string, bool) {
	data := map[string]any{}
	for i, a := range args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch key {
	case "preload_both":
		return s.tr.TF("preload_both", data), true
	case "preload_bad_address":
		return s.tr.TF("preload_bad_address", data), true
	case "preload_bad_bytes":
		return s.tr.TF("preload_bad_bytes", data), true
	case "preload_no_bytes":
		return s.tr.TF("preload_no_bytes", data), true
	case "preload_data_big":
		return s.tr.TF("preload_data_big", data), true
	case "preload_none":
		return s.tr.TF("preload_none", data), true
	case "preload_no_target":
		return s.tr.TF("preload_no_target", data), true
	case "preload_self":
		return s.tr.TF("preload_self", data), true
	case "preload_target_failed":
		return s.tr.TF("preload_target_failed", data), true
	case "preload_outside":
		return s.tr.TF("preload_outside", data), true
	case "preload_bad_file":
		return s.tr.TF("preload_bad_file", data), true
	case "preload_not_prg":
		return s.tr.TF("preload_not_prg", data), true
	case "preload_read_failed":
		return s.tr.TF("preload_read_failed", data), true
	case "preload_no_data":
		return s.tr.TF("preload_no_data", data), true
	case "preload_past":
		return s.tr.TF("preload_past", data), true
	case "preload_io":
		return s.tr.TF("preload_io", data), true
	case "preload_reserved":
		return s.tr.TF("preload_reserved", data), true
	case "preload_too_many":
		return s.tr.TF("preload_too_many", data), true
	case "preload_too_big":
		return s.tr.TF("preload_too_big", data), true
	case "preload_overlap_main":
		return s.tr.TF("preload_overlap_main", data), true
	case "preload_overlap":
		return s.tr.TF("preload_overlap", data), true
	case "preload_not_loaded":
		return s.tr.TF("preload_not_loaded", data), true
	case "preload_write":
		return s.tr.TF("preload_write", data), true
	case "attach_debug":
		return s.tr.TF("attach_debug", data), true
	case "attach_machine":
		return s.tr.TF("attach_machine", data), true
	case "attach_plain":
		return s.tr.TF("attach_plain", data), true
	case "attach_disk":
		return s.tr.TF("attach_disk", data), true
	case "attach_preload":
		return s.tr.TF("attach_preload", data), true
	case "attach_not_ready":
		return s.tr.TF("attach_not_ready", data), true
	case "preload_machine":
		return s.tr.TF("preload_machine", data), true
	case "preload_vice_basic":
		return s.tr.TF("preload_vice_basic", data), true
	}
	return "", false
}

// preloadRunStatus is the status line of a run that a preload error refused,
// in the UI's language; ok is false for any other error.
func (s *state) preloadRunStatus(err error) (string, bool) {
	var k *toolchain.Keyed
	if !errors.As(err, &k) {
		return "", false
	}
	m, ok := s.preloadMessage(k.Key, strings.Split(k.Arg, toolchain.ArgSep))
	if !ok {
		return "", false
	}
	return s.tr.TF("status_run_error", map[string]any{"Err": m}), true
}
