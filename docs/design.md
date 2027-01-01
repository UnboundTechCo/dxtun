# Design

How the tunnel of the [requirements](requirements.md) is built, and why. How
fast it is stands in [performance](performance.md).

## The way of a packet

```
apps ──► interface ──► stack ──► rules ──┬─► proxy   SOCKS5, the core
                                         ├─► direct  a socket outside the tunnel
                                         ├─► names   the DNS answers
                                         └─► refuse  reset or "port unreachable"
```

## The parts

| Part | Its one job | Built on |
|---|---|---|
| `dxtun` | The tunnel itself: start, reset, close, and what happens to each connection, lookup and datagram. | the parts below |
| `device` | Read and write packets. Phones and Mac: a copy of the app's descriptor. | `x/sys` (BSD) |
| `stack` | Turn packets into TCP connections and UDP datagrams, and back. | gVisor (Apache-2.0) |
| `rules` | Say where one connection goes, in the fixed order of requirement C. | ours |
| `split` | Match names, addresses, countries and apps. | ours |
| `lists` | Read the signed list of a country ([lists.md](lists.md)). | ours |
| `names` | Answer DNS, and remember which name an address belongs to. | ours, `x/net` (BSD) for the message format |
| `peek` | Read the name of a connection from its first bytes: TLS, HTTP, QUIC. | ours |
| `proxy` | Speak SOCKS5, TCP and UDP. | ours, RFC 1928 |
| `direct` | Open sockets that stay outside the tunnel, and ping from there. | ours |
| `relay` | Move bytes between two connections. | ours |
| `socket` | Read from a socket without holding a buffer while waiting. | ours |
| `task` | Know every goroutine and timer of a tunnel, and catch a bug in one. | ours |
| `clock` | Say how long ago something was, whether the device slept or its clock was set. | ours |
| `adapter` | Windows and Linux: open the interface, lead the system's traffic and lookups into it, and our own sockets around it. | `netlink` (Apache-2.0), WireGuard's `wintun` and `winipcfg` (MIT) |
| `owner` | Windows and Linux: whose connection it is. | `netlink`, `x/sys` |
| `desktop` | Windows and Linux: put `adapter`, `owner` and the tunnel together. | the parts above |

Each part is a package with a small interface and tests of its own. `rules`
knows nothing of sockets, `proxy` nothing of rules.

Two more packages are only for tests: `tunneltest` plays the apps, the core and
the internet in memory, and `system` tests on a real computer.

### Where to look

| You want to change | Look at |
|---|---|
| what goes where | `rules`, then `path.go` |
| how a TCP connection is opened, kept and ended | `connect.go`, `open.go`, `relay` |
| how UDP is kept together | `talk.go`, `talks.go` |
| how a name is asked for | `lookup.go`, `names` |
| what a tunnel holds at most, and for how long | `limits.go` |
| what happens when memory runs short | `memory.go` |
| routes, DNS settings and firewalls of a computer | `adapter` |

## Why gVisor for the stack

A TCP stack is the one part we should not write ourselves. gVisor's is complete,
free to use, and in the tunnels of many VPN apps already. It stays behind the
`stack` package, so it can be exchanged later without touching the rest.

## Decisions

**A fixed order instead of a rule language.** Many engines of this kind read
any set of rules from a config. A VPN app needs one good order, so here the order
is plain code: shorter, faster, and it cannot be configured wrong.

**The way out comes first.** The app's connection ends in the stack, ours goes
on from there. Ours is opened first and the app's accepted after, so a "no"
of the other side reaches the app as one. Only when the split has to know the
name is the app accepted before, because it says the name only then.

**Packets in batches.** The tunnel reads as many packets as wait, up to 32. An
app that uploads then gets one acknowledgement for many packets, which makes
uploads 30 to 40% faster at 40% less processor time.

**Memory only while bytes move.** An idle connection keeps no copy buffer. It
takes one when data arrives and gives it back after. With 200 idle
connections, fixed buffers of 32 KB both ways would cost 12.5 MB, a quarter of
what an iPhone gives a VPN.

**UDP without a known state is refused, not dropped.** The first packet to a
proxy without UDP waits for that answer, and is then refused like the ones
after it. The answer is remembered for 30 seconds or until a reset.

