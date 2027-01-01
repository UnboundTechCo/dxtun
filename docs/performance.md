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

## Games, on Windows

Measured in memory on 31 December 2026 on a Ryzen 5 3600 with Windows 11 and Go
1.27.5. In a match an app sends 128 datagrams a second to a server and gets each one
back. The times are for the whole way there and back, through the tunnel, the test's
proxy and its apps: for half of the datagrams, and for 95 of 100.

| | before | now |
|---|---|---|
| A match alone | 0.14 and 0.22 ms | 0.14 and 0.20 ms |
| Beside a download with 8 Gbit/s | 0.95 and 1.4 ms | 0.95 and 1.3 ms |
| Beside a program that needs every processor | 9 and 27 ms | 0.15 and 0.31 ms with `Options.Ahead` |
| Beside an app outside the tunnel that sends more than the network card takes | 0.84 and 15 ms | 0.18 and 0.34 ms |
| Video, 60 frames a second of 60 KB (29 Mbit/s) | nothing lost | nothing lost |
| Video with frames of 120 KB (58 Mbit/s) | 32% lost | nothing lost |
| Video with frames of 480 KB (230 Mbit/s) | 53% lost | nothing lost |
| 500 servers asked at once from one socket | 65 are asked | all are asked |

- No match lost a datagram, before or now.
- With a core that is a program of its own (Xray), a match beside a program that needs
  every processor takes 12 and 34 ms. When only the tunnel's program is ahead it is 8
  and 23 ms, and when both are 0.28 and 0.35 ms.
- The numbers of the network card are from a real one with 100 Mbit/s, and the last
  line is from `TestAListOfServers`. All others again, in about 40 seconds:
  `DXTUN_MEASURE=1 go test -run TestMeasureGames -v .`
- Downloads and uploads are as fast as before, and idle connections take as much
  memory.
- On Linux, in WSL on the same computer, a busy program doesn't hold up a match: 0.09
  and 0.21 ms. But video still loses 3% with frames of 120 KB, and 32% with 480 KB.

## The memory of an iPhone

An iPhone ends a VPN extension that takes more than 50 MB, and that counts the
whole process: dxtun, your proxy and everything else in it. So `Config.Small`
keeps the buffers small, and `Config.Left` tells dxtun how much is left. With
less than 12 MB it ends connections that nobody needs any more, and apps open
them again when they do. With less than 6 MB new ones wait.

The hardest case is a browser that opens many sites in the same moment. This is
Xray with TLS as the proxy, on a Mac that counts like an iPhone, with a server
50 ms away:

| Sites at once | The rest of the process | Most memory | Without the waiting | All were there after |
|---|---|---|---|---|
| 40 | nothing | 24 MB | 24 MB | 0.4 seconds |
| 174 | nothing | 36 MB | 36 MB | 0.9 seconds |
| 500 | nothing | 43 MB | 65 MB | 6 seconds |
| 40 | 15 MB | 39 MB | 39 MB | 0.4 seconds |
| 174 | 15 MB | 43 MB | 50 MB | 5 seconds |
| 500 | 15 MB | 46 MB | 80 MB | 21 seconds |

So what else runs in the process counts as much as the connections: keep it
small. The memory doesn't creep up when it happens again: beside 15 MB of others,
174 sites took 43 MB each of five times in the same process.

**If you measure it on a Mac:** there, but not on an iPhone, Go locks the signal
stack of each thread. From then on macOS ignores what Go gives back in the same
region of memory. In our tests that looked like 12 MB that never came back. A
function `mlock` of your own that does nothing, in the C code of the test program,
prevents it.

**A real iPhone hasn't confirmed this yet.** If you can, please
[tell us what you see](../CONTRIBUTING.md#try-it-on-a-device).
