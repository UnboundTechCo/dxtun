# What dxtun must do

This list came before the code. Every test names the line it proves: `// C10`
in a test means C10 here. A change in behavior starts with a line on this page.

Three words to know:

- **The apps** are the programs on the device whose traffic goes through the
  tunnel.
- **The core** is what stands behind the tunnel: the program, or programs, with
  the SOCKS5 proxy.
- **The VPN app** is what starts dxtun and, on phones, opens the VPN interface.
  Often it is the core as well.

A few numbers are missing. Those lines were about the VPN app that dxtun was
first made for.

## A. A library that behaves

- **A2** It has no global state: one tunnel can end while the next one starts.
- **A3** A bug in it never ends the program it runs in: it is caught, reported
  through `Config.Crashed`, and the tunnel ends cleanly.

## B. The VPN interface

- **B1** On Android, iPhone, iPad and Mac the VPN app opens the interface and
  hands over its descriptor. dxtun works on a copy of its own.
- **B2** Apple puts 4 bytes with the address family before every packet.
- **B3** The packet size (MTU) is the one of the interface, from 1280 to 9000.
  On Apple's systems it is at most 4064 and has to match exactly, or packets are
  cut short.
- **B5** Once closed, nothing reads the interface any more. A reader left
  behind takes the packets of the next tunnel.
- **B6** On Windows and Linux dxtun can open the interface itself, with its
  addresses, routes and DNS.

## C. Where a connection goes

The first line that fits decides:

1. Windows and Linux: a connection of the core's own programs goes direct, or
   it would go in circles.
2. DNS on port 53, to any address, is answered by the tunnel (E). What is on
   port 53 and is not DNS goes on down this list.
3. Anything else to the tunnel's own DNS addresses is refused, such as a try
   of DNS over TLS on port 853.
4. IPv6 to a private address goes direct: the home network keeps its IPv6.
5. All other IPv6 is refused, so apps use IPv4 at once.
6. `10.10.34.34` to `.36` go to the proxy. Networks in Iran answer with these
   for a blocked site. They look private, but the app meant a site out in the
   world.
7. The split tunnel's rules (G).
8. A private IPv4 address goes direct.
9. Everything else goes to the proxy.

- **C10** Refused means a TCP reset or an ICMP "port unreachable", at once
  and every time. Never silence, also not after many tries: 120 in a row are
  each answered within a second.

## D. To the proxy

- **D1** The core listens as a SOCKS5 proxy (RFC 1928) on this device. The
  tunnel sends TCP and UDP there.
- **D2** The proxy is asked for the address the app wanted, never for its
  name: a server that looks the name up itself may pick an IPv6 address it
  cannot reach.
- **D3** QUIC goes to the proxy like other UDP. When the proxy carries no UDP,
  it is refused at once, so the app falls back to TCP.
- **D4** One UDP socket of an app keeps one way out for all addresses it
  talks to, so calls and games work. Servers at port 443 or 53 are apart:
  each has a way of its own. No two ways share a port of the proxy.
- **D5** A proxy that cannot be reached gives a reset, a refusal or a DNS
  failure at once.
- **D6** However many connections begin at the same moment, the proxy's port is
  not overrun. Some systems have only 128 wait there, and refuse the others or
  leave them without an answer for a second.
- **D7** Who came first goes to the proxy first. But an app that gave up doesn't
  always say so: who waits longer than 2 seconds lets the others go first, so
  those that were left behind hold up nobody.
- **D8** When Linux or Android drops a connection to the proxy without a word, it
  is begun anew after 0.1 seconds. The system would take a second, then two more.
  A proxy that is on another device after all has the time that it needs.
- **D9** A burst of datagrams gets through whole: a game that asks hundreds of
  servers at once from one socket and, on Windows, a frame of a game that is
  streamed. What waits for its way is limited all the same.

## E. Names (DNS)

- **E1** Asked for an IPv6 address or for HTTPS and SVCB records, the tunnel
  answers itself: no error, no records.
- **E2** Names the split sends direct (mode `Exclude`) are asked from the
  network the device is on.
- **E3** Every other name goes through the proxy, as plain DNS over TCP
  (RFC 7766), to `Config.Resolver`. The local network never sees these names.
- **E4** When that fails the app gets "server failure" at once.
- **E5** The answers are remembered, so the split's rules know the name of
  an address an app connects to.
- **E6** All lookups share one connection. A lookup that waits longer than
  lookups take on this path (3 seconds at first, then what was learned,
  between 2 and 5) is also asked on a new connection, one at a time. The
  first answer wins, and a shared connection that lost is dropped. One that
  fails is tried once more. A lookup holds the new connection until it is
  answered there or has waited that long again: a name that no connection
  answers in time, like one whose own servers are down, says nothing of the
  shared connection. A lookup that stalled meanwhile is asked there next,
  unless its shared connection was dropped: then it is asked on the next
  shared one. After 10 seconds a lookup is over. A shared connection closes
  after 8 seconds without a lookup, before the resolver closes it: large
  public ones do after 10, and the proxy may pass that on late, so a lookup
  sent meanwhile would wait for nothing. One that the device slept over is
  not used again.
