package main

import (
	_ "embed"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"time"

	"github.com/jessevdk/go-flags"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
	"github.com/nagylzs/wait2calm/internal/config"
	"github.com/nagylzs/wait2calm/internal/gap"
	"github.com/nagylzs/wait2calm/internal/pressure"
	"github.com/nagylzs/wait2calm/internal/signal"
	"github.com/nagylzs/wait2calm/internal/version"
	"github.com/shirou/gopsutil/v4/load"
)

const Granularity = time.Millisecond * 100

func main() {
	var opts = config.Opts{
		Debug:   false,
		Verbose: false,
	}
	posArgs, err := flags.ParseArgs(&opts, os.Args)
	if err != nil {
		println(err.Error())
		os.Exit(1)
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

	lw := os.Stderr
	h := slog.New(
		tint.NewHandler(lw, &tint.Options{
			NoColor: !isatty.IsTerminal(lw.Fd()),
			Level:   programLevel,
		}),
	)
	slog.SetDefault(h)

	signal.SetupSignalHandler()

	var timedOut bool
	go func() {
		err, timedOut = runMain(opts, posArgs)
		if err != nil {
			signal.Stop(2)
			return
		}
		if timedOut && !opts.SuccessOnTimeout {
			signal.Stop(1)
			return
		}
		signal.Stop(0)
	}()

	for !signal.IsStopping() {
		time.Sleep(time.Second)
	}

	if err != nil {
		slog.Error(err.Error())
	}
	signal.Exit()
}

// waitSome waits for w amount of time, or less, if doNotWaitAfter has elapsed since started
// returns true if it actually waited w, returns false otherwise
func waitSome(w time.Duration, started time.Time, doNotWaitAfter time.Duration) bool {
	for w > 0 {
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

// pressureLimit is a resource whose pressure is checked, with the highest value that still lets the caller start
type pressureLimit struct {
	resource string
	max      float64
}

// pressureLimits returns the resources that have a limit in the options
func pressureLimits(opts config.Opts) []pressureLimit {
	var limits []pressureLimit
	for _, l := range []pressureLimit{
		{"cpu", opts.MaxCPUPressure},
		{"io", opts.MaxIOPressure},
		{"memory", opts.MaxMemoryPressure},
	} {
		if l.max > 0 {
			limits = append(limits, l)
		}
	}
	return limits
}

// pressureTotals reads the total stall time of the resources that have a limit
func pressureTotals(limits []pressureLimit) (map[string]time.Duration, error) {
	totals := make(map[string]time.Duration, len(limits))
	for _, l := range limits {
		total, err := pressure.Total(pressure.Dir, l.resource)
		if err != nil {
			return nil, err
		}
		totals[l.resource] = total
	}
	return totals, nil
}

// returns an error, and a flag that is set when it times out on --do-not-wait-after
func runMain(opts config.Opts, posArgs []string) (error, bool) {
	if opts.LoadType != 1 && opts.LoadType != 5 && opts.LoadType != 15 {
		return fmt.Errorf("invalid load type %d must be 1,5 or 15", opts.LoadType), false
	}
	if opts.ImmediateStartBelow < 0 || opts.DelayedStartBelow < 0 {
		return fmt.Errorf("both immediate and delayed 'start below' must not be negative"), false
	}
	if opts.MaxCPUPressure < 0 || opts.MaxIOPressure < 0 || opts.MaxMemoryPressure < 0 {
		return fmt.Errorf("the --max-*-pressure values must not be negative"), false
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
				"--max-memory-pressure", metric), false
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
	}

	if metric == MetricLoad {
		if opts.ImmediateStartBelow == 0 && opts.DelayedStartBelow == 0 {
			slog.Warn("Warning, both ImmediateStartBelow and DelayedStartBelow are zero!")
		}
		if opts.ImmediateStartBelow > opts.DelayedStartBelow {
			slog.Warn("ImmediateStartBelow > DelayedStartBelow, are you sure?")
		}
	}

	if opts.WaitBefore > opts.DoNotWaitAfter {
		slog.Warn("WaitBefore > DoNotWaitAfter? -> DoNotWaitAfter may be ignored")
	}

	started := time.Now()

	if opts.WaitBefore != time.Duration(0) {
		w := time.Duration(rand.Float64() * float64(opts.WaitBefore))
		slog.Info("Wait before first measurement",
			"max", FormatFluent(opts.WaitBefore),
			"actual", FormatFluent(w))
		if !waitSome(w, started, opts.DoNotWaitAfter) {
			return nil, true
		}
	}

	// With --min-gap only the holder of the lock of the gap file measures, the others wait for it. The holder
	// keeps the lock until it exits, and writes the time into the file before that (see markGap): the next one
	// counts the gap from that time.
	var g *gap.Gap
	if opts.MinGap > 0 {
		var err error
		var timedOut bool
		g, timedOut, err = waitForGap(opts, started)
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
		timedOut, err = waitForLowPressure(opts, limits, started)
	} else {
		timedOut, err = waitForLowLoad(opts, started)
	}
	if err != nil {
		return err, false
	}

	if !timedOut && opts.WaitAfter != time.Duration(0) {
		w := time.Duration(rand.Float64() * float64(opts.WaitAfter))
		slog.Info("Wait after calm down",
			"max", FormatFluent(opts.WaitAfter),
			"actual", FormatFluent(w))
		timedOut = !waitSome(w, started, opts.DoNotWaitAfter)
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
func waitForGap(opts config.Opts, started time.Time) (*gap.Gap, bool, error) {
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
			told = true
		}
		if !waitSome(Granularity, started, opts.DoNotWaitAfter) {
			return g, true, nil
		}
	}
	if remaining := g.Remaining(time.Now(), opts.MinGap); remaining > 0 {
		slog.Info("Wait for the gap after the previous instance",
			"min-gap", FormatFluent(opts.MinGap),
			"remaining", FormatFluent(remaining),
			"gap-file", path)
		if !waitSome(remaining, started, opts.DoNotWaitAfter) {
			// It holds the lock, so the start that may follow (--success-on-timeout) is written into the file
			if opts.SuccessOnTimeout {
				if err := g.Mark(time.Now()); err != nil {
					slog.Warn("Cannot write the gap file", "error", err.Error())
				}
			}
			return g, true, nil
		}
	}
	return g, false, nil
}

// waitForLowPressure waits until the pressure of every resource that has a limit is at most its limit, over
// one pressure window. It returns a flag that is set when it times out on --do-not-wait-after.
func waitForLowPressure(opts config.Opts, limits []pressureLimit, started time.Time) (bool, error) {
	before, err := pressureTotals(limits)
	if err != nil {
		return false, err
	}
	beforeAt := time.Now()
	for {
		if !waitSome(opts.PressureWindow, started, opts.DoNotWaitAfter) {
			return true, nil
		}
		after, err := pressureTotals(limits)
		if err != nil {
			return false, err
		}
		afterAt := time.Now()

		calm := true
		attrs := make([]any, 0, 2*len(limits)+2)
		for _, l := range limits {
			percent := pressure.Percent(before[l.resource], after[l.resource], afterAt.Sub(beforeAt))
			if percent > l.max {
				calm = false
			}
			attrs = append(attrs, l.resource, fmt.Sprintf("%.1f%% (max %g%%)", percent, l.max))
		}
		attrs = append(attrs, "window", FormatFluent(afterAt.Sub(beforeAt)))
		if calm {
			slog.Info("Start, pressure is low", attrs...)
			return false, nil
		}
		attrs = append(attrs, "elapsed", FormatFluent(time.Since(started)))
		slog.Info("Do not start yet, pressure is high", attrs...)
		before, beforeAt = after, afterAt
	}
}

// waitForLowLoad waits until the load average is low enough. It returns a flag that is set when it times out
// on --do-not-wait-after.
func waitForLowLoad(opts config.Opts, started time.Time) (bool, error) {
	prevBelow := false
	for {
		info, err := load.Avg()
		if err != nil {
			return false, fmt.Errorf("load.Avg() failed: %v", err)
		}
		var load float64
		switch opts.LoadType {
		case 1:
			load = info.Load1
		case 5:
			load = info.Load5
		case 15:
			load = info.Load15
		}
		if load <= opts.ImmediateStartBelow {
			slog.Info("Immediate start",
				"load", load,
				"immediate-start-below", opts.ImmediateStartBelow)
			return false, nil
		}
		if load < opts.DelayedStartBelow && prevBelow {
			slog.Info("Delayed start (second measurement)",
				"load", load,
				"delayed-start-below", opts.DelayedStartBelow)
			return false, nil
		}
		if load < opts.DelayedStartBelow {
			prevBelow = true
			slog.Info("Delayed start (first measurement)",
				"load", load,
				"delayed-start-below", opts.DelayedStartBelow)
		} else {
			prevBelow = false
			slog.Info("Do not start yet",
				"load", load,
				"delayed-start-below", opts.DelayedStartBelow)
		}
		slog.Info("Wait before next measurement",
			"measurement-interval", FormatFluent(opts.MeasurementInterval),
			"elapsed", FormatFluent(time.Since(started)))

		if !waitSome(opts.MeasurementInterval, started, opts.DoNotWaitAfter) {
			return true, nil
		}
	}
}
