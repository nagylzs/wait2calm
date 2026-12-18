package panel

import (
	"fmt"
	"image/color"
	"time"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Only the 16 basic colors are used: they follow the color scheme of the terminal, so the panel is readable on
// light and on dark backgrounds too. Dim text is faint, not "bright black", which is invisible in some schemes.
var (
	stPlain  = uv.Style{}
	stDim    = uv.Style{Attrs: uv.AttrFaint}
	stBold   = uv.Style{Attrs: uv.AttrBold}
	stTitle  = uv.Style{Fg: ansi.Cyan, Attrs: uv.AttrBold}
	stActive = uv.Style{Fg: ansi.Cyan}
	stDone   = uv.Style{Fg: ansi.Green}
)

var (
	spinnerFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	eighths       = []rune(" ▏▎▍▌▋▊▉")
	sparks        = []rune("▁▂▃▄▅▆▇█")
)

const timeoutLabel = "timeout"

func levelColor(l Level) color.Color {
	switch l {
	case Good:
		return ansi.Green
	case Warn:
		return ansi.Yellow
	default:
		return ansi.Red
	}
}

// Short prints a duration in a few characters: 3.2s, 42s, 1m05s, 15m, 2h30m
func Short(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < 10*time.Second:
		return fmt.Sprintf("%.1fs", float64(d/(100*time.Millisecond))/10)
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < time.Hour:
		m, s := int(d/time.Minute), int(d%time.Minute/time.Second)
		if s == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dm%02ds", m, s)
	default:
		h, m := int(d/time.Hour), int(d%time.Hour/time.Minute)
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%02dm", h, m)
	}
}

// put writes s at x, y and returns the column after it. All the characters of the panel are one column wide.
// What does not fit in the screen is left out.
func put(scr uv.Screen, x, y int, s string, st uv.Style) int {
	b := scr.Bounds()
	for _, r := range s {
		if x >= 0 && x < b.Dx() && y >= 0 && y < b.Dy() {
			scr.SetCell(x, y, &uv.Cell{Content: string(r), Width: 1, Style: st})
		}
		x++
	}
	return x
}

// layout is where the columns of the rows are
type layout struct {
	width  int // the columns that can be painted (the last column of the terminal is left empty)
	labelX int
	barX   int
	barW   int
	textX  int
	sparkX int
	sparkW int
}

func (f *frame) layout(width int) layout {
	labelW := 0
	if f.timeout > 0 {
		labelW = len(timeoutLabel)
	}
	for _, r := range f.rows {
		labelW = max(labelW, utf8.RuneCountInString(r.label))
	}
	l := layout{width: width - 1, labelX: 3}
	l.barX = l.labelX + labelW + 2
	l.barW = min(max(l.width-l.barX-2-30, 8), 32)
	l.textX = l.barX + l.barW + 2
	// The sparkline comes after the text of the gauges, when there is room for it
	l.sparkX = l.textX + 22
	l.sparkW = min(l.width-l.sparkX, 40)
	if l.sparkW < 6 {
		l.sparkW = 0
	}
	return l
}

// visible returns the rows that fit in max rows. When there are too many, the steps that are not active go first.
func (f *frame) visible(max int) []row {
	rows := f.rows
	for len(rows) > max {
		drop := -1
		for i, r := range rows {
			if r.isStep && r.state != active {
				drop = i
				break
			}
		}
		if drop < 0 {
			return rows[:max]
		}
		rows = append(append([]row(nil), rows[:drop]...), rows[drop+1:]...)
	}
	return rows
}

// height is the number of rows the panel needs
func (f *frame) height() int {
	h := 1 + len(f.rows)
	if f.timeout > 0 {
		h++
	}
	return h
}

// draw paints the panel on the screen, as much of it as fits
func (f *frame) draw(scr uv.Screen) {
	b := scr.Bounds()
	l := f.layout(b.Dx())
	f.drawHeader(scr, l)
	room := b.Dy() - 1
	if f.timeout > 0 {
		room--
	}
	y := 1
	for _, r := range f.visible(max(room, 0)) {
		if r.isStep {
			f.drawStep(scr, l, y, &r)
		} else {
			f.drawGauge(scr, l, y, &r)
		}
		y++
	}
	if f.timeout > 0 {
		f.drawTimeout(scr, l, y)
	}
}

