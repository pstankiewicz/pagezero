package settings

import (
	"os"
	"time"
)

// Injectable for tests.
var (
	renameFile  = os.Rename
	renameBusyF = renameBusy
	renameWait  = 20 * time.Millisecond
)

// renameRetry renames from onto to. On Windows another program (antivirus, a
// sync client, an editor) can hold the target for a moment; only then the
// rename is tried again, 3 times in all with a short wait between.
func renameRetry(from, to string) error {
	var err error
	for try := 0; try < 3; try++ {
		if try > 0 {
			time.Sleep(renameWait)
		}
		if err = renameFile(from, to); err == nil || !renameBusyF(err) {
			return err
		}
	}
	return err
}
