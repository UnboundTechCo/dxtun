# What each part was written from

dxtun has the MIT licence, so everything in it has to be free to give away. This
page says for every part what it was written from. No part was written from the
source of a program under the GPL, AGPL or LGPL. How we keep it that way stands in
[CONTRIBUTING](../CONTRIBUTING.md#where-code-may-come-from).

A new package gets a line here.

| Part | Written from |
|---|---|
| `dxtun` (the root) | the [requirements](requirements.md); RFC 7766 for lookups over TCP; RFC 4787 for how long UDP is kept |
| `device` | Apple's `utun` and Android's `VpnService` documentation; `x/sys` |
| `stack` | gVisor's documentation and exported interfaces; RFC 791, 792, 768, 8200, 4443, 1071 |
| `rules`, `split` | the requirements |
| `lists` | [lists.md](lists.md); RFC 8017 for the signature |
| `names` | RFC 1035, 2308, 6891, 7766, 9460; RFC 6298 for how long to wait; `x/net/dns/dnsmessage` |
| `peek` | RFC 8446, 6066, 9000, 9001, 9369, 9112; the test values of RFC 9001 |
| `proxy` | RFC 1928; `listen(2)`, and Go's `net`, for how many may wait at a port; RFC 6298 for when a dropped one comes again |
| `direct` | `VpnService.protect` and `icmp(4)`, `icmp(7)` documentation; Microsoft's of `IcmpSendEcho2Ex` and `Icmp6SendEcho2`; RFC 792, 4443 |
| `relay` | the requirements |
| `socket` | Go's `syscall.RawConn` documentation; `recvfrom(2)`, `sendto(2)`, `write(2)`; Microsoft's documentation of `sendto`, `FIONBIO` and `SO_RCVBUF` |
| `task` | ours |
| `clock` | the documentation of Go's package `time` |
| `adapter` on Linux | the kernel's `tuntap` and `ip-sysctl` documentation; `ip-rule(8)`, `resolvectl(1)`, `resolv.conf(5)`, `nft(8)`; RFC 3704; firewalld's documentation of its IPv6 check |
| `adapter` on Windows | the documentation of wintun and the licence of its library, and Microsoft's of the IP Helper API, the Windows Filtering Platform, `IP_UNICAST_IF` and `SetPriorityClass`; WireGuard's Go code (MIT) for how an adapter is usually set up, and to check numbers and structures against |
| `owner` | `sock_diag(7)`, `proc(5)`; Microsoft's documentation of `GetExtendedTcpTable` and `GetExtendedUdpTable` |
| `desktop`, `examples/desktop` | the requirements |
| `tunneltest` | RFC 1928, RFC 1035, RFC 9001; gVisor's documentation |
| `system` (tests) | the requirements; `ip-netns(8)`, `veth(4)` |
| `tools/licences` | the licence texts; `go help list` |
| `tools/similar` | ours |
| `tools/wintun` | the page and the licence of wintun |

On 30 December 2026 all Go files were compared by machine (`tools/similar`) with
the libraries that dxtun uses and with Go's own library. The longest run of the
same words was 36, in the imports of a test.
