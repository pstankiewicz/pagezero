//go:build !windows && !(darwin && cgo)

package secret

// osStore: there is no credential store PageZero can use here. Linux has the
// Secret Service over D-Bus, which needs a D-Bus client; PageZero does not
// carry one, so the password stays in the settings file there.
type osStore = unsupported
