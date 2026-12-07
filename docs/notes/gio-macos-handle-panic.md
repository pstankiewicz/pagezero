# Gio (macOS): "misuse of an invalid Handle" when the display link cannot be created

Draft of an upstream bug report for gioui.org. Not filed.

Version: gioui.org v0.10.3, macOS (Apple Silicon).

## Symptom

The process dies at startup, before the first frame, with

    panic: runtime/cgo: misuse of an invalid Handle

and a stack that ends in `gio_onDestroy` called from `CFRelease` in
`(*window).init`:

    runtime/cgo.Handle.Value(0x0?)
    gioui.org/app.windowFor(...)            app/os_macos.go:392
    gioui.org/app.gio_onDestroy(0x0)        app/os_macos.go:996
    gioui.org/app._Cfunc_CFRelease(...)
    gioui.org/app.(*window).init.func3(...) app/os_macos.go:1088
    gioui.org/app.(*window).init(...)       app/os_macos.go:1088
    gioui.org/app.newWindow.func1()         app/os_macos.go:1043
    gioui.org/app.gio_runFunc(...)          app/os_darwin.go:96
    gioui.org/app._Cfunc_gio_main()
    gioui.org/app.osMain()
    gioui.org/app.Main(...)

The stack above was produced by forcing the failure described below (see
"Reproduction"); it was not captured from the original incident.

## Cause

`(*window).init` in `app/os_macos.go` creates the native view first and gives
it its cgo handle last:

    view := C.gio_createView(...)          // GioView.handle == 0
    ...
    dl, err := newDisplayLink(...)         // can fail
    w.displayLink = dl
    if err != nil {
        C.CFRelease(view)                  // dealloc runs now
        return err
    }
    C.gio_viewSetHandle(view, C.uintptr_t(cgo.NewHandle(w)))

`-[GioView dealloc]` (`app/os_macos.m`) calls `gio_onDestroy(self.handle)`
unconditionally. On the error path `handle` is still 0, and
`cgo.Handle(0).Value()` panics in `windowFor`. The error that `init` returns
(`app: failed to create display link`, which would reach the application as
`DestroyEvent{Err: err}`) is never seen.

`newDisplayLink` fails when `CVDisplayLinkCreateWithActiveCGDisplays` fails,
which happens when there is no active display (all displays asleep, lid
closed without an external display, no screen attached). The original
incident was a run of builds and benchmarks started while the machine was
unattended, and every start failed the same way until the machine was used
again; hundreds of later starts on an awake machine did not fail. That
matches this cause, but the display state at the time was not recorded, so
it is an inference.

Related: `gio_createDisplayLink` (`app/os_macos.m`) declares
`CVDisplayLinkRef dl;` without initialising it and returns it even when the
create call failed. If CoreVideo does not clear the out parameter on failure,
`newDisplayLink` sees a garbage non-zero pointer instead of an error.

## Reproduction

Real reproduction needs a machine without an active display. Not done (it
means sleeping the display of the machine in use). The code path was forced
by making `newDisplayLink` report an error: copy gioui.org to a scratch
directory, add `err = errors.New("injected")` after `w.displayLink = dl` in
`init`, build the app with a `replace gioui.org => <copy>` in a throwaway
modfile (`go build -modfile`). The result is the stack above.

## Proposed fix

Either of these, both are small:

1. In `gio_onDestroy`, return when the handle is 0 (the view never got a
   window). In `-[GioView dealloc]`: `if (self.handle != 0) gio_onDestroy(self.handle);`
2. In `init`, set the handle before anything can fail, or on the error path
   release the view with the handle still 0 and have `dealloc` skip it
   (same as 1).

Also initialise `dl` to `NULL` in `gio_createDisplayLink` and return 0 when
`CVDisplayLinkCreateWithActiveCGDisplays` does not return `kCVReturnSuccess`.

## Workaround in PageZero

`ui.WaitForDisplay` (`internal/ui/displaycheck.go`) calls the same
`CVDisplayLinkCreateWithActiveCGDisplays` before the window is created. While
it fails, `cmd/pagezero` prints `pagezero: no active display ...` once to
stderr and probes again every second, then opens the window as soon as the
probe succeeds (a GUI launch while the displays sleep must not exit
silently). It cannot cover a display that goes away between the probe and the
window creation.
