package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"pagezero/internal/build"
	"pagezero/internal/opencbm"
	"pagezero/internal/sdcopy"
	"pagezero/internal/settings"
	"pagezero/internal/teensyrom"
)

// Real hardware besides the Ultimate (docs/hardware.md): a TeensyROM on a
// serial port, a folder on a mounted card, a 1541 on an OpenCBM adapter. The
// build runs as for Build and Run; this file does what comes after. This
// package has no user-visible text: the UI turns HWStatus into messages.

// HWKind says which hardware a job or an answer is about.
type HWKind string

const (
	HWTeensyROM HWKind = "teensyrom"
	HWSDCard    HWKind = "sdcard"
	HWDisk1541  HWKind = "disk1541"
)

// HWStage is how far a hardware action got.
type HWStage int

const (
	HWTesting     HWStage = iota + 1 // checking the connection
	HWTestOK                         // the device answered (Version, Detail)
	HWSending                        // copying (Done of Total)
	HWDone                           // finished (Path, Replaced)
	HWFailed                         // Err says why
	HWNotSet                         // a setting is missing (NotSet says which)
	HWWrongKind                      // the build output is not what the hardware takes (Detail is its extension)
	HWAskReplace                     // the file is on the card; ask before replacing (Path, Source, Folder)
	HWConfirmDisk                    // ask before overwriting the disk in the drive (Path is the image, Drive)
	HWInterrupted                    // a disk write was stopped half way: the disk may be incomplete (Drive, Path)
)

// What a HWNotSet refers to.
const (
	HWSetPort   = "port"   // hardware.teensyrom_port
	HWSetFolder = "folder" // no card folder chosen
	HWSetTool   = "tool"   // d64copy was not found
)

// HWStatus is the answer of a hardware action (Status.HW, Kind KindHardware).
type HWStatus struct {
	Kind        HWKind
	Stage       HWStage
	NotSet      string
	Err         error
	Detail      string
	Version     string
	Path        string // the file on the card or in the cartridge, or the image
	Source      string // the build output
	Folder      string
	Drive       int
	Done, Total int
	Replaced    bool
	Warnings    int
}

// HardwareDeps are the calls to the hardware; nil fields mean the real ones.
type HardwareDeps struct {
	TeensyVersion func(ctx context.Context, port string) (teensyrom.Info, error)
	TeensySend    func(ctx context.Context, port string, req teensyrom.SendRequest, p teensyrom.Progress) error
	DiskDetect    func(ctx context.Context, t opencbm.Tools, drive int) (opencbm.Drive, error)
	DiskWrite     func(ctx context.Context, t opencbm.Tools, image string, drive int, on func(opencbm.Progress)) (opencbm.Result, error)
	Ports         func() []string
}

func realTeensyVersion(ctx context.Context, port string) (teensyrom.Info, error) {
	p, err := teensyrom.Open(port)
	if err != nil {
		return teensyrom.Info{}, err
	}
	defer p.Close()
	return teensyrom.New(p, teensyrom.Config{}).Version(ctx)
}

func realTeensySend(ctx context.Context, port string, req teensyrom.SendRequest, pr teensyrom.Progress) error {
	p, err := teensyrom.Open(port)
	if err != nil {
		return err
	}
	defer p.Close()
	return teensyrom.New(p, teensyrom.Config{}).Send(ctx, req, pr)
}

// SerialPorts lists the serial ports that may hold a TeensyROM.
func (c *Controller) SerialPorts() []string {
	if f := c.deps.Hardware.Ports; f != nil {
		return f()
	}
	return teensyrom.ListPorts()
}

// OutputKind is the lower case extension of a build output (".prg").
func OutputKind(output string) string { return strings.ToLower(filepath.Ext(output)) }

// hardwareRefused answers a job at once when the project is for another
// machine than a C64 and the hardware is C64 only; nil means go on.
func (c *Controller) hardwareRefused(job Job) func(*Status) {
	if job.Hardware == HWSDCard || job.Project == nil || job.Project.IsC64() {
		return nil
	}
	name := job.Project.Machine
	if m, ok := job.Project.MachineProfile(); ok {
		name = m.ShortName
	}
	return func(st *Status) { st.Kind = KindC64Only; st.C64Only = C64OnlyHardware; st.MachineName = name }
}

func hw(f func(*HWStatus)) func(*Status) {
	return func(st *Status) {
		st.Kind = KindHardware
		st.HW = HWStatus{}
		f(&st.HW)
	}
}

