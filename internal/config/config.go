package config

import (
	"time"
)

type Opts struct {
	Verbose             bool          `short:"v" long:"verbose" description:"Show verbose information"`
	Debug               bool          `short:"d" long:"debug" description:"Show debug information"`
	ShowVersion         bool          `long:"version" description:"Show version information and exit"`
	WaitBefore          time.Duration `short:"b" long:"random-wait-before" description:"Max. random wait before first measurement, default is 15s" default:"10s"`
	WaitAfter           time.Duration `short:"a" long:"random-wait-after" description:"Max. random wait after first measurement, default is 15s" default:"10s"`
	LoadType            uint          `short:"t" long:"load-type" description:"Load average type, can be 1=load1,5=load5,15=load15" default:"1"`
	MeasurementInterval time.Duration `short:"m" long:"measurement-interval" description:"Interval between measurements, default is 10s" default:"10s"`
	ImmediateStartBelow float64       `short:"i" long:"immediate-start-below" description:"Immediately start below this load value"`
	DelayedStartBelow   float64       `short:"l" long:"delayed-start-below" description:"Start if two subsequent loads are below this value"`
	DoNotWaitAfter      time.Duration `long:"do-not-wait-after" description:"Do not wait inside the loop after this amount of time, regardless of the load average. A non-positive value disables this function. Resolution is 100msec."`
	SuccessOnTimeout    bool          `long:"success-on-timeout" description:"Return with zero exit code, even if timed out on --do-not-wait-after"`
	Metric              string        `short:"M" long:"metric" choice:"load" choice:"pressure" choice:"auto" default:"load" description:"What to measure: the load average (load), the pressure stall information of the Linux kernel (pressure), or pressure when the kernel has it and load otherwise (auto)"`
	MaxCPUPressure      float64       `long:"max-cpu-pressure" description:"With the pressure metric: start if tasks were waiting for a CPU in at most this many percent of the pressure window. Zero means that CPU pressure is not checked."`
	MaxIOPressure       float64       `long:"max-io-pressure" description:"With the pressure metric: start if tasks were waiting for I/O in at most this many percent of the pressure window. Zero means that I/O pressure is not checked."`
	MaxMemoryPressure   float64       `long:"max-memory-pressure" description:"With the pressure metric: start if tasks were waiting for memory in at most this many percent of the pressure window. Zero means that memory pressure is not checked."`
	PressureWindow      time.Duration `long:"pressure-window" description:"With the pressure metric: the time over which pressure is measured, and also the time between two measurements" default:"5s"`
	MinGap              time.Duration `long:"min-gap" description:"The shortest time between two wait2calm instances that let their caller go on this host. Only one of the instances that use the same gap file measures at a time, and it starts measuring when this much time has passed since the previous one finished. Zero disables this function."`
	GapFile             string        `long:"gap-file" description:"The file shared by the instances that keep --min-gap between each other. The default is /run/lock/wait2calm.gap, or wait2calm.gap in the temporary directory for users who cannot write /run/lock."`
}
