package main

import (
	_ "embed"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"os"
	"time"

	"github.com/jessevdk/go-flags"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
	"github.com/nagylzs/wait2calm/internal/config"
	"github.com/nagylzs/wait2calm/internal/gap"
	"github.com/nagylzs/wait2calm/internal/panel"
	"github.com/nagylzs/wait2calm/internal/pressure"
	"github.com/nagylzs/wait2calm/internal/signal"
	"github.com/nagylzs/wait2calm/internal/version"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
)

const Granularity = time.Millisecond * 100

func main() {
	var opts = config.Opts{
		Debug:   false,
		Verbose: false,
	}
	posArgs, err := flags.ParseArgs(&opts, os.Args)
	if err != nil {
		// The parser has already printed the help or the error
		if flags.WroteHelp(err) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	if opts.ShowVersion {
		version.PrintVersion()
		os.Exit(0)
	}

	// Set loglevel
	var programLevel = new(slog.LevelVar)
	if opts.Debug {
		programLevel.Set(slog.LevelDebug)
	} else if opts.Verbose {
		programLevel.Set(slog.LevelInfo)
	} else {
		programLevel.Set(slog.LevelWarn)
	}

	// On a terminal the state is shown in an animated panel, and the log lines go above it. Without a
	// terminal, and with --plain, there are only the log lines, without colors.
	lw := os.Stderr
	var logTo io.Writer = lw
	var ui *panel.Panel
	if !opts.Plain && panel.Available(lw) {
		ui = panel.New(lw)
		logTo = ui
	}
	h := slog.New(
		tint.NewHandler(logTo, &tint.Options{
			NoColor: opts.Plain || os.Getenv("NO_COLOR") != "" || !isatty.IsTerminal(lw.Fd()),
			Level:   programLevel,
		}),
	)
	slog.SetDefault(h)

	signal.SetupSignalHandler()

	var timedOut bool
	go func() {
		err, timedOut = runMain(opts, posArgs, ui)
		if err != nil {
			ui.Finish(panel.Failed)
			signal.Stop(2)
			return
		}
		if timedOut && !opts.SuccessOnTimeout {
			ui.Finish(panel.TimedOut)
			signal.Stop(1)
			return
		}
		if timedOut {
			ui.Finish(panel.TimedOutOK)
		} else {
			ui.Finish(panel.Calm)
		}
		signal.Stop(0)
	}()

	signal.Wait()

	// Gives the terminal back. When a signal ends the program, the panel says that it was interrupted.
	ui.Close()

	if err != nil {
		slog.Error(err.Error())
	}
	signal.Exit()
}

// waitSome waits for w amount of time, or less, if doNotWaitAfter has elapsed since started
// returns true if it actually waited w, returns false otherwise.
// tick (when it is not nil) is called about every Granularity while it waits.
func waitSome(w time.Duration, started time.Time, doNotWaitAfter time.Duration, tick func()) bool {
	for w > 0 {
		if tick != nil {
			tick()
		}
		elapsed := time.Since(started)
		if doNotWaitAfter > 0 && elapsed > doNotWaitAfter {
			slog.Warn("Do not wait anymore",
				"--do-not-wait-after", FormatFluent(doNotWaitAfter),
				"elapsed", FormatFluent(elapsed))
			return false
		}
		if w > Granularity {
			time.Sleep(Granularity)
			w -= Granularity
		} else {
			time.Sleep(w)
			break
		}
	}
	return true
}

func FormatFluent(d time.Duration) string {
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%.2fh", float64(d)/float64(time.Hour))
	case d >= time.Minute:
		return fmt.Sprintf("%.2fm", float64(d)/float64(time.Minute))
	case d >= time.Second:
		return fmt.Sprintf("%.2fs", float64(d)/float64(time.Second))
	case d >= time.Millisecond:
		return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond))
	case d >= time.Microsecond:
		return fmt.Sprintf("%.2fµs", float64(d)/float64(time.Microsecond))
	default:
		return fmt.Sprintf("%dns", d.Nanoseconds())
	}
}

const (
	MetricLoad     = "load"
	MetricPressure = "pressure"
	MetricAuto     = "auto"
)

// pressureLimit is a pressure that is checked, with the highest value that still lets the caller start
type pressureLimit struct {
	label    string // the name in the log and in the panel
	resource string
	kind     string // pressure.Some or pressure.Full
	max      float64
}

// pressureLimits returns the pressures that have a limit in the options
func pressureLimits(opts config.Opts) []pressureLimit {
	var limits []pressureLimit
	for _, l := range []pressureLimit{
		{"cpu", "cpu", pressure.Some, opts.MaxCPUPressure},
		{"io", "io", pressure.Some, opts.MaxIOPressure},
		{"io-full", "io", pressure.Full, opts.MaxIOFullPressure},
		{"memory", "memory", pressure.Some, opts.MaxMemoryPressure},
		{"memory-full", "memory", pressure.Full, opts.MaxMemoryFullPressure},
	} {
		if l.max > 0 {
			limits = append(limits, l)
		}
	}
	return limits
}