// sendHardware does the step after a successful build.
func (c *Controller) sendHardware(ctx context.Context, set settings.Settings, job Job, res *build.Result) func(*Status) {
	kind := OutputKind(res.Output)
	wrong := func() func(*Status) {
		return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Detail, h.Source = job.Hardware, HWWrongKind, kind, res.Output })
	}
	switch job.Hardware {
	case HWTeensyROM:
		if kind != ".prg" {
			return wrong()
		}
		if set.Hardware.TeensyROMPort == "" {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.NotSet = HWTeensyROM, HWNotSet, HWSetPort })
		}
		return c.teensySend(ctx, set, res.Output)
	case HWSDCard:
		if sdcopy.Kind(res.Output) == "" {
			return wrong()
		}
		if job.HWFolder == "" {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.NotSet = HWSDCard, HWNotSet, HWSetFolder })
		}
		return c.copyToCard(res.Output, job.HWFolder, false)
	case HWDisk1541:
		if kind != ".d64" {
			return wrong()
		}
		tools, ok := openCBMTools(set)
		if !ok {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.NotSet = HWDisk1541, HWNotSet, HWSetTool })
		}
		_ = tools
		if err := opencbm.CheckImage(res.Output); err != nil {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err, h.Source = HWDisk1541, HWFailed, err, res.Output })
		}
		return hw(func(h *HWStatus) {
			h.Kind, h.Stage, h.Path, h.Source, h.Drive = HWDisk1541, HWConfirmDisk, res.Output, res.Output, set.Hardware.DriveNumber()
		})
	}
	return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err = job.Hardware, HWFailed, errors.New("unknown hardware") })
}

// openCBMTools finds d64copy (needed) and cbmctrl (optional) from the
// settings or PATH.
func openCBMTools(set settings.Settings) (opencbm.Tools, bool) {
	var t opencbm.Tools
	p, err := settings.Resolve(set.Tools.D64Copy, "d64copy")
	if err != nil {
		return t, false
	}
	t.D64Copy = p
	if q, err := settings.Resolve(set.Tools.CbmCtrl, "cbmctrl"); err == nil {
		t.CbmCtrl = q
	}
	return t, true
}

// HasOpenCBM tells whether d64copy can be found (for the disabled reason of
// the commands); it looks at the file system, so callers cache it.
func HasOpenCBM(set settings.Settings) bool {
	_, ok := openCBMTools(set)
	return ok
}

func (c *Controller) teensySend(ctx context.Context, set settings.Settings, output string) func(*Status) {
	port := set.Hardware.TeensyROMPort
	data, err := readCapped(output, teensyrom.MaxFileSize)
	if err == nil {
		var remote string
		if remote, err = teensyrom.RemotePath(output); err == nil {
			storage := teensyrom.StorageSD
			if set.Hardware.StorageName() == "usb" {
				storage = teensyrom.StorageUSB
			}
			send := c.deps.Hardware.TeensySend
			if send == nil {
				send = realTeensySend
			}
			c.publish(hw(func(h *HWStatus) {
				h.Kind, h.Stage, h.Total, h.Path, h.Detail = HWTeensyROM, HWSending, len(data), remote, port
			}), false)
			err = send(ctx, port, teensyrom.SendRequest{Storage: storage, Path: remote, Data: data}, func(done, total int) {
				c.publish(hw(func(h *HWStatus) {
					h.Kind, h.Stage, h.Done, h.Total, h.Path, h.Detail = HWTeensyROM, HWSending, done, total, remote, port
				}), false)
			})
			if ctx.Err() != nil {
				return func(st *Status) { st.Kind = KindCancelled }
			}
			if err == nil {
				return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Path, h.Detail = HWTeensyROM, HWDone, remote, port })
			}
		}
	}
	return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err, h.Detail = HWTeensyROM, HWFailed, err, port })
}

// copyToCard copies the file into the folder; an existing file asks first
// (HWAskReplace) unless overwrite is true.
func (c *Controller) copyToCard(src, folder string, overwrite bool) func(*Status) {
	r, err := sdcopy.Copy(src, folder, overwrite)
	var ee *sdcopy.ExistsError
	switch {
	case errors.As(err, &ee):
		return hw(func(h *HWStatus) {
			h.Kind, h.Stage, h.Path, h.Source, h.Folder = HWSDCard, HWAskReplace, ee.Path, src, folder
		})
	case err != nil:
		return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err, h.Folder = HWSDCard, HWFailed, err, folder })
	}
	return hw(func(h *HWStatus) {
		h.Kind, h.Stage, h.Path, h.Folder, h.Replaced, h.Source = HWSDCard, HWDone, r.Path, folder, r.Replaced, src
	})
}

// background runs fn as the one job: Busy until it ends, Stop cancels it.
func (c *Controller) background(start func(*Status), fn func(ctx context.Context) func(*Status)) error {
	c.mu.Lock()
	if c.busy || c.shut {
		c.mu.Unlock()
		return ErrBusy
	}
	c.busy = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.mu.Unlock()
	c.publish(start, false)
	go func() {
		var final func(*Status)
		func() {
			defer func() {
				if r := recover(); r != nil {
					final = func(st *Status) { st.Kind = KindError; st.Err = fmt.Errorf("internal error: %v", r) }
				}
			}()
			final = fn(ctx)
		}()
		cancel()
		c.publish(final, true)
	}()
	return nil
}

