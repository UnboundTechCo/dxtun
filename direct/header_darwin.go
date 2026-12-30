package direct

import "golang.org/x/sys/unix"

// withoutHeader makes a ping socket give replies without the IP header, which
// only Apple's systems put before them.
func withoutHeader(descriptor int, overIPv6 bool) error {
	if overIPv6 {
		return nil
	}
	return unix.SetsockoptInt(descriptor, unix.IPPROTO_IP, unix.IP_STRIPHDR, 1)
}
