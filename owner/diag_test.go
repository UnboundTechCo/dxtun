package owner

import (
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"testing"
)

// K1: the question stands as the kernel's struct inet_diag_req_v2 does, and
// the answer is read from its struct inet_diag_msg.
func TestDiag(t *testing.T) {
	source, destination := netip.MustParseAddrPort("172.18.0.1:40000"), netip.MustParseAddrPort("93.184.216.34:443")
	got := question(familyIPv4, protocolTCP, anyState, source, destination)
	want := "02060000" + "ffffffff" + "9c40" + "01bb" +
		"ac120001" + "000000000000000000000000" + "5db8d822" + "000000000000000000000000" +
		"00000000" + "ffffffffffffffff"
	if hex.EncodeToString(got) != want || len(got) != requestSize {
		t.Errorf("asked %x\nwant %s", got, want)
	}

	answer := make([]byte, answerSize, answerSize+8)
	answer[0] = familyIPv4
	copy(answer[4:], got[8:48]) // ports and addresses stand the same way
	binary.NativeEndian.PutUint32(answer[64:], 1000)
	binary.NativeEndian.PutUint32(answer[68:], 4242)
	answer = append(answer, 5, 0, 8, 0, 1, 0, 0, 0) // more may follow
	found, ok := socketIn(answer)
	if !ok || found.user != 1000 || found.inode != 4242 || found.Source != source || found.Destination != destination {
		t.Errorf("read %+v, %v", found, ok)
	}
	if _, ok := socketIn(answer[:answerSize-1]); ok {
		t.Error("read a cut answer")
	}

	// A socket for both IPv4 and IPv6 stands with IPv4 addresses in IPv6 ones.
	mapped := make([]byte, answerSize)
	mapped[0] = familyIPv6
	copy(mapped[8:], netip.MustParseAddr("::ffff:172.18.0.1").AsSlice())
	copy(mapped[24:], netip.MustParseAddr("::ffff:93.184.216.34").AsSlice())
	if found, _ := socketIn(mapped); found.Source.Addr() != source.Addr() || found.Destination.Addr() != destination.Addr() {
		t.Errorf("read %+v", found)
	}
}