// CopyToCard copies a built file to the card folder after the user said yes
// to replacing the file there (HWAskReplace). It returns ErrBusy while a job
// runs.
func (c *Controller) CopyToCard(src, folder string, overwrite bool) error {
	return c.background(hw(func(h *HWStatus) { h.Kind, h.Stage, h.Folder = HWSDCard, HWSending, folder }),
		func(context.Context) func(*Status) { return c.copyToCard(src, folder, overwrite) })
}

// WriteDisk writes the image to the 1541 after the user confirmed
// (HWConfirmDisk). Stop cancels it.
func (c *Controller) WriteDisk(image string) error {
	return c.background(hw(func(h *HWStatus) { h.Kind, h.Stage, h.Path = HWDisk1541, HWSending, image }), func(ctx context.Context) func(*Status) {
		set, err := c.deps.LoadSettings()
		if err != nil {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err = HWDisk1541, HWFailed, err })
		}
		drive := set.Hardware.DriveNumber()
		failed := func(err error) func(*Status) {
			if ctx.Err() != nil {
				return func(st *Status) { st.Kind = KindCancelled }
			}
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err, h.Drive, h.Path = HWDisk1541, HWFailed, err, drive, image })
		}
		tools, ok := openCBMTools(set)
		if !ok {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.NotSet = HWDisk1541, HWNotSet, HWSetTool })
		}
		if tools.CbmCtrl != "" {
			detect := c.deps.Hardware.DiskDetect
			if detect == nil {
				detect = opencbm.Detect
			}
			if _, err := detect(ctx, tools, drive); err != nil {
				return failed(err)
			}
		}
		write := c.deps.Hardware.DiskWrite
		if write == nil {
			write = opencbm.Write
		}
		r, err := write(ctx, tools, image, drive, func(p opencbm.Progress) {
			c.publish(hw(func(h *HWStatus) {
				h.Kind, h.Stage, h.Done, h.Total, h.Drive, h.Path = HWDisk1541, HWSending, p.Done, p.Total, drive, image
			}), false)
		})
		if err != nil {
			if ctx.Err() != nil {
				// d64copy was cut off in the middle of the write.
				return hw(func(h *HWStatus) {
					h.Kind, h.Stage, h.Drive, h.Path = HWDisk1541, HWInterrupted, drive, image
				})
			}
			return failed(err)
		}
		return hw(func(h *HWStatus) {
			h.Kind, h.Stage, h.Drive, h.Path, h.Done, h.Total, h.Warnings = HWDisk1541, HWDone, drive, image, r.Blocks, r.Blocks, len(r.Warnings)
		})
	})
}

// TestTeensyROM checks the connection to the cartridge on the port of the
// settings.
func (c *Controller) TestTeensyROM() error {
	return c.background(hw(func(h *HWStatus) { h.Kind, h.Stage = HWTeensyROM, HWTesting }), func(ctx context.Context) func(*Status) {
		set, err := c.deps.LoadSettings()
		if err != nil {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err = HWTeensyROM, HWFailed, err })
		}
		port := set.Hardware.TeensyROMPort
		if port == "" {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.NotSet = HWTeensyROM, HWNotSet, HWSetPort })
		}
		ver := c.deps.Hardware.TeensyVersion
		if ver == nil {
			ver = realTeensyVersion
		}
		info, err := ver(ctx, port)
		if ctx.Err() != nil {
			return func(st *Status) { st.Kind = KindCancelled }
		}
		if err == nil && info.Minimal {
			err = teensyrom.ErrMinimal
		}
		if err != nil {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err, h.Detail = HWTeensyROM, HWFailed, err, port })
		}
		return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Version, h.Detail = HWTeensyROM, HWTestOK, info.Version, port })
	})
}

// TestDrive looks for the 1541 on the OpenCBM adapter with cbmctrl.
func (c *Controller) TestDrive() error {
	return c.background(hw(func(h *HWStatus) { h.Kind, h.Stage = HWDisk1541, HWTesting }), func(ctx context.Context) func(*Status) {
		set, err := c.deps.LoadSettings()
		if err != nil {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err = HWDisk1541, HWFailed, err })
		}
		tools, ok := openCBMTools(set)
		if !ok || tools.CbmCtrl == "" {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.NotSet = HWDisk1541, HWNotSet, HWSetTool })
		}
		drive := set.Hardware.DriveNumber()
		detect := c.deps.Hardware.DiskDetect
		if detect == nil {
			detect = opencbm.Detect
		}
		d, err := detect(ctx, tools, drive)
		if ctx.Err() != nil {
			return func(st *Status) { st.Kind = KindCancelled }
		}
		if err != nil {
			return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Err, h.Drive = HWDisk1541, HWFailed, err, drive })
		}
		return hw(func(h *HWStatus) { h.Kind, h.Stage, h.Version, h.Drive = HWDisk1541, HWTestOK, d.Type, drive })
	})
}
