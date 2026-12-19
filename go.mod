module pagezero

go 1.27.4

require (
	gioui.org v0.10.3
	gioui.org/x v0.10.3
	github.com/BurntSushi/toml v1.6.0
	github.com/nicksnyder/go-i18n/v2 v2.7.0
	github.com/yuin/gopher-lua v1.1.1
	golang.org/x/image v0.26.0
	golang.org/x/sys v0.39.0
	golang.org/x/text v0.44.0
)

require (
	gioui.org/shader v1.0.9 // indirect
	git.wow.st/gmp/jni v0.0.0-20210610011705-34026c7e22d0 // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	golang.org/x/exp/shiny v0.0.0-20250408133849-7e4ce0ab07d0 // indirect
	golang.org/x/net v0.48.0 // indirect
)

// Gio v0.10.3 with PageZero's 8 patches (macOS, router, editor label, Wayland drag and drop), listed in third_party/gioui.org/PAGEZERO.md.
replace gioui.org => ./third_party/gioui.org
