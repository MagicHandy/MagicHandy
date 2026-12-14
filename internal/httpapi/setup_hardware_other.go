//go:build !windows

package httpapi

import (
	"os"
	"strconv"
	"strings"
)

func detectSystemRAMMiB() int {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		kb, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return 0
		}
		return int(kb / 1024) //nolint:gosec // system RAM in MiB fits safely in int.
	}
	return 0
}

func detectVulkanLoader() bool {
	return false
}
