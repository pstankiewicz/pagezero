package procstat

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"time"
)

// maxRollupBytes bounds the read of smaps_rollup (normally under 1 KB).
const maxRollupBytes = 16 << 10

func sample() (Stats, error) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return Stats{}, err
	}
	mem, err := privateMemory("/proc/self/smaps_rollup")
	if err != nil {
		return Stats{}, err
	}
	return Stats{
		CPU:    time.Duration(ru.Utime.Nano() + ru.Stime.Nano()),
		Memory: mem,
	}, nil
}

// privateMemory sums Private_Clean and Private_Dirty of a smaps_rollup file.
func privateMemory(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRollupBytes))
	if err != nil {
		return 0, err
	}
	return parseRollup(data)
}

func parseRollup(data []byte) (int64, error) {
	var total int64
	found := 0
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		fields := bytes.Fields(sc.Bytes())
		if len(fields) != 3 || string(fields[2]) != "kB" {
			continue
		}
		switch string(fields[0]) {
		case "Private_Clean:", "Private_Dirty:":
			kb, err := strconv.ParseInt(string(fields[1]), 10, 64)
			if err != nil || kb < 0 {
				return 0, fmt.Errorf("procstat: bad smaps_rollup value %q", fields[1])
			}
			total += kb * 1024
			found++
		}
	}
	if found != 2 {
		return 0, fmt.Errorf("procstat: smaps_rollup without Private_Clean/Private_Dirty")
	}
	return total, sc.Err()
}
