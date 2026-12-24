package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"pagezero/internal/ide"
	"pagezero/internal/opencbm"
	"pagezero/internal/sdcopy"
	"pagezero/internal/settings"
	"pagezero/internal/teensyrom"
)

// Real hardware besides the Ultimate (docs/hardware.md): the commands in
// Build > Real Hardware, their disabled reasons, the questions before a card
// file is replaced and a disk is overwritten, and the messages.

// hwUI is the state of the hardware commands.
type hwUI struct {
	job    ide.HWKind // the hardware of the job startJob is about to make
	folder string     // the card folder of that job

	// The menu and the palette ask cmdState for every row on every frame, and
	// the answers need the settings file and the PATH. The UI thread never
	// touches the disk for them: a goroutine fills this cache (mu guards it)
	// and cmdState reads it. Until the first answer arrives nothing is set.
	mu              sync.Mutex
	loading         bool
	gen             int // bumped by hwInvalidate: a load that started before it is stale
	at              time.Time
	d64copy, cbmctl bool
	portSet         bool
	sdFolder        string
	ntsc, livePrev  bool              // [emulator] video and [debug] live_preview, for cmdState and the check marks
	liveHzOn        int               // the live preview rate when the preview is on
	hotReload       bool              // [run] hot_reload_on_save
	snap            settings.Settings // the whole settings file in memory (see userSettings)
	snapOK          bool              // snap holds a loaded file
	subPath         string            // the settings file the subscription follows
	unsub           func()
	pend            int           // settings writes queued or running (UI thread)
	wlast           chan struct{} // closed when the latest queued write is done
}

const hwToolsTTL = 5 * time.Second

// hwRefresh starts a reload of the cache in the background when it is older
// than hwToolsTTL (or was invalidated). It never blocks.
func (s *state) hwRefresh() {
	s.hwSubscribe()
	h := &s.hw
	h.mu.Lock()
	if h.loading || (!h.at.IsZero() && time.Since(h.at) <= hwToolsTTL) {
		h.mu.Unlock()
		return
	}
	h.loading = true
	gen := h.gen
	h.mu.Unlock()
	cfg, wake := s.cfg, s.wake
	go func() {
		set := settings.Default()
		if cfg != nil {
			if got, _, err := settings.Load(cfg.SettingsPath()); err == nil {
				set = got
			}
		}
		_, e1 := settings.Resolve(set.Tools.D64Copy, "d64copy")
		_, e2 := settings.Resolve(set.Tools.CbmCtrl, "cbmctrl")
		h.mu.Lock()
		type shown struct {
			d64, cbm, port bool
			sd             string
			ntsc, live     bool
			hz             int
			hot            bool
		}
		was := shown{h.d64copy, h.cbmctl, h.portSet, h.sdFolder, h.ntsc, h.livePrev, h.liveHzOn, h.hotReload}
		h.d64copy, h.cbmctl, h.portSet, h.sdFolder = e1 == nil, e2 == nil, set.Hardware.TeensyROMPort != "", set.Hardware.SDFolder
		if gen == h.gen && h.pend == 0 {
			h.ntsc, h.livePrev = set.Emulator.NTSC(), set.Debug.LivePreview
			on := set.Debug
			on.LivePreview = true
			h.liveHzOn, h.hotReload = on.LiveHz(), set.Run.HotReloadOnSave
			h.snap, h.snapOK = set, true
			h.at = time.Now()
		}
		h.loading = false
		now := shown{h.d64copy, h.cbmctl, h.portSet, h.sdFolder, h.ntsc, h.livePrev, h.liveHzOn, h.hotReload}
		h.mu.Unlock()
		// A reload that finds what the screen already shows asks for no frame
		// (ux-principles 7.2: an idle window owes nobody a redraw).
		if wake != nil && now != was {
			wake()
		}
	}()
}

