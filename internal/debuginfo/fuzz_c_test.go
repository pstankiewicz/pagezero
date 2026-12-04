package debuginfo

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/debuginfo/elftest"
)

func FuzzOscar64Debug(f *testing.F) {
	if data, err := os.ReadFile(filepath.Join("testdata", "oscar64", "hello.dbj")); err == nil {
		f.Add(data)
	}
	f.Add([]byte(`{"functions": [{"name": "a", "start": 1, "end": 9, "lines": [{"start": 1, "end": 5, "source": "C:\x\a.c", "line": 3}]}]}`))
	fuzzFormat(f, Oscar64Debug)
}

func FuzzELFDwarf(f *testing.F) {
	f.Add(elftest.File("/proj", true))
	f.Add(elftest.File("/proj", false))
	fuzzFormat(f, ELFDwarf)
}