// pressureTotals reads the total stall time of the pressures that have a limit, by their label
func pressureTotals(limits []pressureLimit) (map[string]time.Duration, error) {
	totals := make(map[string]time.Duration, len(limits))
	for _, l := range limits {
		total, err := pressure.Total(pressure.Dir, l.resource, l.kind)
		if err != nil {
			return nil, err
		}
		totals[l.label] = total
	}
	return totals, nil
}

// availableMemory reads the memory that programs can still get without swapping
func availableMemory() (config.Size, error) {
	info, err := mem.VirtualMemory()
	if err != nil {
		return 0, fmt.Errorf("cannot read the available memory: %v", err)
	}
	return config.Size(info.Available), nil
}

// memoryCheck is the result of checking --min-available-memory
type memoryCheck struct {
	checked bool   // there is a limit
	enough  bool   // true also when there is no limit
	text    string // for the log, like "5.31G (min 2G)"
}

// checkMemory checks --min-available-memory, and shows the available memory in the panel
func checkMemory(opts config.Opts, m *panel.Model) (memoryCheck, error) {
	if opts.MinAvailableMemory == 0 {
		return memoryCheck{enough: true}, nil
	}
	available, err := availableMemory()
	if err != nil {
		return memoryCheck{}, err
	}
	m.Set(memoryLabel, float64(available))
	return memoryCheck{
		checked: true,
		enough:  available >= opts.MinAvailableMemory,
		text:    fmt.Sprintf("%s (min %s)", available, opts.MinAvailableMemory),
	}, nil
}

// returns an error, and a flag that is set when it times out on --do-not-wait-after
func runMain(opts config.Opts, posArgs []string, ui *panel.Panel) (error, bool) {
	if opts.LoadType != 1 && opts.LoadType != 5 && opts.LoadType != 15 {
		return fmt.Errorf("invalid load type %d must be 1,5 or 15", opts.LoadType), false
	}
	if opts.ImmediateStartBelow < 0 || opts.DelayedStartBelow < 0 {
		return fmt.Errorf("both immediate and delayed 'start below' must not be negative"), false
	}
	if opts.MaxCPUPressure < 0 || opts.MaxIOPressure < 0 || opts.MaxMemoryPressure < 0 ||
		opts.MaxIOFullPressure < 0 || opts.MaxMemoryFullPressure < 0 {
		return fmt.Errorf("the --max-*-pressure values must not be negative"), false
	}
	if opts.CalmWindows < 1 {
		return fmt.Errorf("--calm-windows must be at least 1"), false
	}
	if opts.MinAvailableMemory > 0 {
		// It fails here, not after the waits, on a system that does not tell the available memory
		if _, err := availableMemory(); err != nil {
			return err, false
		}
	}
	if opts.MinGap < 0 {
		return fmt.Errorf("--min-gap must not be negative"), false
	}

	// What to measure. The first reading of the pressure files also tells if the kernel has them.
	metric := opts.Metric
	limits := pressureLimits(opts)
	if metric != MetricLoad {
		if len(limits) == 0 {
			return fmt.Errorf("--metric=%s needs at least one of --max-cpu-pressure, --max-io-pressure and "+
				"--max-memory-pressure (or their -full-pressure pairs)", metric), false
		}
		if opts.PressureWindow <= 0 {
			return fmt.Errorf("--pressure-window must be positive"), false
		}
		if _, err := pressureTotals(limits); err == nil {
			metric = MetricPressure
		} else if metric == MetricAuto {
			slog.Info("No pressure stall information on this host, using the load average", "reason", err.Error())
			metric = MetricLoad
		} else {
			return fmt.Errorf("cannot read the pressure stall information (use --metric=auto to fall back to "+
				"the load average): %v", err), false
		}
	} else if len(limits) > 0 {
		slog.Warn("The --max-*-pressure values are ignored with --metric=load")
	} else if opts.CalmWindows > 1 {
		slog.Warn("--calm-windows is ignored with --metric=load")
	}

	if metric == MetricLoad {
		if opts.ImmediateStartBelow == 0 && opts.DelayedStartBelow == 0 {
			slog.Warn("Warning, both ImmediateStartBelow and DelayedStartBelow are zero!")
		}
		if opts.ImmediateStartBelow > opts.DelayedStartBelow {
			slog.Warn("ImmediateStartBelow > DelayedStartBelow, are you sure?")
		}
	}

	if opts.DoNotWaitAfter > 0 && opts.WaitBefore > opts.DoNotWaitAfter {
		slog.Warn("WaitBefore > DoNotWaitAfter? -> DoNotWaitAfter may be ignored")
	}

	started := time.Now()

	// What the panel shows. Without a panel it is nil, and then the calls on it do nothing.
	var m *panel.Model
	if ui != nil {
		m = newModel(opts, metric, limits, started)
		ui.Show(m)
	}

	if opts.WaitBefore != time.Duration(0) {
		w := time.Duration(rand.Float64() * float64(opts.WaitBefore))
		slog.Info("Wait before first measurement",
			"max", FormatFluent(opts.WaitBefore),
			"actual", FormatFluent(w))
		m.Begin(panel.Before, "random wait before the first measurement", w, "")
		if !waitSome(w, started, opts.DoNotWaitAfter, nil) {
			return nil, true
		}
		m.End(panel.Before, "")
	}

	// With --min-gap only the holder of the lock of the gap file measures, the others wait for it. The holder
	// keeps the lock until it exits, and writes the time into the file before that (see markGap): the next one
	// counts the gap from that time.
	var g *gap.Gap
	if opts.MinGap > 0 {
		var err error
		var timedOut bool
		g, timedOut, err = waitForGap(opts, started, m)
		if g != nil {
			defer g.Close()
		}
		if err != nil {
			return err, false
		}
		if timedOut {
			// It could not even take the lock in time. The caller may start anyway (--success-on-timeout),
			// but the file is somebody else's now, so this start is not written into it.
			return nil, true
		}
	}

	var err error
	var timedOut bool
	if metric == MetricPressure {
		timedOut, err = waitForLowPressure(opts, limits, started, m)
	} else {
		timedOut, err = waitForLowLoad(opts, started, m)
	}
	if err != nil {
		return err, false
	}

	if !timedOut && opts.WaitAfter != time.Duration(0) {
		w := time.Duration(rand.Float64() * float64(opts.WaitAfter))
		slog.Info("Wait after calm down",
			"max", FormatFluent(opts.WaitAfter),
			"actual", FormatFluent(w))
		m.Begin(panel.After, "calm, random wait before going on", w, "")
		timedOut = !waitSome(w, started, opts.DoNotWaitAfter, nil)
		if !timedOut {
			m.End(panel.After, "")
		}
	}

	// The caller starts now, unless this is a timeout that it takes as a failure
	if g != nil && (!timedOut || opts.SuccessOnTimeout) {
		if err := g.Mark(time.Now()); err != nil {
			slog.Warn("Cannot write the gap file", "error", err.Error())
		}
	}

	if timedOut {
		return nil, true
	}
	slog.Info("Calmed down!")
	return nil, false
}