// hwSubscribe keeps the settings snapshot current: every edit made through the
// settings package replaces it with the text that was written (no disk read),
// and a reload follows for the cached tool checks. It follows s.cfg, so a
// changed settings path starts a new subscription and a new load.
func (s *state) hwSubscribe() {
	if s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	h := &s.hw
	h.mu.Lock()
	if h.subPath == path {
		h.mu.Unlock()
		return
	}
	cancel := h.unsub
	h.subPath, h.snapOK, h.at = path, false, time.Time{}
	h.gen++
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	unsub := settings.Subscribe(func(p, text string) {
		if p != path {
			return
		}
		set, _, err := settings.Parse([]byte(text))
		h.mu.Lock()
		if err == nil && h.pend <= 1 { // a later queued write is already in the snapshot
			h.snap, h.snapOK = set, true
			h.ntsc, h.livePrev = set.Emulator.NTSC(), set.Debug.LivePreview
			h.hotReload = set.Run.HotReloadOnSave
		}
		h.at = time.Time{}
		h.gen++
		h.mu.Unlock()
	})
	h.mu.Lock()
	h.unsub = unsub
	h.mu.Unlock()
}

// hwInvalidate drops the cache after a settings change; the next frame reloads.
func (s *state) hwInvalidate() {
	s.hw.mu.Lock()
	s.hw.at = time.Time{}
	s.hw.gen++
	s.hw.mu.Unlock()
}

// hwTools says whether d64copy and cbmctrl can be found (cached).
func (s *state) hwTools() (d64copy, cbmctrl bool) {
	s.hwRefresh()
	s.hw.mu.Lock()
	defer s.hw.mu.Unlock()
	return s.hw.d64copy, s.hw.cbmctl
}

// uiFlags gives the video standard and the live preview flag for cmdState and
// the check marks (cached: the UI thread never reads the settings file).
func (s *state) uiFlags() (ntsc, livePreview bool) {
	s.hwRefresh()
	s.hw.mu.Lock()
	defer s.hw.mu.Unlock()
	return s.hw.ntsc, s.hw.livePrev
}

// liveHz is the live preview rate (0 when it is off), from the cache.
func (s *state) liveHz() int {
	s.hwRefresh()
	s.hw.mu.Lock()
	defer s.hw.mu.Unlock()
	if !s.hw.livePrev {
		return 0
	}
	return s.hw.liveHzOn
}

// uiFlagsSet records a value just written to the settings file, so the next
// frame shows it before the background reload comes back, and asks for a
// reload.
func (s *state) uiFlagsSet(set func(h *hwUI)) {
	s.hw.mu.Lock()
	set(&s.hw)
	s.hw.mu.Unlock()
	s.hwInvalidate()
}

// hotReloadOn says [run] hot_reload_on_save is on (cached).
func (s *state) hotReloadOn() bool {
	s.hwRefresh()
	s.hw.mu.Lock()
	defer s.hw.mu.Unlock()
	return s.hw.hotReload
}

// hwPortSet says the TeensyROM port is set (cached, no disk read).
func (s *state) hwPortSet() bool {
	s.hwRefresh()
	s.hw.mu.Lock()
	defer s.hw.mu.Unlock()
	return s.hw.portSet
}

// hwOutputKind is the extension of the output of the target a hardware job
// would build ("" when there is no target).
func (s *state) hwOutputKind() string {
	p := s.ws.Project
	if p == nil {
		return ""
	}
	name := s.buildTarget()
	for _, t := range p.Targets {
		if t.Name == name {
			return ide.OutputKind(t.Output)
		}
	}
	return ""
}

// Why keys of the hardware commands.
const (
	whyHWPort = "hw_port"
	whyHWTool = "hw_tool"
	whyHWKind = "hw_kind"
)

// hardwareCmdState is cmdState of the hardware commands (ok false: not one).
func (s *state) hardwareCmdState(c ide.Command) (on bool, why string, ok bool) {
	hasProject := s.wsLoaded && s.ws.Project != nil
	switch c {
	case ide.CmdHWTeensyROM:
		switch {
		case !hasProject:
			return false, whyProject, true
		case !s.hwPortSet():
			return false, whyHWPort, true
		case s.hwOutputKind() != ".prg":
			return false, whyHWKind, true
		}
		return true, "", true
	case ide.CmdHWSDCard:
		switch {
		case !hasProject:
			return false, whyProject, true
		case sdcopy.Kind("x"+s.hwOutputKind()) == "":
			return false, whyHWKind, true
		}
		return true, "", true
	case ide.CmdHWDisk1541:
		d64, _ := s.hwTools()
		switch {
		case !hasProject:
			return false, whyProject, true
		case !d64:
			return false, whyHWTool, true
		case s.hwOutputKind() != ".d64":
			return false, whyHWKind, true
		}
		return true, "", true
	case ide.CmdHWTeensyROMTest:
		return s.hwPortSet(), whyHWPort, true
	case ide.CmdHWDriveTest:
		_, cc := s.hwTools()
		return cc, whyHWTool, true
	}
	return false, "", false
}

