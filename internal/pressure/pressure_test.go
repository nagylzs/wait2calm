package pressure

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const sample = `some avg10=1.50 avg60=0.20 avg300=0.00 total=70297108
full avg10=0.00 avg60=0.00 avg300=0.00 total=12
`

func TestParseTotal(t *testing.T) {
	got, err := ParseTotal(sample, Some)
	if err != nil {
		t.Fatal(err)
	}
	if want := 70297108 * time.Microsecond; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	got, err = ParseTotal(sample, Full)
	if err != nil {
		t.Fatal(err)
	}
	if want := 12 * time.Microsecond; got != want {
		t.Errorf("full: got %v, want %v", got, want)
	}
	for _, bad := range []string{"", "full avg10=0.00 total=1\n", "some avg10=0.00\n", "some total=abc\n"} {
		if _, err := ParseTotal(bad, Some); err == nil {
			t.Errorf("no error for %q", bad)
		}
	}
	// Old kernels have no "full" line for the cpu
	if _, err := ParseTotal("some avg10=0.00 total=1\n", Full); err == nil {
		t.Error("no error for a missing full line")
	}
}

func TestTotal(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cpu"), []byte(sample), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := Total(dir, "cpu", Some)
	if err != nil {
		t.Fatal(err)
	}
	if want := 70297108 * time.Microsecond; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := Total(dir, "io", Some); err == nil {
		t.Error("no error for a missing file")
	}
}

func TestPercent(t *testing.T) {
	cases := []struct {
		before, after, elapsed time.Duration
		want                   float64
	}{
		{0, 500 * time.Millisecond, 5 * time.Second, 10},
		{time.Second, time.Second, 5 * time.Second, 0},
		{2 * time.Second, time.Second, 5 * time.Second, 0}, // the counter never goes back, but do not go negative
		{0, time.Second, 0, 0},
		{0, 5 * time.Second, 5 * time.Second, 100},
	}
	for _, c := range cases {
		if got := Percent(c.before, c.after, c.elapsed); got != c.want {
			t.Errorf("Percent(%v, %v, %v) = %v, want %v", c.before, c.after, c.elapsed, got, c.want)
		}
	}
}