// waitForGap takes the lock of the gap file, then waits until --min-gap has passed since the previous instance
// finished. It returns the open gap file (to be closed by the caller, also on error and timeout), and a flag
// that is set when it times out on --do-not-wait-after.
func waitForGap(opts config.Opts, started time.Time, m *panel.Model) (*gap.Gap, bool, error) {
	var g *gap.Gap
	var err error
	path := opts.GapFile
	if path == "" {
		g, path, err = gap.OpenDefault()
	} else {
		g, err = gap.Open(path)
	}
	if err != nil {
		return nil, false, fmt.Errorf("cannot open the gap file: %v", err)
	}
	told := false
	for {
		locked, err := g.TryLock()
		if err != nil {
			return g, false, fmt.Errorf("cannot lock the gap file %s: %v", path, err)
		}
		if locked {
			break
		}
		if !told {
			slog.Info("Another instance is measuring on this host, waiting for it", "gap-file", path)
			m.Begin(panel.Gap, "waiting for another instance", 0, "another instance is measuring")
			told = true
		}
		if !waitSome(Granularity, started, opts.DoNotWaitAfter, nil) {
			return g, true, nil
		}
	}
	if remaining := g.Remaining(time.Now(), opts.MinGap); remaining > 0 {
		slog.Info("Wait for the gap after the previous instance",
			"min-gap", FormatFluent(opts.MinGap),
			"remaining", FormatFluent(remaining),
			"gap-file", path)
		m.Begin(panel.Gap, "keeping the gap after the previous instance", remaining, "")
		if !waitSome(remaining, started, opts.DoNotWaitAfter, nil) {
			// It holds the lock, so the start that may follow (--success-on-timeout) is written into the file
			if opts.SuccessOnTimeout {
				if err := g.Mark(time.Now()); err != nil {
					slog.Warn("Cannot write the gap file", "error", err.Error())
				}
			}
			return g, true, nil
		}
	}
	m.End(panel.Gap, "")
	return g, false, nil
}