// hardwareReason is the text of the reason of a disabled hardware command.
func (s *state) hardwareReason(c ide.Command) string {
	on, why, ok := s.hardwareCmdState(c)
	if !ok || on {
		return ""
	}
	switch why {
	case whyHWPort:
		return s.tr.T("why_hw_port")
	case whyHWTool:
		return s.tr.T("why_hw_tool")
	case whyHWKind:
		switch c {
		case ide.CmdHWTeensyROM:
			return s.tr.T("why_hw_kind_prg")
		case ide.CmdHWDisk1541:
			return s.tr.T("why_hw_kind_d64")
		}
		return s.tr.T("why_hw_kind_card")
	}
	return ""
}

// hwJobKind is the hardware of the job being started (startJobNet asks).
func (s *state) hwJobKind(kind jobKind) ide.HWKind {
	if kind != jobHardware {
		return ""
	}
	return s.hw.job
}

func (s *state) hardwareCommands() {
	s.disp.On(ide.CmdHWTeensyROM, func() { s.startHardware(ide.HWTeensyROM, "") })
	s.disp.On(ide.CmdHWDisk1541, func() { s.startHardware(ide.HWDisk1541, "") })
	s.disp.On(ide.CmdHWSDCard, s.copyToSD)
	s.disp.On(ide.CmdHWTeensyROMTest, func() { s.hwBackground(s.ctl.TestTeensyROM) })
	s.disp.On(ide.CmdHWDriveTest, func() { s.hwBackground(s.ctl.TestDrive) })
}

func (s *state) startHardware(k ide.HWKind, folder string) {
	s.hw.job, s.hw.folder = k, folder
	s.startJob(jobHardware)
	s.hw.job, s.hw.folder = "", ""
}

// hwBackground starts a hardware action of the controller.
func (s *state) hwBackground(f func() error) {
	if err := f(); err != nil {
		if errors.Is(err, ide.ErrBusy) {
			s.status = s.tr.T("status_build_busy")
		} else {
			s.status = s.hwErrText(err)
		}
		return
	}
	s.poll()
}

// hwSDFolder is the card folder of the settings (cached, no disk read).
func (s *state) hwSDFolder() string {
	s.hwRefresh()
	s.hw.mu.Lock()
	defer s.hw.mu.Unlock()
	return s.hw.sdFolder
}

// chooseCardFolder asks for the card folder and copies to it.
func (s *state) chooseCardFolder() {
	s.ask1(s.dlg.chooseFolder, func(p string) {
		if p != "" {
			s.startHardware(ide.HWSDCard, p)
		}
	})
}

// copyToSD asks for the card folder (or takes the one of the settings) and
// starts the job.
func (s *state) copyToSD() {
	// The folder comes from the cache: no disk read on the click. A folder
	// that is gone is reported by the job, which checks it off the UI thread.
	if f := s.hwSDFolder(); f != "" {
		s.startHardware(ide.HWSDCard, f)
		return
	}
	s.chooseCardFolder()
}

// hwDevice is the name of the hardware in the user's language.
func (s *state) hwDevice(k ide.HWKind) string {
	switch k {
	case ide.HWTeensyROM:
		return s.tr.T("hw_dev_teensyrom")
	case ide.HWSDCard:
		return s.tr.T("hw_dev_sdcard")
	}
	return s.tr.T("hw_dev_disk1541")
}

// hwPercent is the progress in percent (0 when the size is not known).
func hwPercent(h ide.HWStatus) int {
	if h.Total <= 0 {
		return 0
	}
	return min(100, h.Done*100/h.Total)
}

