package panel

import (
	"fmt"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestShort(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Second:                       "0.0s",
		0:                                  "0.0s",
		1234 * time.Millisecond:            "1.2s",
		9990 * time.Millisecond:            "9.9s",
		10 * time.Second:                   "10s",
		59900 * time.Millisecond:           "59s",
		time.Minute:                        "1m",
		65 * time.Second:                   "1m05s",
		15 * time.Minute:                   "15m",
		time.Hour:                          "1h",
		2*time.Hour + 30*time.Minute + 1e9: "2h30m",
	} {
		if got := Short(d); got != want {
			t.Errorf("Short(%v) = %q, want %q", d, got, want)
		}
	}
}

// percentGauge is a gauge like the one of a pressure, with one limit
func percentGauge(label string, limit float64) Gauge {
	return Gauge{
		Label:  label,
		Format: func(v float64) string { return fmt.Sprintf("%.1f%%", v) },
		Marks:  []float64{limit},
		Judge: func(v float64) (Level, string) {
			if v > limit {
				return Bad, fmt.Sprintf("> %g%%", limit)
			}
			return Good, fmt.Sprintf("≤ %g%%", limit)
		},
	}
}

// testModel is a model in the middle of a measurement, 42 seconds after the start
func testModel(now time.Time) *Model {
	m := NewModel(now.Add(-42*time.Second), 15*time.Minute)
	m.AddStep(Before, "wait before", "up to 10s")
	m.AddGauge(percentGauge("cpu", 20))
	m.AddGauge(percentGauge("io", 20))
	m.AddStep(Check, "next check", "")
	m.AddStep(After, "wait after", "up to 10s")
	m.Begin(Before, "random wait", time.Second, "")
	m.End(Before, "")
	m.Set("cpu", 30)
	for _, v := range []float64{0, 10, 30, 80} {
		m.Point("cpu", v)
	}
	m.Begin(Check, "measuring pressure", 5*time.Second, "next in")
	return m
}

// render paints the frame, and returns the rows of the screen as text
func render(f frame, width, height int, final bool) []string {
	scr := uv.NewScreenBuffer(width, height)
	if final {
		f.drawSummary(scr)
	} else {
		f.draw(scr)
	}
	rows := make([]string, height)
	for y := range rows {
		var sb strings.Builder
		for x := 0; x < width; x++ {
			if c := scr.CellAt(x, y); c != nil && c.Content != "" {
				sb.WriteString(c.Content)
			} else {
				sb.WriteByte(' ')
			}
		}
		rows[y] = strings.TrimRight(sb.String(), " ")
	}
	return rows
}

func TestDraw(t *testing.T) {
	now := time.Now()
	f := testModel(now).frame(now)
	if got, want := f.height(), 7; got != want {
		t.Fatalf("height %d, want %d", got, want)
	}
	rows := render(f, 100, f.height(), false)
	for i, want := range []string{
		"── wait2calm ── measuring pressure ",
		" ✓ wait before  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  ",
		// 30% on a bar that ends at 40% (twice the limit): 24 of 32 cells, the limit is the line in the middle
		" ● cpu          ████████████████│███████░░░░░░░░  30.0% > 20%           ▁▃▇█",
		" ○ io           ░░░░░░░░░░░░░░░░│░░░░░░░░░░░░░░░  no value yet",
		" ⠋ next check   ────────────────────────────────  next in 5.0s",
		" · wait after   ────────────────────────────────  up to 10s",
		" · timeout      ━───────────────────────────────  42s of 15m",
	} {
		if !strings.HasPrefix(rows[i], want) {
			t.Errorf("row %d:\n got %q\nwant %q", i, rows[i], want)
		}
	}
	if want := " 42s ──"; !strings.HasSuffix(rows[0], want) {
		t.Errorf("the header %q does not end with %q", rows[0], want)
	}
	// The last column of the terminal stays empty
	for i, row := range rows {
		if n := len([]rune(row)); n > 99 {
			t.Errorf("row %d is %d columns wide", i, n)
		}
	}
}

func TestDrawSmall(t *testing.T) {
	now := time.Now()
	f := testModel(now).frame(now)
	// Too low for every row: the steps that are not active are left out first
	rows := render(f, 100, 5, false)
	for i, want := range []string{"── wait2calm", " ● cpu", " ○ io", " ⠋ next check", " · timeout"} {
		if !strings.HasPrefix(rows[i], want) {
			t.Errorf("row %d: got %q, want it to start with %q", i, rows[i], want)
		}
	}
	// Too narrow for the phase: it is cut before the time
	rows = render(f, 34, 7, false)
	if want := "── wait2calm ── measurin── 42s ──"; rows[0] != want {
		t.Errorf("narrow header: got %q, want %q", rows[0], want)
	}
	// Nothing may panic at any size
	for w := 0; w < 60; w++ {
		for h := 0; h < 9; h++ {
			render(f, w, h, false)
			render(f, w, h, true)
		}
	}
}

func TestSummary(t *testing.T) {
	now := time.Now()
	m := testModel(now)
	m.Set("cpu", 12.5)
	m.Finish(Calm)
	m.Finish(TimedOut) // only the first one counts
	f := m.frame(now.Add(time.Hour))
	rows := render(f, 100, 1, true)
	if want := "✓ wait2calm calm after 42s  cpu 12.5% ≤ 20%"; rows[0] != want {
		t.Errorf("got %q, want %q", rows[0], want)
	}
}

func TestNil(t *testing.T) {
	// The program calls these without asking if there is a panel
	var m *Model
	m.AddStep(Before, "wait before", "")
	m.AddGauge(percentGauge("cpu", 20))
	m.Begin(Before, "waiting", time.Second, "")
	m.End(Before, "")
	m.Set("cpu", 1)
	m.Note("cpu", "note")
	m.Point("cpu", 1)
	m.Finish(Calm)
	var p *Panel
	p.Show(m)
	p.Finish(Calm)
	p.Close()
}
