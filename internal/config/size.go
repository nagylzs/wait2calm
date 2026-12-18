package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Size is an amount of memory in bytes. On the command line it is a number of bytes, or a number with a K, M, G
// or T suffix (1K = 1024 bytes): 500M, 1.5G. KB, KiB and the like mean the same.
type Size uint64

var sizeUnits = []string{"", "K", "M", "G", "T"}

// UnmarshalFlag parses the value of a command line option
func (s *Size) UnmarshalFlag(value string) error {
	text := strings.ToUpper(strings.TrimSpace(value))
	text = strings.TrimSuffix(strings.TrimSuffix(text, "B"), "I")
	multiplier := 1.0
	for i, unit := range sizeUnits[1:] {
		if rest, ok := strings.CutSuffix(text, unit); ok {
			text = strings.TrimSpace(rest)
			multiplier = math.Pow(1024, float64(i+1))
			break
		}
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(number) || number < 0 || number*multiplier >= math.MaxUint64 {
		return fmt.Errorf("invalid size %q, give a number of bytes, or use a K, M, G or T suffix, like 500M or 2G", value)
	}
	*s = Size(number * multiplier)
	return nil
}

// String prints the size with the biggest suffix that leaves it at least 1, with at most two decimals: 2G,
// 1.5G, 512M
func (s Size) String() string {
	value := float64(s)
	unit := 0
	for value >= 1024 && unit < len(sizeUnits)-1 {
		value /= 1024
		unit++
	}
	return strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64) + sizeUnits[unit]
}
