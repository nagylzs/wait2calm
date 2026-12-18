package config

import (
	"time"
)

type Opts struct {
	Verbose               bool          `short:"v" long:"verbose" description:"Print what is measured and what is decided"`
	Debug                 bool          `short:"d" long:"debug" description:"Show debug information"`
	ShowVersion           bool          `long:"version" description:"Show version information and exit"`
	Plain                 bool          `long:"plain" description:"Do not show the animated panel on a terminal. The output is then the same as without a terminal: log lines without colors (see --verbose), which read well in a plain text log."`
	WaitBefore            time.Duration `short:"b" long:"random-wait-before" description:"The longest random wait before the first measurement" default:"10s"`
	WaitAfter             time.Duration `short:"a" long:"random-wait-after" description:"The longest random wait after the host has calmed down" default:"10s"`
	LoadType              uint          `short:"t" long:"load-type" description:"With the load metric: which load average to measure, 1, 5 or 15 (minutes)" default:"1"`
	MeasurementInterval   time.Duration `short:"m" long:"measurement-interval" description:"With the load metric: the time between two measurements" default:"10s"`
	ImmediateStartBelow   float64       `short:"i" long:"immediate-start-below" description:"With the load metric: start at once when the load average is at or below this value"`
	DelayedStartBelow     float64       `short:"l" long:"delayed-start-below" description:"With the load metric: start when the load average is below this value at two measurements in a row"`
	DoNotWaitAfter        time.Duration `long:"do-not-wait-after" description:"Stop waiting when this much time has passed since the start, whatever is measured (a timeout). Zero means no limit. Resolution is 100 ms."`
	SuccessOnTimeout      bool          `long:"success-on-timeout" description:"Exit with code 0 also when --do-not-wait-after has passed"`
	Metric                string        `short:"M" long:"metric" choice:"load" choice:"pressure" choice:"auto" default:"load" description:"What to measure: the load average (load), the pressure stall information of the Linux kernel (pressure), or pressure when the kernel has it and load otherwise (auto)"`
	MaxCPUPressure        float64       `long:"max-cpu-pressure" description:"With the pressure metric: start if tasks were waiting for a CPU in at most this many percent of the pressure window. Zero means that CPU pressure is not checked."`
	MaxIOPressure         float64       `long:"max-io-pressure" description:"With the pressure metric: start if tasks were waiting for I/O in at most this many percent of the pressure window. Zero means that I/O pressure is not checked."`
	MaxMemoryPressure     float64       `long:"max-memory-pressure" description:"With the pressure metric: start if tasks were waiting for memory in at most this many percent of the pressure window. Zero means that memory pressure is not checked."`
	MaxIOFullPressure     float64       `long:"max-io-full-pressure" description:"With the pressure metric: start if every task that had something to do was waiting for I/O at the same time in at most this many percent of the pressure window (the 'full' line of the kernel, --max-io-pressure is the 'some' line). Zero means that it is not checked."`
	MaxMemoryFullPressure float64       `long:"max-memory-full-pressure" description:"With the pressure metric: start if every task that had something to do was waiting for memory at the same time in at most this many percent of the pressure window (the 'full' line of the kernel, --max-memory-pressure is the 'some' line). Zero means that it is not checked."`
	PressureWindow        time.Duration `long:"pressure-window" description:"With the pressure metric: the time over which pressure is measured, and also the time between two measurements" default:"5s"`
	CalmWindows           uint          `long:"calm-windows" default:"1" description:"With the pressure metric: start when the pressure was at or below the limits in this many pressure windows in a row"`
	MinAvailableMemory    Size          `long:"min-available-memory" description:"Start only when at least this much memory is available (MemAvailable on Linux). It is checked at every measurement, with every metric. A number of bytes, or a number with a K, M, G or T suffix (1K = 1024 bytes), like 500M or 2G. Zero means that it is not checked."`
	MinGap                time.Duration `long:"min-gap" description:"The shortest time between two wait2calm instances that let their caller go on this host. Only one of the instances that use the same gap file measures at a time, and it starts measuring when this much time has passed since the previous one finished. Zero disables this function."`
	GapFile               string        `long:"gap-file" description:"The file shared by the instances that keep --min-gap between each other. The default is /run/lock/wait2calm.gap, or wait2calm.gap in the temporary directory for users who cannot write /run/lock."`
}
