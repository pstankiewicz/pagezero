package guest

import "strings"

// typed is a file name as it is fed to VICE's keyboard buffer: VICE turns
// ASCII lower case into shifted PETSCII letters and upper case into the
// unshifted letters a real keyboard types, which are the letters of the
// names on the disk. (Measured with VICE 3.10; the command word itself is
// matched by the interpreter without regard to case.)
func typed(name string) string { return strings.ToUpper(name) }
