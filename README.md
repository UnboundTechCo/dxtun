# dxtun

[![CI](https://github.com/UnboundTechCo/dxtun/actions/workflows/ci.yml/badge.svg)](https://github.com/UnboundTechCo/dxtun/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/UnboundTechCo/dxtun.svg)](https://pkg.go.dev/github.com/UnboundTechCo/dxtun)
[![Licence: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**A tunnel engine for VPN apps, in Go.** It takes the packets of every app from
the VPN interface and sends each connection where it belongs: through your
proxy, around the VPN, or straight back with a clear "no".

```mermaid
flowchart LR
    apps["Apps"] --> vpn["VPN interface"] --> dxtun(["dxtun"])
    dxtun -- "everything else" --> proxy["your SOCKS5 proxy"] --> world["Internet"]
    dxtun -- "split tunnel, home network" --> world
    dxtun -- "what can't work" --> no["refused at once"]
```

You bring the part that talks to your server: Xray, `ssh -D`, or anything else
that listens as a SOCKS5 proxy. dxtun does the rest, as a library for Android,
iOS, macOS, Linux and Windows.

> **Experimental.** dxtun passes its tests on every system below, and we are
> trying it on real phones now. The API may still change. We build it for
> [Defyx VPN](https://github.com/UnboundTechCo/defyxVPN), an app for places where
> the internet is censored.

## What you get

- **A split tunnel** by domain, address range, country and program: all but these,
  or only these. When DNS doesn't tell whose a connection is, dxtun reads the name
  from its first bytes (TLS, HTTP, QUIC).
- **A fast "no" instead of a long wait.** What can't work is refused at once, so
  apps go on with what does: from IPv6 to IPv4, from QUIC to TCP.
- **DNS through the tunnel.** Lookups go through your proxy, and the local network
  doesn't see them. On Windows filters block the ones that would leave beside the
  tunnel.
- **UDP for calls and games.** One socket of an app keeps one way out, whoever it
  talks to.
- **Light enough for a phone.** Idle connections hold no buffers, and nothing runs
  while nothing happens. With little memory left it closes connections that nobody
  needs any more, and new ones wait a moment, before the system ends the whole VPN.
- **No surprises.** No global state. A bug ends the tunnel, not your app. `Close`
  returns within 5 seconds and leaves nothing behind. It never reconnects by
  itself, and its log never names a site.

## Try it on Linux

Any SOCKS5 proxy on the computer will do. Here it is `ssh`:

```sh
git clone https://github.com/UnboundTechCo/dxtun && cd dxtun
go build -o build/ ./examples/desktop

ssh -N -D 1080 you@your-server                        # in one terminal
sudo ./build/desktop -proxy 127.0.0.1:1080 -own ssh   # in another
```

All traffic of the computer now goes through your server, until you press Ctrl+C.
Add `-around example.com` to leave out a site. Sit at the computer for this: if you
are logged in to it over SSH, that connection is taken too.

<details>
<summary>On Windows</summary>

The same program needs the driver [wintun](https://www.wintun.net) beside it, which
the second line fetches from its makers. Start it in a terminal that was opened as
administrator.

```sh
go build -o build/ ./examples/desktop
go run ./tools/wintun build
build\desktop.exe -proxy 127.0.0.1:1080 -own ssh
```

</details>

## Use it in your app

```sh
go get github.com/UnboundTechCo/dxtun@latest
```

On Android, iOS and macOS your app opens the VPN interface and hands over its
descriptor:

```go
opened, err := device.Borrow(descriptor) // from VpnService or NEPacketTunnelProvider
if err != nil {
	return err
}
tunnel, err := dxtun.Start(dxtun.Config{
	Device: opened,
	// As the interface has them.
	MTU: 1500,
	DNS: []netip.Addr{netip.MustParseAddr("172.18.0.2")},
	// Your SOCKS5 proxy, and the DNS server to ask through it.
	Proxy:    netip.MustParseAddrPort("127.0.0.1:1080"),
	Resolver: netip.MustParseAddrPort("1.1.1.1:53"),
	// Android: keeps the engine's own connections out of the VPN. protect calls
	// VpnService.protect. Other systems don't need it.
	Prepare: func(_ string, socket uintptr) error { return protect(int(socket)) },
})
```

On Linux and Windows `desktop.Start` opens the interface too, and leads the traffic
of the whole computer into it: see [examples/desktop](examples/desktop/main.go). Do
your users play games on Windows? Then set `Ahead` in `adapter.Options`. All of the
rest is in the [reference](https://pkg.go.dev/github.com/UnboundTechCo/dxtun).

## Where it stands

| System | Who opens the interface | Tested so far |
|---|---|---|
| Android | your app | in our app on an Android 16 emulator, under load. Real phones: under way |
| iOS, iPadOS, macOS | your app | all tests in memory, on a Mac. No results from devices yet |
| Linux, from kernel 4.17 | dxtun or you | on a real one, with every way that traffic can take |
| Windows, x64 | dxtun | on a real one (Server 2025), and all tests in memory on Windows 11 |

What it doesn't do: it has no VPN protocol and no encryption of its own, that is
your proxy's part. Apps get no IPv6 through the tunnel. More under
[Known limits](docs/design.md#known-limits).

With packets of 4064 bytes one connection gets 10 Gbit/s down and 11 Gbit/s up on an
Apple M4, with the test's own apps and proxy on the same processor:
[all numbers](docs/performance.md).

## Help us

You need no device and no special rights: the tests play the phone, the proxy and
the internet in memory. `go test ./...` takes a minute.

Good places to start:

- the issues with the label
  [good first issue](https://github.com/UnboundTechCo/dxtun/labels/good%20first%20issue)
- **your device**: [try it](CONTRIBUTING.md#try-it-on-a-device) on a phone or a strange
  network, or [test it](docs/real-computers.md) on a Linux or Windows computer, and tell
  us what happens
- **your knowledge**: IPv6 through the tunnel, an interface for macOS and BSD, speed
  with many connections

[CONTRIBUTING](CONTRIBUTING.md) says how to go about it, the [design](docs/design.md)
how it is built and why, and the [requirements](docs/requirements.md) what it must
do. Found a security problem? Please [report it privately](SECURITY.md).

## Licence

[MIT](LICENSE). It covers the code, not the names and logos of Defyx and
UnboundTech. The libraries that dxtun uses keep their own licences: gVisor and
netlink have Apache-2.0, Go's own BSD, and WireGuard's for Windows MIT. The driver
`wintun.dll` isn't part of this repository and has
[terms of its own](docs/design.md#windows-and-linux).