**A QUIC server has a way of its own.** When the first address of an
association is at port 443 or 53, Xray's VLESS and VMess send everything there,
whatever the datagrams say. An app that asks two QUIC servers from one socket
would reach only the first. So each server at these ports has its own
association, and all others share one, as calls and games need.

**A port of the proxy belongs to one association.** Some proxies, Xray among
them, let others share the port of every socket they open, and Linux and Android
then give the same port out twice: 3 times in 100 with a thousand open. The
datagrams of both get mixed up. On Android 16 up to 12 of 1200 conversations
never heard an answer. So when the proxy names a port that an open association
has, it is asked again. Until the second one is closed, a datagram may still go
to it, and apps send that again.

**Only 64 connections wait at the proxy at once.** A system keeps a limited
number waiting at a port until the program takes them: 128 on iOS and macOS, and
in an app on Android, where Go may not read the real limit. Apple's systems reset
one more. On a Mac, begun 500 at once, 681 of 3500 UDP conversations were refused
like that in the test, and 13 of 2500 with a real Xray. Linux doesn't answer
one more, and it comes again a second later:
155 of 10,000 on Android 16, begun 250 at once. So the others wait here for
their turn. A turn ends when the proxy answers the greeting, not the request, so
a slow far end holds up nobody.

**The first in line goes first, for 2 seconds.** An app that gives up before it
is connected tells nobody, so the line may be full of connections that no one
wants any more. A Galaxy S10+ with Android 12 lets in only 50 new connections a
second at its own ports, whoever opens them, and drops the others. With 250 at a
time, whose apps gave up after 3 seconds, the oldest first meant 156 in 10
seconds, and none of those begun after the fifth. So who waits longer than 2
seconds lets the others go first. Now it is 656, as many each second at the end
as at the start. What waits longest is an old one while new ones keep coming, for
30 seconds at most.

**On Linux and Android a dropped one comes again after 0.1 seconds.** The system
says nothing when it drops one, and asks again only after a second, then after 2
and 4 more. Whoever comes in between gets in first. And only 8 ask at once: the
fewer they are, the surer the first in line gets in first. With 100 at a time on
the same phone, 156 of 642 failed in 10 seconds before, and 1 of 646 now. More
than 8 made nothing faster, not with a real Xray either. Other systems say so when
they don't let one in, and there all 64 may ask at once. Windows needs 2 seconds
for that, and a crowd would hear it one after the other.

**The name of a connection.** One remembered name: that one counts. None, or
several of which only some fit the split: read it from the first bytes, for at
most 300 ms. Still open: `Exclude` keeps it in the tunnel, `Only` sends it
direct, as an unlisted one.

Ports where the server speaks first, such as mail, are not waited for.

**A decision stays.** Once a connection has its way out it keeps it, also when
the remembered names change.

**Nothing runs while nothing happens.** No clock ticks, so an idle phone is not
woken. The memory of an iPhone is looked at when packets come, four times a
second at most: without packets it doesn't grow.

**Short of memory.** With less than 8 MB left the tunnel first gives back what
nobody uses. If that is not enough it ends a quarter of all connections, those
that were idle longest, but only such that nobody needs any more: the app has
had its answer and was silent for 3 seconds, or it has waited for one for 5.
With less than 4 MB left it can be any. The core may give back its part of them
a little later (Xray does after a second), so for three seconds nothing more is
ended unless less than 4 MB are left. Without that wait, a video beside 250 idle
connections ended nearly all of them, a quarter each second.

**Has the app had its answer?** What was sent last tells it, the app's bytes or
those for the app. But a download that stops in the middle looks the same as one
that is done, and on a bad network many do. So the tunnel follows the records of
TLS, whose lengths are not encrypted (`relay/records.go`): in the middle of one
there is certainly more to come. On a network where every fifth connection
stopped once for up to 3 seconds, 19 of 174 pages broke in the middle without
that, and none with it.

**New connections wait for memory.** A browser opens hundreds in the same
moment, and what they take shows a little later: with Xray and TLS, 174 of them
took 25 MB within 200 ms, between two looks at the memory. So where there is a
limit, each new one asks first (`room.go`). Until its first answer comes, one
counts with all that it may take, 256 KB. If less than 12 MB would be left,
others end that nobody needs any more, a quarter or as many as wait. If less
than 6 MB would be left, the new one waits. 500 sites at once took 65 MB before
that, and take 43 MB with it. All of them come, the last after 6 seconds.

