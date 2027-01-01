// Package capacity measures Linux worker resources and bounds advertised offers.
package capacity

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

const Header = "pymgrid-capacity"

type Offer struct {
	Cores int
	Bytes int64
}

func limit(key string, fallback int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive 32-bit integer", key)
	}
	return int(n), nil
}

func Limits() (Offer, error) {
	cores, err := limit("PYMGRID_MAX_CORES", 1)
	if err != nil {
		return Offer{}, err
	}
	mib, err := limit("PYMGRID_MAX_MEMORY_MIB", 512)
	return Offer{cores, int64(mib) << 20}, err
}

func Measure() (Offer, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return Offer{}, err
	}
	return measure(min(runtime.NumCPU(), runtime.GOMAXPROCS(0)), string(data))
}

func measure(cores int, data string) (Offer, error) {
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "MemAvailable:" && f[2] == "kB" {
			n, err := strconv.ParseUint(f[1], 10, 53)
			if err == nil {
				return Offer{cores, int64(n) << 10}, nil
			}
		}
	}
	return Offer{}, fmt.Errorf("cannot read MemAvailable from /proc/meminfo")
}

// Send both measurements and limits so the controller applies the caps.
func (o Offer) Report(l Offer) string {
	return fmt.Sprintf("%d,%d,%d,%d", o.Cores, o.Bytes, l.Cores, l.Bytes)
}

func Parse(values []string) (Offer, error) {
	// Day 6 workers have no report and are ineligible for scheduling.
	if len(values) == 0 {
		return Offer{}, nil
	}
	parts := strings.Split(values[0], ",")
	invalid := fmt.Errorf("invalid capacity report")
	if len(values) != 1 || len(parts) != 4 {
		return Offer{}, invalid
	}
	var n [4]int64
	for i, p := range parts {
		v, err := strconv.ParseInt(p, 10, 32+32*(i%2))
		if err != nil || v < 0 || (i != 1 && v == 0) {
			return Offer{}, invalid
		}
		n[i] = v
	}
	return Offer{int(min(n[0], n[2])), min(n[1], n[3])}, nil
}
