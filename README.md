# wait2calm

[![Build](https://github.com/nagylzs/wait2calm/actions/workflows/build.yml/badge.svg?branch=main)](https://github.com/nagylzs/wait2calm/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/nagylzs/wait2calm)](https://github.com/nagylzs/wait2calm/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/nagylzs/wait2calm)](go.mod)
[![License](https://img.shields.io/github/license/nagylzs/wait2calm)](LICENSE)

Waits until the host has calmed down, then exits, so that the next command starts on a quiet machine.

```bash
wait2calm --metric=pressure --max-cpu-pressure 20 --max-io-pressure 20 --do-not-wait-after 15m && ./start-server.sh
```

![The wait2calm panel while it measures](docs/panel.png)

Put it in front of anything that is heavy to start: an application server, a build, a backup, a batch job. It
is made for deploy scripts and scheduled jobs, where several heavy programs may be started on the same host at
about the same time.

* **Two ways to measure**: the load average, or the pressure stall information (PSI) of the Linux kernel, which
  follows the real load within seconds and means the same on every host.
* **Further conditions**: a minimum of available memory, and several calm measurements in a row.
* **Made for several instances at once**: random waits spread them out, and with `--min-gap` they go one by
  one, so each one already sees the load of what the previous one started.
* **A timeout**: with `--do-not-wait-after` it always ends, and the exit code tells what happened.
* **Shows what it is doing**: an animated panel on a terminal, plain log lines everywhere else.

## Contents

* [Installation](#installation)
* [How it works](#how-it-works)
* [Measuring the load average](#measuring-the-load-average)
* [Measuring pressure](#measuring-pressure)
* [Available memory](#available-memory)
* [Minimum gap between instances](#minimum-gap-between-instances)
* [Output](#output)
* [Exit codes](#exit-codes)
* [Command line options](#command-line-options)
* [Platforms](#platforms)
* [License](#license)

## Installation

Download the package of your system from the
[latest release](https://github.com/nagylzs/wait2calm/releases/latest), and unpack it. wait2calm is one static
binary, it needs nothing else on the host:

```bash
tar -xzf wait2calm-v1.0.0-linux-amd64.tar.gz
sudo cp wait2calm-v1.0.0-linux-amd64/wait2calm /usr/local/bin/
wait2calm --version
```

`SHA256SUMS` in the release has the checksums of the packages.

Or install it with Go 1.26 or newer:

```bash
go install github.com/nagylzs/wait2calm/cmd/wait2calm@latest
```

Or build it from the source, into `dist/<os>/<arch>/wait2calm`:

```bash
scripts/build.sh        # for this machine
scripts/build.sh all    # for every supported system
scripts/package.sh      # the packages of a release, into dist/release
```

## How it works

1. It waits a random time, at most `--random-wait-before`. Instances started at the same moment do not measure
   at the same moment.
2. With `--min-gap`: it waits until no other instance is measuring on the host, and until the gap has passed
   since the previous one finished. See [Minimum gap between instances](#minimum-gap-between-instances).
3. It measures in a loop until the host is calm: the [load average](#measuring-the-load-average) by default, or
   [pressure](#measuring-pressure) with `--metric=pressure`.
4. It waits a random time again, at most `--random-wait-after`, and exits with code 0.

`--do-not-wait-after` limits the whole run, the waits of steps 1, 2 and 4 included. When that much time has
passed since the start, wait2calm exits with code 1, or with code 0 if `--success-on-timeout` is given. Use the
second one when the caller should go on anyway, only later.

Times are given as Go durations: `500ms`, `30s`, `15m`, `1h30m`.

## Measuring the load average

This is the default (`--metric=load`). At every measurement wait2calm reads the 1, 5 or 15 minute load average
(`--load-type`), and

* it starts at once if the value is at or below `--immediate-start-below`,
* it starts if the value is below `--delayed-start-below` at two measurements in a row,
* otherwise it waits `--measurement-interval`, and measures again.

```console
$ wait2calm -v -b 5s -a 5s -i 2 -l 6 --do-not-wait-after 15m
Dec 18 13:46:27.573 INF Wait before first measurement max=5.00s actual=4.86s
Dec 18 13:46:32.451 INF Delayed start (first measurement) load=3.06 delayed-start-below=6
Dec 18 13:46:32.451 INF Wait before next measurement measurement-interval=10.00s elapsed=4.88s
Dec 18 13:46:42.486 INF Delayed start (second measurement) load=2.67 delayed-start-below=6
Dec 18 13:46:42.486 INF Wait after calm down max=5.00s actual=4.35s
Dec 18 13:46:46.856 INF Calmed down!
```

The load average works on every supported system, but it has two weaknesses:

* It is a moving average over a minute or more, so it follows the real load slowly. Half a minute after a burst
  starts it shows about 40% of it, and it stays high just as long after the burst is over.
* Its value depends on the number of CPUs: 6 is an overload with 4 CPUs, and nothing with 32. The limits have
  to be chosen for each host.

## Measuring pressure

`--metric=pressure` uses the [pressure stall information](https://docs.kernel.org/accounting/psi.html) of the
Linux kernel (`/proc/pressure`): the percentage of the time in which tasks were stalled, waiting for a CPU, for
I/O or for memory. It tells directly whether the host has more work than it can do, and the same limit means the
same on every host.

wait2calm measures it over a short window (`--pressure-window`, 5 seconds by default), from two readings of the
total stall time. The window is also the time between two measurements.

Give a limit, in percent, to everything that should be checked. The loop ends when each of them was at or below
its limit in the last window.

| Option | The percentage of the window in which |
|---|---|
| `--max-cpu-pressure` | at least one task was waiting for a CPU |
| `--max-io-pressure` | at least one task was waiting for I/O |
| `--max-memory-pressure` | at least one task was waiting for memory |
| `--max-io-full-pressure` | every task that had something to do was waiting for I/O at the same time |
| `--max-memory-full-pressure` | every task that had something to do was waiting for memory at the same time |

The first three are the `some` line of the kernel, the last two are the `full` line: the time in which the host
did no work at all. That is a small number on a healthy host, a few percent of it already means trouble.

One calm window can be a pause between two bursts. With `--calm-windows N` the loop ends only after N windows in
a row that were at or below the limits; a window over a limit starts the count again.

The load options (`--load-type`, `--measurement-interval`, `--immediate-start-below`, `--delayed-start-below`)
are not used with this metric.

```console
$ wait2calm -v -b 0s -a 0s --metric=pressure --max-cpu-pressure 20 --max-io-pressure 20 --do-not-wait-after 15m
Dec 18 13:47:54.888 INF Do not start yet, pressure is high cpu="67.1% (max 20%)" io="0.1% (max 20%)" window=5.04s elapsed=5.04s
Dec 18 13:47:59.906 INF Do not start yet, pressure is high cpu="26.6% (max 20%)" io="0.1% (max 20%)" window=5.02s elapsed=10.06s
Dec 18 13:48:04.917 INF Start, pressure is low cpu="0.3% (max 20%)" io="0.1% (max 20%)" window=5.01s
Dec 18 13:48:04.917 INF Calmed down!
```

### Hosts without pressure stall information

Pressure stall information needs Linux 4.20 or newer, with PSI enabled (`cat /proc/pressure/cpu` shows it; some
distributions need the `psi=1` kernel parameter). Without it

* `--metric=pressure` is an error (exit code 2),
* `--metric=auto` measures the load average instead, with the load options.

So one command line can serve every host, with both sets of options:

```bash
wait2calm --metric=auto --max-cpu-pressure 20 --max-io-pressure 20 -i 6 -l 10 --do-not-wait-after 15m
```

## Available memory

`--min-available-memory` adds a condition to the loop, with every metric: at the measurement there must be at
least this much memory available (what programs can still get without swapping, `MemAvailable` on Linux).
Memory pressure only shows that the host is already short of memory; this tells it before a program that
needs a known amount is started.

The value is a number of bytes, or a number with a `K`, `M`, `G` or `T` suffix (1K = 1024 bytes): `500M`, `2G`,
`1.5G`. A measurement with too little memory does not start, and it counts neither as a calm window, nor as the
first measurement of a delayed start.

```console
$ wait2calm -v -b 0s -a 0s --metric=pressure --max-cpu-pressure 20 --calm-windows 2 --min-available-memory 2G
Dec 18 13:46:06.853 INF Do not start yet, waiting for more calm windows cpu="0.2% (max 20%)" available-memory="20.95G (min 2G)" window=5.02s calm-windows="1 of 2" elapsed=5.02s
Dec 18 13:46:11.872 INF Start, pressure is low cpu="0.2% (max 20%)" available-memory="20.95G (min 2G)" window=5.02s calm-windows="2 of 2"
Dec 18 13:46:11.872 INF Calmed down!
```

## Minimum gap between instances

When several instances wait on the same host at the same time (for example before starting several application
servers), they all measure a calm host, and they all let their caller start at the same moment: the load of
what one of them started is not there yet when the others measure. The random waits make this less likely, but
they do not prevent it.

With `--min-gap` the instances on a host go one by one. They share a file (`--gap-file`):

* only the instance that holds the lock of the file measures, the others wait for it,
* before it exits, it writes the time into the file,
* the next one starts measuring when `--min-gap` has passed since that time, so it already sees the load of
  what the previous one started.

Choose the gap so that the program started by the caller is already working by the end of it. Every instance
that should keep the gap needs the option (the gaps may differ, each instance waits for its own), and they must
use the same file. The lock is released when the instance exits, whatever way it ends.

The default gap file is `/run/lock/wait2calm.gap`. Users who cannot write `/run/lock` get `wait2calm.gap` in
the temporary directory instead, so they keep the gap between each other, but not with root.

```console
$ wait2calm -v -b 0s -a 0s --metric=pressure --max-cpu-pressure 20 --min-gap 15s
Dec 18 13:01:43.945 INF Another instance is measuring on this host, waiting for it gap-file=/run/lock/wait2calm.gap
Dec 18 13:01:49.960 INF Wait for the gap after the previous instance min-gap=15.00s remaining=15.00s gap-file=/run/lock/wait2calm.gap
Dec 18 13:02:09.974 INF Start, pressure is low cpu="0.4% (max 20%)" window=5.00s
Dec 18 13:02:09.974 INF Calmed down!
```

## Output

The panel and the log lines go to the standard error. Nothing is written to the standard output while
wait2calm waits.

### The panel

On a terminal wait2calm shows an animated panel (the picture at the top of this page), also without
`--verbose`:

* There is a row for every wait that the options ask for: the random wait before, the gap, the time until the
  next measurement, the random wait after. The last row shows how much of `--do-not-wait-after` has passed.
* Every measured value has a bar. The vertical line on it is the limit, and the bar is twice as long as the
  limit. It is green when the value lets the caller start, and red when it does not. A load average that is
  below `--delayed-start-below`, but needs a second such measurement, is yellow; the bar of the load average has
  two lines, `--immediate-start-below` and `--delayed-start-below`.
* The small chart at the end of the row shows how the value changed lately.
* With `--verbose` the log lines scroll above the panel.

The values are read a few times a second for the panel, but only the measurements decide (the end of the "next
check" row). The pressure shown is the pressure over the last `--pressure-window`, so at a measurement it is the
measured value.

When the program ends, one row stays on the terminal in place of the panel:

![The row that stays on the terminal](docs/done.png)

While the panel is shown, the terminal does not echo the keys; what is typed goes to the next program. The
colors are the 16 basic colors of the terminal, so they follow its color scheme.

### Log lines

There is no panel, only log lines, when

* the standard error is not a terminal (a pipe, a file, a service), or `TERM` is `dumb`,
* wait2calm runs in the background (`wait2calm ... &`),
* `--plain` is given.

Warnings and errors are always printed. `--verbose` adds every measurement and decision, as in the examples of
this page. The lines have colors on a terminal, unless `--plain` is given or `NO_COLOR` is set.

Use `--plain` when there is a terminal, but the output is kept as text: for example when wait2calm runs
through `ssh -t`, and the caller stores what it prints. The panel writes about 0.6 kilobytes of escape sequences
a second.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | The host has calmed down. Also a timeout, with `--success-on-timeout`. |
| 1 | Timeout (`--do-not-wait-after`), or the program was interrupted (SIGINT, SIGTERM). |
| 2 | Any other error: a command line that cannot be parsed, an option value that is out of range, no pressure stall information with `--metric=pressure`, a gap file that cannot be opened, and so on. |

```console
$ wait2calm -v -b 0s -m 5s -i 0.01 -l 0.02 --do-not-wait-after 12s; echo "exit code: $?"
Dec 18 13:46:11.877 INF Do not start yet load=4.27 delayed-start-below=0.02
Dec 18 13:46:11.877 INF Wait before next measurement measurement-interval=5.00s elapsed=159.86µs
Dec 18 13:46:16.894 INF Do not start yet load=3.93 delayed-start-below=0.02
Dec 18 13:46:16.894 INF Wait before next measurement measurement-interval=5.00s elapsed=5.02s
Dec 18 13:46:21.909 INF Do not start yet load=3.62 delayed-start-below=0.02
Dec 18 13:46:21.909 INF Wait before next measurement measurement-interval=5.00s elapsed=10.03s
Dec 18 13:46:23.915 WRN Do not wait anymore --do-not-wait-after=12.00s elapsed=12.04s
exit code: 1
```

## Command line options

```
Usage:
  wait2calm [OPTIONS]

Application Options:
  -v, --verbose                     Print what is measured and what is decided
  -d, --debug                       Show debug information
      --version                     Show version information and exit
      --plain                       Do not show the animated panel on a
                                    terminal. The output is then the same as
                                    without a terminal: log lines without
                                    colors (see --verbose), which read well in
                                    a plain text log.
  -b, --random-wait-before=         The longest random wait before the first
                                    measurement (default: 10s)
  -a, --random-wait-after=          The longest random wait after the host has
                                    calmed down (default: 10s)
  -t, --load-type=                  With the load metric: which load average to
                                    measure, 1, 5 or 15 (minutes) (default: 1)
  -m, --measurement-interval=       With the load metric: the time between two
                                    measurements (default: 10s)
  -i, --immediate-start-below=      With the load metric: start at once when
                                    the load average is at or below this value
  -l, --delayed-start-below=        With the load metric: start when the load
                                    average is below this value at two
                                    measurements in a row
      --do-not-wait-after=          Stop waiting when this much time has passed
                                    since the start, whatever is measured (a
                                    timeout). Zero means no limit. Resolution
                                    is 100 ms.
      --success-on-timeout          Exit with code 0 also when
                                    --do-not-wait-after has passed
  -M, --metric=[load|pressure|auto] What to measure: the load average (load),
                                    the pressure stall information of the Linux
                                    kernel (pressure), or pressure when the
                                    kernel has it and load otherwise (auto)
                                    (default: load)
      --max-cpu-pressure=           With the pressure metric: start if tasks
                                    were waiting for a CPU in at most this many
                                    percent of the pressure window. Zero means
                                    that CPU pressure is not checked.
      --max-io-pressure=            With the pressure metric: start if tasks
                                    were waiting for I/O in at most this many
                                    percent of the pressure window. Zero means
                                    that I/O pressure is not checked.
      --max-memory-pressure=        With the pressure metric: start if tasks
                                    were waiting for memory in at most this
                                    many percent of the pressure window. Zero
                                    means that memory pressure is not checked.
      --max-io-full-pressure=       With the pressure metric: start if every
                                    task that had something to do was waiting
                                    for I/O at the same time in at most this
                                    many percent of the pressure window (the
                                    'full' line of the kernel,
                                    --max-io-pressure is the 'some' line). Zero
                                    means that it is not checked.
      --max-memory-full-pressure=   With the pressure metric: start if every
                                    task that had something to do was waiting
                                    for memory at the same time in at most this
                                    many percent of the pressure window (the
                                    'full' line of the kernel,
                                    --max-memory-pressure is the 'some' line).
                                    Zero means that it is not checked.
      --pressure-window=            With the pressure metric: the time over
                                    which pressure is measured, and also the
                                    time between two measurements (default: 5s)
      --calm-windows=               With the pressure metric: start when the
                                    pressure was at or below the limits in this
                                    many pressure windows in a row (default: 1)
      --min-available-memory=       Start only when at least this much memory
                                    is available (MemAvailable on Linux). It is
                                    checked at every measurement, with every
                                    metric. A number of bytes, or a number with
                                    a K, M, G or T suffix (1K = 1024 bytes),
                                    like 500M or 2G. Zero means that it is not
                                    checked.
      --min-gap=                    The shortest time between two wait2calm
                                    instances that let their caller go on this
                                    host. Only one of the instances that use
                                    the same gap file measures at a time, and
                                    it starts measuring when this much time has
                                    passed since the previous one finished.
                                    Zero disables this function.
      --gap-file=                   The file shared by the instances that keep
                                    --min-gap between each other. The default
                                    is /run/lock/wait2calm.gap, or
                                    wait2calm.gap in the temporary directory
                                    for users who cannot write /run/lock.

Help Options:
  -h, --help                        Show this help message
```

## Platforms

| System | Architectures | Load average | Pressure | Available memory |
|---|---|---|---|---|
| Linux | 386, amd64, arm, arm64 | yes | yes, with Linux 4.20 or newer and PSI enabled | yes |
| macOS | amd64, arm64 | yes | no (`--metric=auto` uses the load average) | yes |
| FreeBSD, OpenBSD | 386, amd64, arm, arm64 | yes | no (`--metric=auto` uses the load average) | yes |
| Windows | not supported | | | |

Every push is built and tested on Linux and on macOS. The binaries for FreeBSD and OpenBSD are built, but not
tested.

## License

[Apache License 2.0](LICENSE)
