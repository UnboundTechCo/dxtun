// Package dxtun is a tunnel engine for VPN apps. It takes the packets of all apps
// from the VPN interface and sends each connection where it belongs: to a SOCKS5
// proxy, around the VPN, or back with a refusal.
//
// What the proxy belongs to is called the core here: the program, or programs,
// that carry the traffic on to a server. It is yours, dxtun brings none.
//
// [Start] starts a tunnel on an interface and [Tunnel.Close] ends it. On Android,
// iOS and macOS the app opens the interface, and [device.Borrow] works on its
// descriptor. On Linux and Windows package desktop opens one, and leads the
// traffic of the whole computer into it.
//
// A tunnel never reconnects or changes a connection by itself. It tells
// [Config.Watcher] what goes through the proxy; what to make of that is up to the
// app.
//
// Numbers such as C10 in the comments are lines of docs/requirements.md.
package dxtun