*First come, first served.* The latest first looks better, because of those that
wait for long some were given up by their apps. But then others overtake one all
the time, and in a storm it had no answer after 6 seconds. So the tunnel asks the
app of one that had to wait whether it is still there, and only then opens the
connection.

*The longer the first in line waits, the sooner others end*, but only those that
had their answer: after 2 seconds it is 1 second for them instead of 3. Those that
wait for one keep their 5 seconds. Some servers let in only a few new connections a
second. The others of a burst then have their first answer when the device has
asked again, after 1 to 5 seconds. With a server that lets in 6 a second, 100
sites opened at once and 12 seconds to come, 77 came with this rule and 66 when it
went down to 3 seconds. With 15 a second and 174 sites, all of them came instead of
161. The price: after a proxy that fell silent with the memory full, a new
connection waits up to 5 seconds until the silent ones end.

*A few get in however little is left.* With so few it isn't the connections that
take the memory, and the device would be without internet.

**Two kinds of time.** How long a connection was idle goes by the time the
device was awake, so a clock that is set changes nothing. What others promised
to keep for a while, such as an answer of a DNS server or a connection that
networks drop when it is silent, counts the sleep too: after a night the first
lookup gets a new connection at once.

**Nobody waits for one connection.** A datagram or a packet that finds no room
is lost, as on every network. A sender that waited would hold up all others.

Windows doesn't lose what an app sends too fast: the app has to wait until the
network card took it. So there the datagrams of that one socket wait, and are sent
in their order as soon as there is room. As long as everybody waited with them, an
upload outside the tunnel held up those of a game in it by up to 21 ms.

**A burst is no reason to lose something.** A game asks hundreds of servers at once
from one socket, before the way of the first one is open. They are small, so how many
may wait goes by their size: of 500 servers all are asked now, before it was 65. The
other way around, a frame of a game that is streamed arrives as hundreds of datagrams
at once. Windows keeps 64 KB of them for a socket and loses the rest, unless it is
told otherwise, so it is told 1 MB. Linux keeps some more by itself, and there it is
still like that.

**An app that goes silent while it connects is given up.** The stack itself
would wait two minutes for its answer, and hold the way out for as long. We
give up after 10 seconds, and at once on a reset or when the tunnel closes.

## Windows and Linux

On phones and Mac the app opens the interface, and the system keeps our own
sockets out of it. Here dxtun does both.

**Linux: rules, and the network's routes stay as they are.** Rules (`ip rule`,
from 8000 on, before those of the system) lead everything into a table of our
own with one route, the one into the tunnel. They leave out what the tunnel
would only send out again: its own sockets, which carry a mark, and what is on
the home network. The computer can go from cable to Wi-Fi without the tunnel
noticing.

- **Killed**, the process leaves rules behind that do nothing: their table is
  empty as soon as the interface is gone. The next start removes them.
- **Connections the core has open** when the tunnel starts get a rule each and
  stay outside. The tunnel doesn't know them and would reset them.
- **A strict source check** (`rp_filter` 1) would drop the answers to our own
  sockets. It is loose (2) as long as the tunnel is up, and after a kill until
  the computer starts again.
- **A firewall may do that check too**, as firewalld can with IPv6.
  A small table of `nft` gives what arrives for our own sockets their mark, and
  the firewall lets it pass. Without `nft` it is left out.
- **systemd-resolved** asks the servers of each interface over that interface,
  whatever the rules say. So it is told to ask for every name over ours. When
  that fails the tunnel doesn't start.

**Windows: the best route, and filters for lookups.** The interface has the
lowest metric and a route for everything. A socket of ours is bound to the
adapter that leads to the internet beside it. When that one leads nowhere any
more, the UDP sockets outside the tunnel are opened anew (`Moved`); TCP
connections end by themselves. Windows asks the DNS servers of all adapters at
once, so filters of the Windows Filtering Platform block port 53 beside the
tunnel for every program but the core's. They are gone when the process is.
They know our program by the path it was started with and by the full one, since
`C:\PROGRA~1` is not the same as `C:\Program Files` to them.