// hwText is the status line of a hardware status.
func (s *state) hwText(h ide.HWStatus) string {
	name := filepath.Base(h.Path)
	d := map[string]any{"Port": h.Detail, "Version": h.Version, "Path": h.Path, "Source": filepath.Base(h.Source), "Name": name, "Drive": h.Drive,
		"Percent": hwPercent(h), "Blocks": s.plural("blocks", h.Done), "Device": s.hwDevice(h.Kind), "Type": h.Version, "Kind": h.Detail}
	switch h.Stage {
	case ide.HWTesting:
		if h.Kind == ide.HWDisk1541 {
			return s.tr.T("hw_testing_drive")
		}
		return s.tr.T("hw_testing_teensyrom")
	case ide.HWTestOK:
		if h.Kind == ide.HWDisk1541 {
			return s.tr.TF("hw_test_ok_drive", d)
		}
		return s.tr.TF("hw_test_ok_teensyrom", d)
	case ide.HWSending:
		switch h.Kind {
		case ide.HWTeensyROM:
			return s.tr.TF("hw_sending_teensyrom", d)
		case ide.HWSDCard:
			return s.tr.T("hw_sending_sdcard")
		}
		return s.tr.TF("hw_sending_disk1541", d)
	case ide.HWDone:
		switch h.Kind {
		case ide.HWTeensyROM:
			return s.tr.TF("hw_done_teensyrom", d)
		case ide.HWSDCard:
			if h.Replaced {
				return s.tr.TF("hw_done_sdcard_replaced", d)
			}
			return s.tr.TF("hw_done_sdcard", d)
		}
		return s.tr.TF("hw_done_disk1541", d)
	case ide.HWFailed:
		d["Err"] = s.hwErrText(h.Err)
		switch h.Kind {
		case ide.HWTeensyROM:
			return s.tr.TF("hw_failed_teensyrom", d)
		case ide.HWSDCard:
			return s.tr.TF("hw_failed_sdcard", d)
		}
		return s.tr.TF("hw_failed_disk1541", d)
	case ide.HWNotSet:
		switch h.NotSet {
		case ide.HWSetPort:
			return s.tr.T("hw_notset_port")
		case ide.HWSetFolder:
			return s.tr.T("hw_notset_folder")
		}
		return s.tr.T("hw_notset_tool")
	case ide.HWWrongKind:
		return s.tr.TF("hw_wrong_kind", d)
	case ide.HWAskReplace:
		return s.tr.TF("hw_replace_msg", d)
	case ide.HWConfirmDisk:
		return s.tr.TF("hw_disk_msg", d)
	case ide.HWInterrupted:
		return s.tr.TF("hw_interrupted_disk1541", d)
	}
	return ""
}