// waitForLowPressure waits until every pressure that has a limit is at most its limit over a pressure window
// (and there is enough available memory at the end of it), in --calm-windows windows in a row. It returns a
// flag that is set when it times out on --do-not-wait-after.
func waitForLowPressure(opts config.Opts, limits []pressureLimit, started time.Time, m *panel.Model) (bool, error) {
	before, err := pressureTotals(limits)
	if err != nil {
		return false, err
	}
	beforeAt := time.Now()
	tick := ticks(pressureTick(m, limits, opts.PressureWindow), memoryTick(m, opts))
	calmWindows := uint(0)
	for {
		phase := "measuring pressure"
		if opts.CalmWindows > 1 {
			phase = fmt.Sprintf("measuring pressure, %d of %d calm windows", calmWindows, opts.CalmWindows)
		}
		m.Begin(panel.Check, phase, opts.PressureWindow, "next in")
		if !waitSome(opts.PressureWindow, started, opts.DoNotWaitAfter, tick) {
			return true, nil
		}
		after, err := pressureTotals(limits)
		if err != nil {
			return false, err
		}
		afterAt := time.Now()

		lowPressure := true
		attrs := make([]any, 0, 2*len(limits)+8)
		for _, l := range limits {
			percent := pressure.Percent(before[l.label], after[l.label], afterAt.Sub(beforeAt))
			if percent > l.max {
				lowPressure = false
			}
			m.Set(l.label, percent)
			attrs = append(attrs, l.label, fmt.Sprintf("%.1f%% (max %g%%)", percent, l.max))
		}
		memory, err := checkMemory(opts, m)
		if err != nil {
			return false, err
		}
		if memory.checked {
			attrs = append(attrs, "available-memory", memory.text)
		}
		attrs = append(attrs, "window", FormatFluent(afterAt.Sub(beforeAt)))
		if lowPressure && memory.enough {
			calmWindows++
		} else {
			calmWindows = 0
		}
		if opts.CalmWindows > 1 {
			attrs = append(attrs, "calm-windows", fmt.Sprintf("%d of %d", calmWindows, opts.CalmWindows))
		}
		if calmWindows >= opts.CalmWindows {
			slog.Info("Start, pressure is low", attrs...)
			m.End(panel.Check, "pressure is low")
			return false, nil
		}
		attrs = append(attrs, "elapsed", FormatFluent(time.Since(started)))
		switch {
		case !lowPressure:
			slog.Info("Do not start yet, pressure is high", attrs...)
		case !memory.enough:
			slog.Info("Do not start yet, available memory is low", attrs...)
		default:
			slog.Info("Do not start yet, waiting for more calm windows", attrs...)
		}
		before, beforeAt = after, afterAt
	}
}

// waitForLowLoad waits until the load average is low enough. It returns a flag that is set when it times out
// on --do-not-wait-after.
func waitForLowLoad(opts config.Opts, started time.Time, m *panel.Model) (bool, error) {
	prevBelow := false
	label := loadLabel(opts.LoadType)
	tick := ticks(loadTick(m, opts.LoadType), memoryTick(m, opts))
	for {
		info, err := load.Avg()
		if err != nil {
			return false, fmt.Errorf("load.Avg() failed: %v", err)
		}
		load := pickLoad(info, opts.LoadType)
		m.Set(label, load)
		memory, err := checkMemory(opts, m)
		if err != nil {
			return false, err
		}
		if !memory.enough {
			// Whatever the load is, this measurement does not start, and it does not count for a delayed start
			prevBelow = false
			m.Note(label, "")
			slog.Info("Do not start yet, available memory is low",
				"load", load,
				"available-memory", memory.text)
		} else if load <= opts.ImmediateStartBelow {
			slog.Info("Immediate start",
				"load", load,
				"immediate-start-below", opts.ImmediateStartBelow)
			m.Note(label, "")
			m.End(panel.Check, "load is low")
			return false, nil
		} else if load < opts.DelayedStartBelow && prevBelow {
			slog.Info("Delayed start (second measurement)",
				"load", load,
				"delayed-start-below", opts.DelayedStartBelow)
			m.Note(label, "2 of 2")
			m.End(panel.Check, "load is low")
			return false, nil
		} else if load < opts.DelayedStartBelow {
			prevBelow = true
			m.Note(label, "1 of 2")
			slog.Info("Delayed start (first measurement)",
				"load", load,
				"delayed-start-below", opts.DelayedStartBelow)
		} else {
			prevBelow = false
			m.Note(label, "")
			slog.Info("Do not start yet",
				"load", load,
				"delayed-start-below", opts.DelayedStartBelow)
		}
		slog.Info("Wait before next measurement",
			"measurement-interval", FormatFluent(opts.MeasurementInterval),
			"elapsed", FormatFluent(time.Since(started)))

		m.Begin(panel.Check, "measuring the load average", opts.MeasurementInterval, "next in")
		if !waitSome(opts.MeasurementInterval, started, opts.DoNotWaitAfter, tick) {
			return true, nil
		}
	}
}
