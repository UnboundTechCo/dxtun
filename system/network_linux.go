//go:build linux && !android

package system

import (
	"bufio"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/UnboundTechCo/dxtun/tunneltest"
)

// A home with a router, and the world behind it, made of two network
// namespaces (ip-netns(8)). The computer itself is not touched.
const (
	homeSpace  = "dxhome"
	worldSpace = "dxworld"
)

var network = `
netns add dxworld
netns add dxhome
link add cable netns dxhome type veth peer name port1 netns dxworld
link add wifi netns dxhome type veth peer name port2 netns dxworld
-n dxworld link set lo up
-n dxworld link set port1 up
-n dxworld link set port2 up
-n dxworld addr add 192.168.77.1/24 dev port1
-n dxworld addr add 192.168.78.1/24 dev port2
-n dxworld addr add fd00:77::1/64 dev port1 nodad
-n dxworld addr add 203.0.113.10/32 dev lo
-n dxworld addr add 203.0.113.53/32 dev lo
-n dxworld addr add 8.8.8.8/32 dev lo
-n dxworld addr add 10.9.9.9/32 dev lo
-n dxworld addr add 10.10.34.34/32 dev lo
-n dxworld addr add 2001:db8::10/128 dev lo nodad
-n dxhome link set lo up
-n dxhome link set cable up
-n dxhome addr add 192.168.77.2/24 dev cable
-n dxhome addr add fd00:77::2/64 dev cable nodad
-n dxhome addr add 192.168.78.2/24 dev wifi
-n dxhome route add default via 192.168.77.1
-n dxhome route add default via fd00:77::1
`

// strictFirewall lets nothing in over IPv6 whose sender would be answered over
// another interface, as firewalld does when it is told to be strict.
const strictFirewall = `
add table inet strict
add chain inet strict arriving { type filter hook prerouting priority 10; }
add rule inet strict arriving icmpv6 type { nd-router-advert, nd-neighbor-solicit } accept
add rule inet strict arriving meta nfproto ipv6 fib saddr . mark . iif oif missing drop
`

// toWifi is what happens at home when the cable is pulled.
const toWifi = `
link set cable down
link set wifi up
route add default via 192.168.78.1
`

func runIP(t *testing.T, commands string) {
	t.Helper()
	for command := range strings.Lines(strings.TrimSpace(commands)) {
		if output, err := exec.Command("ip", strings.Fields(command)...).CombinedOutput(); err != nil {
			t.Fatalf("ip %s: %v, %s", strings.TrimSpace(command), err, output)
		}
	}
}

// buildNetwork makes the two, with someone to answer in the world.
func buildNetwork(t *testing.T) {
	t.Helper()
	remove := func() {
		for _, space := range []string{homeSpace, worldSpace} {
			exec.Command("ip", "netns", "delete", space).Run()
			os.RemoveAll("/etc/netns/" + space)
		}
	}
	remove()
	t.Cleanup(remove)
	runIP(t, network)
	// Linux first makes sure that nobody else has its IPv6 addresses.
	if !tunneltest.Within(5*time.Second, func() bool {
		output, err := exec.Command("ip", "-n", homeSpace, "-6", "address", "show", "tentative").Output()
		return err == nil && len(output) == 0
	}) {
		t.Fatal("the addresses are not ready")
	}
	firewall := exec.Command("ip", "netns", "exec", homeSpace, "nft", "-f", "-")
	firewall.Stdin = strings.NewReader(strictFirewall)
	if output, err := firewall.CombinedOutput(); err != nil {
		t.Fatalf("the firewall: %v, %s", err, output)
	}
	if err := os.MkdirAll("/etc/netns/"+homeSpace, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("/etc/netns/"+homeSpace+"/resolv.conf", []byte("nameserver 192.168.77.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	world := inSpace(worldSpace, CopyAs(t, "world"))
	world.Env = append(os.Environ(), partVariable+"=world")
	world.Stderr = os.Stderr
	input, _ := world.StdinPipe()
	output, _ := world.StdoutPipe()
	if err := world.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { input.Close(); world.Wait() })
	if ready, err := bufio.NewReader(output).ReadString('\n'); err != nil {
		t.Fatalf("the world is not ready: %q, %v", ready, err)
	}
}

// inSpace runs a program in one of the two. The computer's own
// systemd-resolved, whose socket is a file, can't be asked from there.
func inSpace(space, program string, arguments ...string) *exec.Cmd {
	const hide = `s=/run/systemd/resolve/io.systemd.Resolve; [ ! -e $s ] || mount --bind /dev/null $s; exec "$0" "$@"`
	return exec.Command("ip", append([]string{"netns", "exec", space, "sh", "-c", hide, program}, arguments...)...)
}

// set changes a setting of the network, for the space this runs in.
func set(t *testing.T, name, value string) {
	t.Helper()
	if err := os.WriteFile("/proc/sys/net/"+name, []byte(value), 0o644); err != nil {
		t.Fatal(err)
	}
}

// State is what a tunnel changes in the network and has to put back.
func State(t *testing.T) string {
	t.Helper()
	var state strings.Builder
	for _, command := range []string{
		"ip rule", "ip -6 rule", "ip route show table all", "ip -6 route show table all", "ip -o link",
		"cat /proc/sys/net/ipv4/conf/all/rp_filter", "nft list ruleset",
	} {
		words := strings.Fields(command)
		output, err := exec.Command(words[0], words[1:]...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v, %s", command, err, output)
		}
		state.WriteString(command + ":\n" + string(output))
	}
	return state.String()
}
