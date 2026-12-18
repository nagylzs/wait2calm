
# Wait2Calm

This is a simple utility that waits until the computer calms down. 

* You can use this before starting a CPU-hungry application.
* You can add random delays, it is useful when multiple `wait2calm` instances are running in parallel.

This is how it works:

1. wait a random amount of time, maximum wait is given by `--random-wait-before`
2. with `--min-gap`: wait until no other instance is measuring on the host, and until the gap has passed since
   the previous one finished (see [Minimum gap](#minimum-gap-between-instances))
3. then start a loop. In each iteration:
   1. measure the load average (1, 5 or 15 minute, specified by `--load-type`)
   2. if the value is below `--immediate-start-below` then break the loop
   3. if the value is below `--delayed-start-below` in two consecutive iterations, then break the loop
   4. if the loop stated more than `--do-not-wait-after` ago, then break the cycle
   5. wait `--measurement-interval` before starting the next cycle
4. wait a random amount of time, maximum wait is given by `--random-wait-after`

Note: `--do-not-wait-after` also affects steps 1, 2 and 4.

With `--metric=pressure` step 3 measures pressure instead of the load average, see
[Pressure instead of load average](#pressure-instead-of-load-average).

## Pressure instead of load average

The load average is a moving average over a minute or more, so it follows the real load slowly: half a minute
after a burst starts it shows about 40% of it, and it stays high just as long after the burst is over. Its value
also depends on the number of CPUs: 6 is an overload with 4 CPUs, and nothing with 32.

`--metric=pressure` uses the [pressure stall information](https://docs.kernel.org/accounting/psi.html) of the
Linux kernel (`/proc/pressure`) instead: the percentage of the time in which some tasks were stalled, waiting
for a CPU, for I/O or for memory. It tells directly if the host has more work than it can do, the same limit
means the same on every host, and wait2calm measures it over a short window (`--pressure-window`, 5 seconds by
default), from two readings of the total stall time.

Give a limit to each resource that should be checked: `--max-cpu-pressure`, `--max-io-pressure`,
`--max-memory-pressure`, in percent. The loop ends when every one of them was at or below its limit in the last
window. The window is also the time between two measurements; `--load-type`, `--measurement-interval`,
`--immediate-start-below` and `--delayed-start-below` are not used.

Pressure stall information needs Linux 4.20 or newer, with PSI enabled (`cat /proc/pressure/cpu` shows it).
Without it `--metric=pressure` is an error (exit code 2), and `--metric=auto` uses the load average with the
load options, so a command line can have both sets of options:

```bash
wait2calm -v --metric=auto --max-cpu-pressure 20 --max-io-pressure 20 -i 6 -l 10 --do-not-wait-after 900s

Dec 18 13:01:22.882 INF Do not start yet, pressure is high cpu="94.2% (max 20%)" io="0.0% (max 20%)" window=3.03s elapsed=3.03s
Dec 18 13:01:31.930 INF Do not start yet, pressure is high cpu="26.5% (max 20%)" io="0.0% (max 20%)" window=3.01s elapsed=12.08s
Dec 18 13:01:34.937 INF Start, pressure is low cpu="0.2% (max 20%)" io="0.0% (max 20%)" window=3.01s
Dec 18 13:01:34.937 INF Calmed down!
```

## Minimum gap between instances

When several instances wait on the same host at the same time (for example before starting several application
servers), they all measure a calm host and they all let their caller start at the same moment: the load of
what one of them started is not there yet when the others measure. The random waits make this less likely, but
they do not prevent it.

With `--min-gap` the instances on a host go one by one. They share a file (`--gap-file`; by default
`/run/lock/wait2calm.gap`, or `wait2calm.gap` in the temporary directory for users who cannot write `/run/lock`):

* only the instance that holds the lock of the file measures, the others wait for it
* before it exits, it writes the time into the file
* the next one starts measuring when `--min-gap` has passed since that time, so it already sees the load of
  what the previous one started

Choose the gap so that the program started by the caller is already working by the end of it. Every instance
that should keep the gap needs the option (the gap may differ, each one waits for its own), and they must use
the same file. The lock is released when the instance exits, whatever way it ends.

```bash
wait2calm -v -b 0s -a 0s --metric=pressure --max-cpu-pressure 20 --min-gap 15s

Dec 18 13:01:43.945 INF Another instance is measuring on this host, waiting for it gap-file=/run/lock/wait2calm.gap
Dec 18 13:01:49.960 INF Wait for the gap after the previous instance min-gap=15.00s remaining=15.00s gap-file=/run/lock/wait2calm.gap
Dec 18 13:02:09.974 INF Start, pressure is low cpu="0.4% (max 20%)" window=5.00s
Dec 18 13:02:09.974 INF Calmed down!
```

## Command line options

```
Usage:
  wait2calm [OPTIONS]

Application Options:
  -v, --verbose                     Show verbose information
  -d, --debug                       Show debug information
      --version                     Show version information and exit
  -b, --random-wait-before=         Max. random wait before first measurement,
                                    default is 15s (default: 10s)
  -a, --random-wait-after=          Max. random wait after first measurement,
                                    default is 15s (default: 10s)
  -t, --load-type=                  Load average type, can be
                                    1=load1,5=load5,15=load15 (default: 1)
  -m, --measurement-interval=       Interval between measurements, default is
                                    10s (default: 10s)
  -i, --immediate-start-below=      Immediately start below this load value
  -l, --delayed-start-below=        Start if two subsequent loads are below
                                    this value
      --do-not-wait-after=          Do not wait inside the loop after this
                                    amount of time, regardless of the load
                                    average. A non-positive value disables this
                                    function. Resolution is 100msec.
      --success-on-timeout          Return with zero exit code, even if timed
                                    out on --do-not-wait-after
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
      --pressure-window=            With the pressure metric: the time over
                                    which pressure is measured, and also the
                                    time between two measurements (default: 5s)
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

## Exit codes

* 0 - calmed down, or timed out with `--success-on-timeout`
* 1 - timed out on `--do-not-wait-after`
* 2 - other error

## Examples

```bash
wait2calm -v -b 10s -i 0.1 -l 1 --do-not-wait-after 5s-v -b 5s -i 0.1 -l 1 --do-not-wait-after 20s


Jan 31 16:01:45.574 INF Wait before first measurement max=5s actual=2.611179969s
Jan 31 16:01:48.194 INF Delayed start (first measurement) load=0.7 delayed-start-below=1
Jan 31 16:01:48.194 INF Wait before next measurement measurement-interval=10s elapsed=2.620105823s
Jan 31 16:01:58.233 INF Delayed start (second measurement) load=0.6 delayed-start-below=1
Jan 31 16:01:58.234 INF Wait after calm down max=10s actual=1.231541683s
Jan 31 16:01:59.472 INF Calmed down!
```

```bash
-v -b 5s -i 0.1 -l 1 --do-not-wait-after 10s

Jan 31 16:03:14.745 INF Wait before first measurement max=5s actual=2.408857066s
Jan 31 16:03:17.160 INF Do not start load=1.24 delayed-start-below=1
Jan 31 16:03:17.160 INF Wait before next measurement measurement-interval=10s elapsed=2.414654734s
Jan 31 16:03:24.784 WRN Do not wait anymore --do-not-wait-after=10s elapsed=10.039400089s
```
## Building

Tested on linux only. Does not work on windows (because github.com/shirou/gopsutil cannot get load average on Windows).

If you really want to use it under Windows, please contact me, cpu load could possibly be used instead of load average.

```bash
scripts/build.sh # to build for your platform
scripts/build.sh # to build for multiple OS and architectures
```
