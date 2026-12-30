# Performance

These numbers are for comparing one version of dxtun with the next, on the same
computer and with the same test. They are no promise for a phone: the test's own
apps and proxy run in the same process and take their part of the processor and
of the memory.

## In memory, on a Mac

Measured on 30 December 2026 on an Apple M4 with Go 1.27.5, while the computer did
some other work too. The time in brackets is processor time for each Gbit.

| | MTU 1500 | MTU 4064 |
|---|---|---|
| Download, 1 connection | 4.2 Gbit/s (1.1 s) | 10.0 Gbit/s (0.45 s) |
| Download, 8 connections | 2.6 Gbit/s (2.2 s) | 7.5 Gbit/s (0.77 s) |
| Upload, 1 connection | 4.3 Gbit/s (1.1 s) | 11.6 Gbit/s (0.38 s) |
| Upload, 8 connections | 3.3 Gbit/s (1.8 s) | 9.3 Gbit/s (0.68 s) |
| 200 idle TCP connections | 9.4 MB | 6.8 MB |
| 200 idle UDP sockets | 17 MB, of which about 13 MB are the test's own proxy | 17 MB |

- With several connections at once it is slower, since they queue up to write
  packets. That begins far above what a phone's network carries. An output queue
  won about 10% back when we tried it. It is not in: it is one more place where
  data waits, and memory is what an iPhone has least of.
- Again, in about 35 seconds: `DXTUN_MEASURE=1 go test -run TestMeasure -v .`

## On a real Linux and a real Windows

dxtun on its own interface with an MTU of 9000, on GitHub's small machines, which
run the app and the proxy of the test as well. Measured on 27 December 2026.

| | Linux, 1 connection | Linux, 8 | Windows, 1 connection | Windows, 8 |
|---|---|---|---|---|
| Download | 4.9 Gbit/s | 4.8 Gbit/s | 2.8 Gbit/s | 3.6 Gbit/s |
| Upload | 11.0 Gbit/s | 13.9 Gbit/s | 4.2 Gbit/s | 6.0 Gbit/s |

The system tests measure it on every run and want 0.5 Gbit/s at least.

Windows asks three more times when a TCP connection is refused, whoever refuses
it. So an app there learns after 2 seconds what other systems tell it at once.

## The memory of an iPhone

An iPhone ends a VPN extension that takes more than 50 MB, and that counts the
whole process: dxtun, your proxy and everything else in it. So `Config.Small`
keeps the buffers small, and `Config.Left` tells dxtun how much is left. Below
8 MB it ends the connections that were idle longest, and apps open them again
when they need them.

This was tested on a Mac that counts like an iPhone. **It has not been measured
on a real iPhone yet.** If you can, please
[tell us what you see](../CONTRIBUTING.md#try-it-on-a-device).
