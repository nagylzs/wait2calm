package config

import "testing"

func TestSize(t *testing.T) {
	for text, want := range map[string]Size{
		"0":      0,
		"1000":   1000,
		"1k":     1024,
		"1K":     1024,
		"500M":   500 << 20,
		"2G":     2 << 30,
		"2GB":    2 << 30,
		"2GiB":   2 << 30,
		"2 g":    2 << 30,
		"1.5G":   3 << 29,
		"1T":     1 << 40,
		" 64m ":  64 << 20,
		"512B":   512,
		"0.5K":   512,
		"1.5GiB": 3 << 29,
	} {
		var got Size
		if err := got.UnmarshalFlag(text); err != nil {
			t.Errorf("%q: %v", text, err)
		} else if got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
	for _, bad := range []string{"", "G", "-1G", "2X", "1.2.3M", "abc", "1e30T", "NaN"} {
		var got Size
		if err := got.UnmarshalFlag(bad); err == nil {
			t.Errorf("no error for %q (got %d)", bad, got)
		}
	}
	for size, want := range map[Size]string{
		0:             "0",
		1000:          "1000",
		1024:          "1K",
		500 << 20:     "500M",
		3 << 29:       "1.5G",
		2 << 30:       "2G",
		5701632000:    "5.31G",
		3 << 40:       "3T",
		5000 << 40:    "5000T",
		1023:          "1023",
		(1 << 30) - 1: "1024M",
	} {
		if got := size.String(); got != want {
			t.Errorf("%d: got %q, want %q", size, got, want)
		}
	}
}
