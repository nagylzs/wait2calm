// Package pressure reads the pressure stall information (PSI) of the Linux kernel: how much of the time some
// tasks were stalled, waiting for a resource (cpu, io or memory). See
// https://docs.kernel.org/accounting/psi.html
package pressure

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Dir is where the kernel publishes the pressure files
const Dir = "/proc/pressure"

// Resources are the resources that have a pressure file
var Resources = []string{"cpu", "io", "memory"}

// ParseTotal returns the total stall time of the "some" line of a pressure file. The line looks like this:
//
//	some avg10=0.00 avg60=0.00 avg300=0.00 total=70297108
//
// The total is in microseconds, and it only grows.
func ParseTotal(content string) (time.Duration, error) {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "some" {
			continue
		}
		for _, field := range fields[1:] {
			if value, ok := strings.CutPrefix(field, "total="); ok {
				us, err := strconv.ParseUint(value, 10, 64)
				if err != nil {
					return 0, fmt.Errorf("invalid total %q: %v", value, err)
				}
				return time.Duration(us) * time.Microsecond, nil
			}
		}
		return 0, fmt.Errorf("no total= in the line %q", line)
	}
	return 0, fmt.Errorf("no \"some\" line")
}

// Total reads the total stall time of a resource ("cpu", "io" or "memory") from dir (use Dir). It fails when
// the kernel has no pressure stall information: the file is missing (old kernel, not Linux), or reading it
// gives "operation not supported" (PSI is compiled in but disabled, see the psi=1 kernel parameter).
func Total(dir string, resource string) (time.Duration, error) {
	path := filepath.Join(dir, resource)
	content, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	total, err := ParseTotal(string(content))
	if err != nil {
		return 0, fmt.Errorf("%s: %v", path, err)
	}
	return total, nil
}

// Percent tells how many percent of the elapsed time was stall time, given the total at the start and at the
// end of the window
func Percent(before time.Duration, after time.Duration, elapsed time.Duration) float64 {
	if elapsed <= 0 || after <= before {
		return 0
	}
	return 100 * float64(after-before) / float64(elapsed)
}
