package signal

import (
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
)

var exitCode int = 0
var sigs = make(chan os.Signal, 1)
var stopRequested uint32 = 0
var exitCodeOnce sync.Once
var stopped = make(chan struct{})

// Stop asks the main loop to exit with the given exit code. The first call sets the exit code: when a signal
// arrives after the program has decided how it ends (or the other way round), the first one wins.
func Stop(code uint32) {
	exitCodeOnce.Do(func() {
		exitCode = int(code)
		atomic.StoreUint32(&stopRequested, 1)
		close(stopped)
	})
}

// Wait returns when Stop has been called
func Wait() {
	<-stopped
}

func IsStopping() bool {
	return atomic.LoadUint32(&stopRequested) > 0
}

func Exit() {
	os.Exit(exitCode)
}

func SetupSignalHandler() {
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go exitOnSignal()
}

func exitOnSignal() {
	sig := <-sigs
	slog.Warn("Exit on signal.", "signal", sig.String())
	Stop(1)
}