// hwErrText is the reason a hardware call failed, in the UI's language; the
// text of the tool or of the cartridge is quoted and capped.
func (s *state) hwErrText(err error) string {
	if err == nil {
		return ""
	}
	var de *teensyrom.DeviceError
	var te *opencbm.ToolError
	q := func(t string) map[string]any {
		return map[string]any{"Text": strings.TrimRight(capText(t, 200), ". \t")}
	}
	switch {
	case errors.As(err, &de):
		return s.tr.TF("hw_err_device", q(de.Text))
	case errors.Is(err, teensyrom.ErrMinimal):
		return s.tr.T("hw_err_minimal")
	case errors.Is(err, teensyrom.ErrBusy):
		return s.tr.T("hw_err_busy")
	case errors.Is(err, teensyrom.ErrNoAnswer):
		return s.tr.T("hw_err_noanswer")
	case errors.Is(err, teensyrom.ErrBootWait):
		return s.tr.T("hw_err_bootwait")
	case errors.Is(err, teensyrom.ErrTooLarge), errors.Is(err, sdcopy.ErrTooLarge):
		return s.tr.T("hw_err_toolarge")
	case errors.Is(err, teensyrom.ErrBadPath), errors.Is(err, teensyrom.ErrBadPort), errors.Is(err, teensyrom.ErrNoStorage):
		return s.tr.T("hw_err_badpath")
	case errors.Is(err, teensyrom.ErrProtocol):
		return s.tr.T("hw_err_protocol")
	case errors.Is(err, context.DeadlineExceeded):
		return s.tr.T("hw_err_timeout")
	case errors.Is(err, sdcopy.ErrBadFolder):
		return s.tr.T("hw_err_badfolder")
	case errors.Is(err, sdcopy.ErrNotDir):
		return s.tr.T("hw_err_notdir")
	case errors.Is(err, sdcopy.ErrNotFile):
		return s.tr.T("hw_err_notfile")
	case errors.Is(err, sdcopy.ErrKind):
		return s.tr.T("hw_err_kind")
	case errors.Is(err, opencbm.ErrNoDrive):
		if errors.As(err, &te) {
			return s.tr.TF("hw_err_nodrive", q(te.Text))
		}
		return s.tr.TF("hw_err_nodrive", q(""))
	case errors.Is(err, opencbm.ErrFailed):
		if errors.As(err, &te) {
			return s.tr.TF("hw_err_copyfailed", q(te.Text))
		}
		return s.tr.TF("hw_err_copyfailed", q(""))
	case errors.Is(err, opencbm.ErrImage):
		return s.tr.T("hw_err_image")
	case errors.Is(err, os.ErrPermission):
		return s.tr.T("hw_err_permission")
	}
	return s.osErrText(err)
}