- **E7** With the shared connection silent or throttled, a lookup is
  answered within 4 seconds and the next ones within 1.
- **E8** The device's own resolver: on phones and Mac the one of our process,
  which is outside the tunnel; on Windows and Linux the servers of the real
  network adapters. If it fails or says nothing for 5 seconds,
  `Config.Resolver` is asked directly. "No such name" is an empty answer. Its
  answers count for 60 seconds.
- **E9** `Tunnel.LookUp` can ask for a name past the memory, for a DNS leak
  test.

## F. Direct

- **F1** On Android every direct socket is protected first
  (`VpnService.protect`, through `Config.Prepare`). If that fails the connection
  fails; it never goes out another way.
- **F2** On iPhone, iPad and Mac the extension's own sockets are outside the
  tunnel by themselves. On Windows a direct socket is bound to the real network
  adapter, on Linux it carries a mark that the routes go by. Both go on working
  after the computer changed to another network.
- **F3** An app outside the tunnel that sends more than the network takes holds
  up nobody else.

## G. The split tunnel

- **G1** Mode `Exclude`: what fits any rule goes direct. Mode `Only`: what
  fits none goes direct, for apps and for addresses each on its own.
- **G2** Rules: domains (the name and all below it), addresses and ranges,
  countries, apps.
- **G3** A country is a list of address ranges and, where there is one, a
  list of domains with exact names, endings, words and patterns.
- **G4** The name of a connection comes from the remembered answers. When
  they leave it open, it is read from the first bytes the app sends (TLS,
  HTTP, QUIC).
- **G5** Apps: on Android the system splits by app. On Windows and Linux dxtun
  does, by name, by path or by folder; on Windows without regard to case,
  `.exe` optional.
- **G7** The list of a country counts only as it was signed by somebody the VPN
  app trusts, and only for that country ([lists.md](lists.md)).

## H. Start, reset, stop

- **H2** A reset closes the apps' connections and the shared DNS connection. A
  TCP connection that is open outside the tunnel stays: what became of the proxy
  has nothing to do with it. The interface stays up.
- **H3** A stop returns within 5 seconds, even if something hangs.
- **H4** Stopping one tunnel never closes the next one, which works at once.
- **H5** It never reconnects or changes a connection by itself. It reports, the
  VPN app or its user decides.
- **H6** Whatever apps and the proxy do, nothing is left behind: an app that
  asks for a connection and never answers is given up after 10 seconds, and
  after hours of it the tunnel holds no more than at the start.

## I. What it tells the VPN app

- **I1** For each connection to the proxy: opened, bytes sent, bytes received.
  For UDP also the port. A VPN app can judge by this whether the way through the
  proxy still works.
- **I2** Lookups asked and answered through the proxy. Those answered from
  memory or given up by us do not count.
- **I3** Its log has warnings and errors only, at most 20 lines a minute, and
  never a host name or an address.

## J. iPhone and iPad

- **J1** The system ends a VPN extension at 50 MB, the core included. When
  memory runs short the tunnel gives back what nobody uses. Then it closes
  connections that nobody needs any more, the longest idle first, and only when
  hardly anything is left others too.
- **J2** Connections that begin at the same moment stay within that, too. A new
  one waits until there is memory for it: first come, first served. So that it
  rarely has to wait, others end before that nobody needs any more. One whose
  app still waits for an answer, or for the rest of one, has more time, however
  long the new one waits. A few always get in.

## K. Windows and Linux

- **K1** The core's own programs are named in `Config.Own`. Their connections
  stay outside, also those that are open when the tunnel starts.
- **K2** Windows lists sockets that speak both IPv4 and IPv6 only among the
  IPv6 ones. Their owner has to be found too, or their traffic goes in circles.
- **K3** IPv6 is set up only where the interface gets an IPv6 address. On Linux
  traffic from the tunnel's own IPv6 address needs a rule of its own.
- **K4** Nothing leaves beside the tunnel, DNS over another adapter included.
  What the systems don't let us close is under
  [Known limits](design.md#known-limits).
- **K5** The VPN app can have Windows run its program before others that are busy
  (`Options.Ahead`), so that a game which needs every processor doesn't hold up its
  own packets. After the tunnel the program has the priority it had before.

## L. What else apps count on

- A ping to an address behind the proxy is answered by the tunnel itself: SOCKS5
  has no pings. One to an address that goes direct is really sent.
- Datagrams larger than a packet work both ways.
- Answers reach the app from other addresses than the one it asked, too.
- An app that closes its sending side first still gets the answer. With one side
  closed, a connection ends after 60 seconds without traffic.
- Servers that speak first, such as mail, are not kept waiting.