// drawHeader paints the first row: the name of the program, what it is doing, and the time since it started
func (f *frame) drawHeader(scr uv.Screen, l layout) {
	for x := 0; x < l.width; x++ {
		put(scr, x, 0, "─", stDim)
	}
	x := put(scr, 2, 0, " wait2calm ", stTitle)
	elapsed := " " + Short(f.now.Sub(f.started)) + " "
	elapsedX := l.width - 2 - utf8.RuneCountInString(elapsed)
	// In a narrow terminal the end of the phase is left out, it must not run into the time
	phase := []rune(" " + f.phase + " ")
	if room := elapsedX - 2 - (x + 2); room < len(phase) {
		phase = phase[:max(room, 0)]
	}
	put(scr, x+2, 0, string(phase), stPlain)
	put(scr, elapsedX, 0, elapsed, stBold)
}

func (f *frame) spinner() string {
	return string(spinnerFrames[f.tick%len(spinnerFrames)])
}

// drawStep paints the row of a wait: a progress bar, and how much of the wait has passed
func (f *frame) drawStep(scr uv.Screen, l layout, y int, r *row) {
	switch r.state {
	case pending:
		put(scr, 1, y, "·", stDim)
		put(scr, l.labelX, y, r.label, stDim)
		thinBar(scr, l.barX, y, l.barW, 0, stDim)
		put(scr, l.textX, y, r.waiting, stDim)
	case active:
		put(scr, 1, y, f.spinner(), stActive)
		put(scr, l.labelX, y, r.label, stBold)
		passed := f.now.Sub(r.start)
		text := r.note
		if r.length > 0 {
			thinBar(scr, l.barX, y, l.barW, float64(passed)/float64(r.length), stActive)
			if text == "" {
				text = Short(passed) + " of " + Short(r.length)
			} else {
				text += " " + Short(r.length-passed)
			}
		} else {
			bounceBar(scr, l.barX, y, l.barW, f.tick, stActive)
		}
		put(scr, l.textX, y, text, stPlain)
	case done:
		put(scr, 1, y, "✓", stDone)
		put(scr, l.labelX, y, r.label, stPlain)
		thinBar(scr, l.barX, y, l.barW, 1, uv.Style{Fg: ansi.Green, Attrs: uv.AttrFaint})
		text := r.note
		if text == "" && r.since.IsZero() {
			text = "no wait"
		} else if text == "" {
			text = Short(r.took)
		}
		put(scr, l.textX, y, text, stDim)
	}
}

// drawGauge paints the row of a measured value: a bar with the limits marked on it, the value, how it stands
// against the limit, and the past values as a sparkline
func (f *frame) drawGauge(scr uv.Screen, l layout, y int, r *row) {
	if !r.has {
		put(scr, 1, y, "○", stDim)
		put(scr, l.labelX, y, r.label, stDim)
		gaugeBar(scr, l.barX, y, l.barW, r.gauge.Marks, 0, stDim)
		put(scr, l.textX, y, "no value yet", stDim)
		return
	}
	level, relation := r.gauge.Judge(r.value)
	st := uv.Style{Fg: levelColor(level)}
	put(scr, 1, y, "●", st)
	put(scr, l.labelX, y, r.label, stBold)
	gaugeBar(scr, l.barX, y, l.barW, r.gauge.Marks, r.shown, st)
	x := put(scr, l.textX, y, r.gauge.Format(r.value), uv.Style{Fg: st.Fg, Attrs: uv.AttrBold})
	x = put(scr, x+1, y, relation, st)
	if r.note != "" {
		put(scr, x+2, y, r.note, stDim)
	}
	if l.sparkW > 0 {
		sparkline(scr, l.sparkX, y, l.sparkW, r)
	}
}

// drawTimeout paints the last row: how much of --do-not-wait-after has passed
func (f *frame) drawTimeout(scr uv.Screen, l layout, y int) {
	passed := f.now.Sub(f.started)
	frac := float64(passed) / float64(f.timeout)
	st := stDim
	icon := "·"
	switch {
	case frac >= 0.9:
		st = uv.Style{Fg: ansi.Red}
		icon = "!"
	case frac >= 0.75:
		st = uv.Style{Fg: ansi.Yellow}
	}
	put(scr, 1, y, icon, st)
	put(scr, l.labelX, y, timeoutLabel, stDim)
	thinBar(scr, l.barX, y, l.barW, frac, uv.Style{Fg: st.Fg})
	put(scr, l.textX, y, Short(passed)+" of "+Short(f.timeout), st)
}

// axis is the value at the right end of the bar of a gauge: twice the highest limit, so that limit is in the
// middle
func axis(marks []float64, value float64) float64 {
	top := 0.0
	for _, m := range marks {
		top = max(top, m)
	}
	if top <= 0 {
		return max(value*1.25, 1)
	}
	return 2 * top
}

