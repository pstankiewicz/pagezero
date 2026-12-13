package ui

import (
	"errors"
	"path/filepath"

	"pagezero/internal/project"
)

// Disk build targets in the interface: the disk tab says when a build target
// writes the image (and that edits are replaced by the next build), and the
// explorer adds a file to such a target with a minimal edit of pagezero.toml.

// diskBuiltBy returns the name of the project's disk target that writes the
// image of the tab, or "".
func (s *state) diskBuiltBy(t *diskTab) string {
	p := s.ws.Project
	if p == nil || t == nil || t.path == "" {
		return ""
	}
	rel, ok := p.Rel(t.path)
	if !ok {
		return ""
	}
	if tg, ok := p.TargetWritingTo(rel); ok {
		return tg.Name
	}
	return ""
}

// addToDiskTarget lists the file in the files of the disk target.
func (s *state) addToDiskTarget(abs, target string) {
	p := s.ws.Project
	if p == nil {
		return
	}
	rel, ok := p.Rel(abs)
	if !ok {
		s.status = s.tr.T("disk_target_outside")
		return
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		s.status = msg
		return
	}
	err := project.AddDiskFile(p.Root, target, rel)
	switch {
	case errors.Is(err, project.ErrDiskFileDup):
		s.status = s.tr.TF("disk_target_dup", map[string]any{"Name": filepath.Base(abs), "Target": target})
	case err != nil:
		s.status = s.tr.T("disk_target_failed")
	default:
		s.tomlEdited()
		s.reloadProject()
		s.status = s.tr.TF("disk_target_added", map[string]any{"Name": filepath.Base(abs), "Target": target})
	}
}

// diskTargetItems are the context menu entries that add the file to each disk
// target of the project; none when the project has no disk target or the
// file is not a file of the project.
func (s *state) diskTargetItems(n *node) []menuItem {
	p := s.ws.Project
	if p == nil || n.dir || n.inImage() {
		return nil
	}
	if _, ok := p.Rel(n.path); !ok {
		return nil
	}
	var items []menuItem
	for _, tg := range p.DiskTargets() {
		name := tg.Name
		items = append(items, menuItem{
			label: s.tr.TF("explorer_add_to_target", map[string]any{"Target": name}),
			act:   func() { s.addToDiskTarget(n.path, name) },
		})
	}
	return items
}