**Windows: a game that needs every processor** leaves none for the tunnel, and its
own packets wait here until there is one. With `Options.Ahead` the VPN app's whole
program gets a priority one step higher, and they don't wait any more
([numbers](performance.md#games-on-windows)). The VPN app has to ask for it, since it
is for everything that runs in the program. To raise only the thread that reads the
packets is not enough: the answers come through others, which Go starts and changes
as it likes. A core that runs as a program of its own has to raise itself too. Each
packet passes both, and with only one of them ahead it waits nearly as long.

**The driver of Windows** (`wintun.dll`) is a file of its own beside the
program, exactly as its makers built it. Its
[licence](https://git.zx2c4.com/wintun/plain/prebuilt-binaries-license.txt)
allows passing it on like that, with a program that uses only its public
interface. It says nothing about building it into another file, so we don't, and
nobody may change it or sign it again. dxtun finds it in the program's own
folder. Install your program where only administrators can write.
`go run ./tools/wintun FOLDER` fetches the file and checks its hash.

### Known limits

- A program that binds itself to another adapter on Windows goes around the
  tunnel, and so does what a more specific route of the network covers.
- On Linux systemd-resolved still asks the network for names of the network's
  own domain.
- Without kernel 4.17 (2018) Linux knows no rules by port, and the tunnel doesn't
  start.
- Apps get no IPv6 through the tunnel: it is refused at once, and they use IPv4.

## Limits

| | iPhone, iPad (`Config.Small`) | others |
|---|---|---|
| TCP connections at once | 512, the longest idle goes first | 4096 |
| UDP sockets at once | 256 | 1024 |
| Copy buffer, only while used | 16 KB | 32 KB |
| UDP kept without traffic | 5 minutes (RFC 4787); QUIC 1 minute, clock 30 seconds, since those start anew by themselves | same |
| Buffer of a TCP connection, each way | 128 KB | 512 KB |
| Datagrams of a UDP socket that wait until its way is open | 64 | 64, and more up to 128 KB |
| One side closed | 60 seconds without traffic, then both | same |
| Answers in memory | 512 | 1024 |
| Addresses with a remembered name | 2048 | 4096 |

## When something fails

| What happens | What the apps see | What the VPN app hears |
|---|---|---|
| The proxy's port is closed | reset, refused or "server failure", at once | the counters (`Watcher`), a line in the log |
| The proxy accepts and stays silent | waiting, as without a tunnel | connections opened without an answer |
| The interface fails or is taken away | the VPN ends | `Done` closes, `Err` says why |
| A bug in a part | the VPN ends, also when the report about it takes long | `Crashed` gets it, `Done` closes, `Err` is `ErrBug` |
| Memory runs short on an iPhone | some connections close, apps open them again | a line in the log |
| A stop hangs | nothing: it returns after 5 seconds, and nobody reads the interface any more | a line in the log |

## How it is tested

1. **In memory, on every push.** A second network stack plays the apps, with
   a test proxy and a test DNS server. No device and no special rights. Always
   with the race detector, a check that nothing keeps running after a close,
   and random input for every parser.

   `TestStorm` does everything at once: apps that come and go, break off, fall
   silent and send nonsense, a proxy that goes wrong in every way it can,
   resets and other networks. Nothing may get mixed up or be left behind. A push
   runs it for some seconds. After a change in how connections are kept it runs
   for half an hour: `DXTUN_STORM=30m go test -run TestStorm -v -timeout 2h .`
2. **On a real Linux and a real Windows.** These tests change the network of the
   computer they run on, so they run on machines that are thrown away
   (`.github/workflows/system.yml`). On Linux a home and the world behind it are
   made of two network namespaces, and nearly everything happens in there. Every
   way of requirement C is seen from outside, with a strict firewall, after a
   kill, and when the computer goes from cable to Wi-Fi. On Windows the whole
   traffic of the computer goes through the tunnel, with the driver that its
   makers published. [real-computers.md](real-computers.md) says how to run them on
   a computer of your own.
3. **On real devices**: browsing, video, calls, games, a large download, Wi-Fi to
   mobile and back, a night asleep, battery, all split modes, IPv6 networks, a
   DNS leak test. This needs people, and more devices than we have. If you try
   one, please [tell us](../CONTRIBUTING.md#try-it-on-a-device).