// gaugeBar paints a bar that is filled up to value, with a line at every limit. A value over the end of the bar
// fills it.
func gaugeBar(scr uv.Screen, x, y, w int, marks []float64, value float64, st uv.Style) {
	top := axis(marks, value)
	cells := min(max(value/top, 0), 1) * float64(w)
	full := int(cells)
	part := int((cells - float64(full)) * 8)
	marked := make(map[int]bool, len(marks))
	for _, m := range marks {
		if m > 0 {
			marked[min(int(m/top*float64(w)), w-1)] = true
		}
	}
	for i := 0; i < w; i++ {
		switch {
		case marked[i] && (i < full || (i == full && part >= 4)):
			// The bar has passed the limit: the line stays visible on the color of the bar
			put(scr, x+i, y, "│", uv.Style{Fg: ansi.Black, Bg: st.Fg})
		case marked[i]:
			put(scr, x+i, y, "│", stBold)
		case i < full:
			put(scr, x+i, y, "█", st)
		case i == full && part > 0:
			put(scr, x+i, y, string(eighths[part]), st)
		default:
			put(scr, x+i, y, "░", stDim)
		}
	}
}

// thinBar paints a progress bar, frac (0..1) of it is done
func thinBar(scr uv.Screen, x, y, w int, frac float64, st uv.Style) {
	cells := min(max(frac, 0), 1) * float64(w)
	full := int(cells)
	half := cells-float64(full) >= 0.5
	for i := 0; i < w; i++ {
		switch {
		case i < full:
			put(scr, x+i, y, "━", st)
		case i == full && half:
			put(scr, x+i, y, "╾", st)
		default:
			put(scr, x+i, y, "─", stDim)
		}
	}
}

// bounceBar paints the bar of a wait that has no known end: a piece of it goes back and forth
func bounceBar(scr uv.Screen, x, y, w int, tick int, st uv.Style) {
	piece := min(6, w)
	room := w - piece
	pos := 0
	if room > 0 {
		pos = tick % (2 * room)
		if pos > room {
			pos = 2*room - pos
		}
	}
	for i := 0; i < w; i++ {
		if i >= pos && i < pos+piece {
			put(scr, x+i, y, "━", st)
		} else {
			put(scr, x+i, y, "─", stDim)
		}
	}
}

// sparkline paints the last values of a gauge, on the scale of its bar, each in the color of how it stood
func sparkline(scr uv.Screen, x, y, w int, r *row) {
	values := r.history
	if len(values) > w {
		values = values[len(values)-w:]
	}
	top := axis(r.gauge.Marks, 0)
	for i, v := range values {
		level, _ := r.gauge.Judge(v)
		n := int(min(max(v/top, 0), 1) * float64(len(sparks)))
		put(scr, x+i, y, string(sparks[min(n, len(sparks)-1)]), uv.Style{Fg: levelColor(level)})
	}
}

// drawSummary paints the one row that stays on the terminal when the program has ended
func (f *frame) drawSummary(scr uv.Screen) {
	after := " after " + Short(f.now.Sub(f.started))
	var icon, text string
	var st uv.Style
	switch f.outcome {
	case Calm:
		icon, text, st = "✓", "calm"+after, uv.Style{Fg: ansi.Green}
	case TimedOutOK:
		icon, text, st = "!", "timed out"+after+", going on", uv.Style{Fg: ansi.Yellow}
	case TimedOut:
		icon, text, st = "✗", "timed out"+after, uv.Style{Fg: ansi.Red}
	case Failed:
		icon, text, st = "✗", "failed"+after, uv.Style{Fg: ansi.Red}
	default:
		icon, text, st = "✗", "interrupted"+after, uv.Style{Fg: ansi.Red}
	}
	x := put(scr, 0, 0, icon, uv.Style{Fg: st.Fg, Attrs: uv.AttrBold})
	x = put(scr, x+1, 0, "wait2calm", stTitle)
	x = put(scr, x+1, 0, text, st)
	for _, r := range f.rows {
		if r.isStep || !r.has {
			continue
		}
		level, relation := r.gauge.Judge(r.value)
		if f.outcome == Calm {
			level = Good // also the value that needed a second measurement: it has had it
		}
		x = put(scr, x+2, 0, r.label, stDim)
		x = put(scr, x+1, 0, r.gauge.Format(r.value)+" "+relation, uv.Style{Fg: levelColor(level)})
	}
}
