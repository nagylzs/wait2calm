package panel

import (
	"os"
	"strings"
	"sync"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// Interval is the time between two frames
const Interval = 100 * time.Millisecond

// Available tells if the panel can be shown on out: it is a terminal that understands escape sequences, and
// the program is in the foreground of it (a background job must not repaint the terminal under the shell)
func Available(out *os.File) bool {
	if !term.IsTerminal(out.Fd()) {
		return false
	}
	if t := os.Getenv("TERM"); t == "" || t == "dumb" {
		return false
	}
	return foreground(int(out.Fd()))
}

// Panel paints a model at the bottom of a terminal, in place, until it is closed. It is also the writer of the
// log lines: while the panel is shown they are printed above it.
type Panel struct {
	mu      sync.Mutex
	out     *os.File
	scr     *uv.TerminalScreen
	model   *Model
	shown   bool
	closed  bool
	width   int // the size of the screen of the panel
	height  int
	termW   int // the last known size of the terminal
	termH   int
	tick    int
	eased   map[string]float64
	restore func()
}

// New makes a panel that paints to out. Nothing is painted until Show.
func New(out *os.File) *Panel {
	return &Panel{out: out, termW: 80, termH: 24, eased: make(map[string]float64)}
}

// Write prints a log line: above the panel while it is shown, straight to the terminal otherwise
func (p *Panel) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.shown {
		return p.out.Write(b)
	}
	// The line is put above the panel in the place the panel gives to it by moving down. That only works while
	// the line and the panel fit in the terminal together. In a terminal that is too low for that the panel
	// shrinks for a moment (the next frame paints all of it again), and a line that would fill the terminal
	// alone is cut.
	line := strings.TrimRight(string(b), "\r\n")
	room := p.termH - lineRows(line, p.width)
	if room < 1 {
		line = ansi.Truncate(line, max((p.termH-1)*p.width-1, 1), "…")
		room = 1
	}
	if room < p.height {
		p.paint(room)
	}
	if err := p.scr.InsertAbove(line); err != nil {
		return 0, err
	}
	return len(b), nil
}

// lineRows tells how many rows of a terminal of the given width a text takes at most
func lineRows(text string, width int) int {
	rows := 0
	for _, line := range strings.Split(text, "\n") {
		rows += 1 + ansi.StringWidth(line)/max(width, 1)
	}
	return rows
}

// Show starts painting the model
func (p *Panel) Show(m *Model) {
	if p == nil || m == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.shown || p.closed {
		return
	}
	p.model = m
	p.shown = true
	// Keys pressed while the panel is shown must not be painted into it
	p.restore = quiet(int(p.out.Fd()))
	p.scr = uv.NewTerminalScreen(p.out, os.Environ())
	p.scr.Restore() // hides the cursor
	p.paint(allRows)
	go p.loop()
}

func (p *Panel) loop() {
	ticker := time.NewTicker(Interval)
	defer ticker.Stop()
	for range ticker.C {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return
		}
		p.paint(allRows)
		p.mu.Unlock()
	}
}

// Finish tells the model of the panel how the program ended
func (p *Panel) Finish(outcome Outcome) {
	if p == nil {
		return
	}
	p.mu.Lock()
	m := p.model
	p.mu.Unlock()
	m.Finish(outcome)
}

// Close replaces the panel with one row that tells how the program ended, and gives the terminal back. A
// program that has not said how it ended (Finish) was interrupted.
func (p *Panel) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	if !p.shown {
		return
	}
	p.model.Finish(Interrupted)
	p.paint(summaryRow)
	p.scr.Reset() // shows the cursor, and puts it into the last row of the panel
	_ = p.scr.Flush()
	_, _ = p.out.WriteString("\r\n")
	p.restore()
	p.shown = false
}

const (
	// allRows asks paint for the whole panel
	allRows = 0
	// summaryRow asks paint for the row that stays on the terminal when the program has ended
	summaryRow = -1
)

// paint paints a frame. rows is the most rows the panel may have, or allRows, or summaryRow.
func (p *Panel) paint(rows int) {
	if w, h, err := term.GetSize(p.out.Fd()); err == nil && w > 0 && h > 0 {
		p.termW, p.termH = w, h
	}
	f := p.model.frame(time.Now())
	f.tick = p.tick
	p.tick++
	p.ease(&f)

	// The panel must not be taller than the terminal: the rows scrolled out at the top cannot be repainted
	final := rows == summaryRow
	height := 1
	if !final {
		height = max(min(f.height(), p.termH-1), 1)
		if rows > 0 {
			height = min(height, rows)
		}
	}
	if p.termW != p.width || height != p.height {
		p.scr.Resize(p.termW, height)
		p.width, p.height = p.termW, height
	}
	_ = p.scr.Display(uv.DrawableFunc(func(scr uv.Screen, _ uv.Rectangle) {
		if final {
			f.drawSummary(scr)
		} else {
			f.draw(scr)
		}
	}))
}

// ease makes the bars follow the values smoothly: in every frame they go a part of the way to the value
func (p *Panel) ease(f *frame) {
	for i := range f.rows {
		r := &f.rows[i]
		if r.isStep || !r.has {
			continue
		}
		shown := p.eased[r.label]
		shown += (r.value - shown) * 0.4
		p.eased[r.label] = shown
		r.shown = shown
	}
}
