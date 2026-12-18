package pressure

import (
	"math"
	"testing"
	"time"
)

func TestSlide(t *testing.T) {
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	stall := func(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }
	near := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

	s := Slide{Length: time.Second}
	if got := s.Percent(); got != 0 {
		t.Errorf("no reading: got %v, want 0", got)
	}
	s.Add(at(0), stall(100))
	if got := s.Percent(); got != 0 {
		t.Errorf("one reading: got %v, want 0", got)
	}
	// Until the window is full, it is the pressure since the first reading: 250 ms of 500 ms
	s.Add(at(500), stall(350))
	if got := s.Percent(); !near(got, 50) {
		t.Errorf("half window: got %v, want 50", got)
	}
	// A full window: 400 ms of 1000 ms, the same as the measurement of that window gives
	s.Add(at(1000), stall(500))
	if got, want := s.Percent(), Percent(stall(100), stall(500), time.Second); !near(got, want) || !near(got, 40) {
		t.Errorf("full window: got %v, want %v", got, want)
	}
	// The window slides: from the reading at 500 ms (350 ms) to the one at 1500 ms (500 ms), 150 ms of 1000 ms
	s.Add(at(1500), stall(500))
	if got := s.Percent(); !near(got, 15) {
		t.Errorf("slid window: got %v, want 15", got)
	}
	// After a pause the newest reading that is old enough is the start, not an older one
	s.Add(at(5000), stall(500))
	if got := s.Percent(); !near(got, 0) {
		t.Errorf("after a pause: got %v, want 0", got)
	}
	if len(s.readings) != 2 {
		t.Errorf("%d readings kept, want 2", len(s.readings))
	}
}