// hwFollow reacts to a finished hardware status: questions and toasts. It
// runs from the toast router when a status is new and the controller idle.
func (s *state) hwFollow(h ide.HWStatus) {
	toolsAct := toastAct{label: s.tr.T("toast_open_tools"), act: func() { s.openTools("d64copy") }, primary: true}
	settingsAct := toastAct{label: s.tr.T("toast_open_settings"), act: s.openSettings, primary: true}
	switch h.Stage {
	case ide.HWAskReplace:
		src, folder := h.Source, h.Folder
		s.showModal(s.tr.T("hw_replace_title"), s.hwText(h),
			modalBtn{label: s.tr.T("hw_replace_btn"), def: true, act: func() { s.hwBackground(func() error { return s.ctl.CopyToCard(src, folder, true) }) }},
			modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
	case ide.HWConfirmDisk:
		img := h.Path
		s.showModal(s.tr.TF("hw_disk_title", map[string]any{"Drive": h.Drive}), s.hwText(h),
			modalBtn{label: s.tr.T("hw_disk_btn"), danger: true, act: func() { s.hwBackground(func() error { return s.ctl.WriteDisk(img) }) }},
			modalBtn{label: s.tr.T("btn_cancel"), cancel: true, def: true})
	case ide.HWDone, ide.HWTestOK:
		n := notice{kind: toastSuccess, key: "hardware", text: s.hwText(h)}
		if h.Stage == ide.HWDone && h.Kind == ide.HWSDCard && h.Path != "" {
			path := h.Path
			n.acts = []toastAct{{label: s.tr.T("toast_open_folder"), act: func() { s.revealPath(path) }, primary: true}}
		}
		s.notify(n)
	case ide.HWFailed:
		n := notice{kind: toastError, key: "hardware", text: s.hwText(h)}
		switch h.Kind {
		case ide.HWSDCard:
			if errors.Is(h.Err, sdcopy.ErrNotDir) || errors.Is(h.Err, sdcopy.ErrBadFolder) {
				n.acts = []toastAct{{label: s.tr.T("hw_choose_folder"), act: s.chooseCardFolder, primary: true}}
			}
		case ide.HWTeensyROM:
			n.acts = []toastAct{{label: s.tr.T("toast_test_connection"), act: func() { s.hwBackground(s.ctl.TestTeensyROM) }, primary: true}}
		case ide.HWDisk1541:
			n.acts = []toastAct{{label: s.tr.T("toast_test_connection"), act: func() { s.hwBackground(s.ctl.TestDrive) }, primary: true}}
		}
		s.notify(n)
	case ide.HWNotSet:
		n := notice{kind: toastError, key: "hardware", text: s.hwText(h)}
		if h.NotSet == ide.HWSetTool {
			n.acts = []toastAct{toolsAct}
		} else if h.NotSet == ide.HWSetPort {
			n.acts = []toastAct{settingsAct}
		}
		s.notify(n)
	case ide.HWWrongKind:
		s.notify(notice{kind: toastError, key: "hardware", text: s.hwText(h)})
	case ide.HWInterrupted:
		// The next step is to write the disk again; it asks first, as always.
		s.notify(notice{kind: toastWarning, key: "hardware", text: s.hwText(h),
			acts: []toastAct{{label: s.tr.T("hw_disk_btn"), act: func() { s.startHardware(ide.HWDisk1541, "") }, primary: true}}})
	}
}

// ---- the rows of the settings dialog ----

func (s *state) hwPortValue() string {
	if p := s.setd.set.Hardware.TeensyROMPort; p != "" {
		return p
	}
	return s.tr.T("settings_hw_not_set")
}

// hwPortStep chooses the next (dir > 0) or previous detected port; the
// choices are "not set" and the ports found now (a port in the settings that
// is not plugged in stays a choice, so a file entry is not lost).
func (s *state) hwPortStep(dir int) {
	st := &s.setd
	cur := st.set.Hardware.TeensyROMPort
	opts := []string{""}
	seen := false
	for _, p := range s.ctl.SerialPorts() {
		opts = append(opts, p)
		seen = seen || p == cur
	}
	if cur != "" && !seen {
		opts = append(opts, cur)
	}
	i := 0
	for j, o := range opts {
		if o == cur {
			i = j
		}
	}
	next := opts[(i+dir+len(opts))%len(opts)]
	path := s.cfg.SettingsPath()
	s.hwSetting(func(x *settings.Settings) { x.Hardware.TeensyROMPort = next },
		func() error { return settings.SetHardwareString(path, "teensyrom_port", next) })
}

func (s *state) hwStorageValue() string {
	if s.setd.set.Hardware.StorageName() == "usb" {
		return s.tr.T("settings_hw_usb")
	}
	return s.tr.T("settings_hw_sd")
}

func (s *state) hwStorageToggle() {
	next := "usb"
	if s.setd.set.Hardware.StorageName() == "usb" {
		next = "sd"
	}
	path := s.cfg.SettingsPath()
	s.hwSetting(func(x *settings.Settings) { x.Hardware.TeensyROMStorage = next },
		func() error { return settings.SetHardwareString(path, "teensyrom_storage", next) })
}

func (s *state) hwDriveStep(dir int) {
	n := s.setd.set.Hardware.DriveNumber() - 8
	n = (n+dir+4)%4 + 8
	path := s.cfg.SettingsPath()
	s.hwSetting(func(x *settings.Settings) { x.Hardware.Drive = n },
		func() error { return settings.SetHardwareDrive(path, n) })
}

func (s *state) hwFolderValue() string {
	if f := s.setd.set.Hardware.SDFolder; f != "" {
		return f
	}
	return s.tr.T("settings_hw_ask")
}

// hwFolderAct chooses the card folder; Left and Right (clear) forget it.
func (s *state) hwFolderAct(clear bool) {
	if clear {
		s.hwFolderSet("")
		return
	}
	s.ask1(s.dlg.chooseFolder, func(p string) {
		if p != "" {
			s.hwFolderSet(p)
		}
	})
}

func (s *state) hwFolderSet(folder string) {
	if s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.hwSetting(func(x *settings.Settings) { x.Hardware.SDFolder = folder },
		func() error { return settings.SetHardwareString(path, "sd_folder", folder) })
}

// hwSetting changes a hardware value in the dialog's copy and writes it in
// the background.
func (s *state) hwSetting(patch func(*settings.Settings), write func() error) {
	if s.cfg == nil || !s.setd.loaded {
		return
	}
	s.settingsWrite(patch, write)
}

// hwTestFromSettings runs a test and closes nothing: the toast says the result.
func (s *state) hwTestFromSettings(drive bool) {
	if drive {
		s.hwBackground(s.ctl.TestDrive)
		return
	}
	s.hwBackground(s.ctl.TestTeensyROM)
}
