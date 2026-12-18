package pressure

import "time"

// reading is the total stall time at a moment
type reading struct {
	at    time.Time
	total time.Duration
}

// Slide tells the pressure over the last Length of time, from readings of the total stall time taken more often
// than that. It is for showing the pressure between two measurements: at the end of a measurement window it
// gives the value the measurement gives.
type Slide struct {
	Length   time.Duration
	readings []reading
}

// Add takes a reading. The readings must come in the order of time.
func (s *Slide) Add(at time.Time, total time.Duration) {
	s.readings = append(s.readings, reading{at, total})
	// Keep one reading that is at least Length old: the pressure is counted from that one
	first := 0
	for first+1 < len(s.readings) && at.Sub(s.readings[first+1].at) >= s.Length {
		first++
	}
	s.readings = s.readings[first:]
}

// Percent tells how many percent of the time between the oldest and the newest reading was stall time. Until
// Length has passed since the first reading, this is the pressure since the first reading.
func (s *Slide) Percent() float64 {
	if len(s.readings) < 2 {
		return 0
	}
	first, last := s.readings[0], s.readings[len(s.readings)-1]
	return Percent(first.total, last.total, last.at.Sub(first.at))
}
