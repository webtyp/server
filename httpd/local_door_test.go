// Root-level test (justified): exercises publicAddrs — which interface addresses count as public is decided from the machine's own interfaces inside ListenAndServe, not observable through the exported API without binding real ports on a machine that has a public address.
package httpd

import (
	"net"
	"reflect"
	"testing"
)

// The local door trusts every caller as local network: a public address on the machine is warned about (SECURITY M8).
func TestLocalDoor_PublicAddressesAreFlagged(t *testing.T) {
	addr := func(cidr string) net.Addr {
		ip, n, _ := net.ParseCIDR(cidr)
		n.IP = ip
		return n
	}
	got := publicAddrs([]net.Addr{
		addr("127.0.0.1/8"), addr("192.168.1.11/24"), addr("10.0.0.5/8"), addr("172.16.0.1/12"),
		addr("fe80::1/64"), addr("fd00::1/8"), addr("::1/128"),
		addr("203.0.113.7/24"), addr("2001:db8::7/64"),
	})
	want := []string{"203.0.113.7", "2001:db8::7"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("publicAddrs = %v, want %v", got, want)
	}
}
