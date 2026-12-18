// Package panel shows what wait2calm is doing on a terminal: a few rows at the bottom of the output, with the
// measured values, their limits and the waits, repainted ten times a second.
//
// The program fills a Model (what to show), the Panel paints it. Every method works on a nil Model and on a nil
// Panel and does nothing there, so the program does not have to ask if there is a terminal.
package panel

import (
	"sync"
	"time"
)

// Level tells how a measured value stands against its limits
type Level int

const (
	// Good: the value lets the caller start
	Good Level = iota
	// Warn: the value is low enough, but it is not enough to start yet
	Warn
	// Bad: the value is too high
	Bad
)

// Step is one of the waits of the program. Each has a row in the panel.
type Step int

const (
	// Before is the random wait before the first measurement
	Before Step = iota
	// Gap is the wait for the other instances (--min-gap)
	Gap
	// Check is the wait until the next measurement
	Check
	// After is the random wait after the host calmed down
	After
)

// Outcome is how the program ended
type Outcome int

const (
	// Running: it has not ended yet
	Running Outcome = iota
	// Calm: the host calmed down
	Calm
	// TimedOut: --do-not-wait-after has passed, and it is a failure
	TimedOut
	// TimedOutOK: --do-not-wait-after has passed, and the caller goes on (--success-on-timeout)
	TimedOutOK
	// Interrupted: a signal stopped it
	Interrupted
	// Failed: it ended with an error
	Failed
)

// Gauge describes a measured value that has a row in the panel
type Gauge struct {
	// Label is the name of the value, it also identifies the gauge
	Label string
	// Format prints a value
	Format func(value float64) string
	// Marks are the limits drawn on the bar. The bar is twice as long as the highest of them.
	Marks []float64
	// Judge tells how the value stands, and how to say it after the value (like "≤ 20%")
	Judge func(value float64) (Level, string)
}

type stepState int

const (
	pending stepState = iota
	active
	done
)

// historyLen is the number of past values kept for the sparkline of a gauge
const historyLen = 64

// row is a row of the panel: a step or a gauge
type row struct {
	label string

	// A step
	isStep  bool
	step    Step
	state   stepState
	since   time.Time     // when it became active for the first time
	start   time.Time     // the start of the wait shown now
	length  time.Duration // the length of the wait shown now, zero when it is not known
	took    time.Duration // how long it was active, when it is done
	waiting string        // what a step that has not started says
	note    string        // what an active or a finished step, or a gauge says

	// A gauge
	gauge   Gauge
	has     bool
	value   float64
	shown   float64 // the value the bar shows, it follows the value smoothly (set by the panel)
	history []float64
}

// Model is what the panel shows. It is safe to use from several goroutines.
type Model struct {
	mu      sync.Mutex
	started time.Time
	timeout time.Duration
	phase   string
	rows    []*row
	outcome Outcome
	ended   time.Time
}

// NewModel makes an empty model. The program started at started, and it gives up after timeout (zero: never).
func NewModel(started time.Time, timeout time.Duration) *Model {
	return &Model{started: started, timeout: timeout, phase: "starting"}
}

// AddStep adds the row of a step. The rows are shown in the order they are added. A step that has not started
// shows waiting after its bar.
func (m *Model) AddStep(step Step, label string, waiting string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, &row{isStep: true, step: step, label: label, waiting: waiting})
}

// AddGauge adds the row of a measured value
func (m *Model) AddGauge(g Gauge) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, &row{label: g.Label, gauge: g})
}

func (m *Model) stepRow(step Step) *row {
	for _, r := range m.rows {
		if r.isStep && r.step == step {
			return r
		}
	}
	return nil
}

func (m *Model) gaugeRow(label string) *row {
	for _, r := range m.rows {
		if !r.isStep && r.label == label {
			return r
		}
	}
	return nil
}

// Begin starts a wait of a step: phase goes to the header of the panel, length is how long the wait takes (zero
// when nobody knows), note is shown after the bar. A step may have several waits one after the other.
func (m *Model) Begin(step Step, phase string, length time.Duration, note string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.phase = phase
	r := m.stepRow(step)
	if r == nil {
		return
	}
	now := time.Now()
	if r.state != active {
		r.since = now
	}
	r.state = active
	r.start = now
	r.length = length
	r.note = note
}

// End finishes a step. The row shows note, or the time the step took when note is empty.
func (m *Model) End(step Step, note string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.stepRow(step)
	if r == nil {
		return
	}
	if r.state == active {
		r.took = time.Since(r.since)
	}
	r.state = done
	r.note = note
}

// Set gives the current value of a gauge
func (m *Model) Set(label string, value float64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.gaugeRow(label); r != nil {
		r.value = value
		r.has = true
	}
}

// Note gives the text shown after the value of a gauge
func (m *Model) Note(label string, note string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.gaugeRow(label); r != nil {
		r.note = note
	}
}

// Point adds a value to the history (the sparkline) of a gauge
func (m *Model) Point(label string, value float64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.gaugeRow(label); r != nil {
		r.history = append(r.history, value)
		if len(r.history) > historyLen {
			r.history = r.history[len(r.history)-historyLen:]
		}
	}
}

// Finish tells how the program ended. Only the first call counts.
func (m *Model) Finish(outcome Outcome) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.outcome == Running {
		m.outcome = outcome
		m.ended = time.Now()
	}
}

// frame is a copy of the model at a moment, this is what gets painted
type frame struct {
	now     time.Time
	started time.Time
	timeout time.Duration
	phase   string
	rows    []row
	outcome Outcome
	tick    int // the number of the frame, it drives the animations
}

// frame copies the model
func (m *Model) frame(now time.Time) frame {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := frame{now: now, started: m.started, timeout: m.timeout, phase: m.phase, outcome: m.outcome}
	if m.outcome != Running {
		f.now = m.ended
	}
	f.rows = make([]row, len(m.rows))
	for i, r := range m.rows {
		f.rows[i] = *r
		f.rows[i].shown = r.value
		f.rows[i].history = append([]float64(nil), r.history...)
	}
	return f
}
