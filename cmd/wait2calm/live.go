package main

import (
	"fmt"
	"time"

	"github.com/nagylzs/wait2calm/internal/config"
	"github.com/nagylzs/wait2calm/internal/panel"
	"github.com/nagylzs/wait2calm/internal/pressure"
	"github.com/shirou/gopsutil/v4/load"
)

// This file feeds the panel (see the panel package). Nothing here takes part in deciding when to start: the
// values read between two measurements are only shown.

const (
	// pressureReadInterval is the time between two readings of the pressure for the panel
	pressureReadInterval = 250 * time.Millisecond
	// pressurePointInterval is the time one point of the sparkline of a pressure covers
	pressurePointInterval = time.Second
	// loadReadInterval is the time between two readings of the load average for the panel
	loadReadInterval = time.Second
	// memoryReadInterval is the time between two readings of the available memory for the panel
	memoryReadInterval = time.Second
	// loadPointInterval is the time between two points of the sparkline of the load average (the kernel
	// counts the load average every 5 seconds)
	loadPointInterval = 5 * time.Second
)

// newModel makes the model of the panel: a row for every wait that the options ask for, and a row for every
// measured value
func newModel(opts config.Opts, metric string, limits []pressureLimit, started time.Time) *panel.Model {
	m := panel.NewModel(started, max(opts.DoNotWaitAfter, 0))
	if opts.WaitBefore > 0 {
		m.AddStep(panel.Before, "wait before", "up to "+panel.Short(opts.WaitBefore))
	}
	if opts.MinGap > 0 {
		m.AddStep(panel.Gap, "gap", panel.Short(opts.MinGap)+" after the previous instance")
	}
	if metric == MetricPressure {
		for _, l := range limits {
			m.AddGauge(pressureGauge(l))
		}
	} else {
		m.AddGauge(loadGauge(opts))
	}
	if opts.MinAvailableMemory > 0 {
		m.AddGauge(memoryGauge(opts.MinAvailableMemory))
	}
	m.AddStep(panel.Check, "next check", "")
	if opts.WaitAfter > 0 {
		m.AddStep(panel.After, "wait after", "up to "+panel.Short(opts.WaitAfter))
	}
	return m
}

// memoryLabel is the name of the available memory in the panel
const memoryLabel = "mem-avail"

// memoryGauge describes the row of the available memory. This one is good when it is high: the bar is full
// when there is at least twice as much as needed.
func memoryGauge(least config.Size) panel.Gauge {
	return panel.Gauge{
		Label:  memoryLabel,
		Format: func(v float64) string { return config.Size(v).String() },
		Marks:  []float64{float64(least)},
		Judge: func(v float64) (panel.Level, string) {
			if config.Size(v) < least {
				return panel.Bad, "< " + least.String()
			}
			return panel.Good, "≥ " + least.String()
		},
	}
}

// pressureGauge describes the row of a pressure
func pressureGauge(l pressureLimit) panel.Gauge {
	return panel.Gauge{
		Label:  l.label,
		Format: func(v float64) string { return fmt.Sprintf("%.1f%%", v) },
		Marks:  []float64{l.max},
		Judge: func(v float64) (panel.Level, string) {
			if v > l.max {
				return panel.Bad, fmt.Sprintf("> %g%%", l.max)
			}
			return panel.Good, fmt.Sprintf("≤ %g%%", l.max)
		},
	}
}

// loadGauge describes the row of the load average
func loadGauge(opts config.Opts) panel.Gauge {
	immediate, delayed := opts.ImmediateStartBelow, opts.DelayedStartBelow
	return panel.Gauge{
		Label:  loadLabel(opts.LoadType),
		Format: func(v float64) string { return fmt.Sprintf("%.2f", v) },
		Marks:  []float64{immediate, delayed},
		Judge: func(v float64) (panel.Level, string) {
			switch {
			case v <= immediate:
				return panel.Good, fmt.Sprintf("≤ %g", immediate)
			case v < delayed:
				// Low enough, but only the second such measurement in a row starts
				return panel.Warn, fmt.Sprintf("< %g", delayed)
			default:
				return panel.Bad, fmt.Sprintf("≥ %g", delayed)
			}
		},
	}
}

// loadLabel is the name of the load average of a --load-type
func loadLabel(loadType uint) string {
	return fmt.Sprintf("load%d", loadType)
}

// pickLoad returns the load average of a --load-type
func pickLoad(info *load.AvgStat, loadType uint) float64 {
	switch loadType {
	case 5:
		return info.Load5
	case 15:
		return info.Load15
	default:
		return info.Load1
	}
}

// pressureTick returns the function that shows the pressure in the panel between two measurements, or nil
// when there is no panel. Called often, it reads the pressure a few times a second. The value it shows is the
// pressure over the last window of time, so at the end of a measurement window it is what the measurement
// gives.
func pressureTick(m *panel.Model, limits []pressureLimit, window time.Duration) func() {
	if m == nil {
		return nil
	}
	slides := make(map[string]*pressure.Slide, len(limits))
	for _, l := range limits {
		slides[l.label] = &pressure.Slide{Length: window}
	}
	var readAt, pointAt time.Time
	var pointTotals map[string]time.Duration
	return func() {
		now := time.Now()
		if now.Sub(readAt) < pressureReadInterval {
			return
		}
		totals, err := pressureTotals(limits)
		if err != nil {
			return // the next measurement reports it
		}
		first := readAt.IsZero()
		readAt = now
		for _, l := range limits {
			slide := slides[l.label]
			slide.Add(now, totals[l.label])
			if !first {
				m.Set(l.label, slide.Percent())
			}
		}
		if first {
			pointAt, pointTotals = now, totals
			return
		}
		if passed := now.Sub(pointAt); passed >= pressurePointInterval {
			for _, l := range limits {
				m.Point(l.label, pressure.Percent(pointTotals[l.label], totals[l.label], passed))
			}
			pointAt, pointTotals = now, totals
		}
	}
}

// loadTick returns the function that shows the load average in the panel between two measurements, or nil when
// there is no panel
func loadTick(m *panel.Model, loadType uint) func() {
	if m == nil {
		return nil
	}
	label := loadLabel(loadType)
	var readAt, pointAt time.Time
	return func() {
		now := time.Now()
		if now.Sub(readAt) < loadReadInterval {
			return
		}
		readAt = now
		info, err := load.Avg()
		if err != nil {
			return // the next measurement reports it
		}
		value := pickLoad(info, loadType)
		m.Set(label, value)
		if now.Sub(pointAt) >= loadPointInterval {
			m.Point(label, value)
			pointAt = now
		}
	}
}

// memoryTick returns the function that shows the available memory in the panel between two measurements, or
// nil when there is no panel, or the available memory is not checked
func memoryTick(m *panel.Model, opts config.Opts) func() {
	if m == nil || opts.MinAvailableMemory == 0 {
		return nil
	}
	var readAt time.Time
	return func() {
		now := time.Now()
		if now.Sub(readAt) < memoryReadInterval {
			return
		}
		readAt = now
		available, err := availableMemory()
		if err != nil {
			return // the next measurement reports it
		}
		m.Set(memoryLabel, float64(available))
		m.Point(memoryLabel, float64(available))
	}
}

// ticks makes one function of the functions that feed the panel. Those that are nil are left out, and the
// result is nil when there is none.
func ticks(all ...func()) func() {
	var used []func()
	for _, tick := range all {
		if tick != nil {
			used = append(used, tick)
		}
	}
	if len(used) == 0 {
		return nil
	}
	return func() {
		for _, tick := range used {
			tick()
		}
	}
}
