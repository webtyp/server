package httpd

import (
	"fmt"
	"net"
	"strings"
)

// warnPublicLocalDoor is the line the server logs when its local door (Port) listens on a public address: everything
// that reaches Port counts as the local network — the first administrator's setup, trusted_ip devices — so a
// machine reachable from the Internet there gives that trust to anyone (SECURITY M8).
const warnPublicLocalDoor = "WARNING: Port %s listens on public address(es) %s. Every request on Port is treated as " +
	"the LOCAL network (first administrator setup, trusted devices). Close Port to the Internet with a firewall and " +
	"serve the Internet through INTERNET_PORT (the tunnel), never by forwarding to Port."

// publicAddrs returns the addresses among addrs that are reachable from the Internet: global unicast and not
// private (RFC 1918 / fc00::/7), loopback or link-local.
func publicAddrs(addrs []net.Addr) []string {
	var out []string
	for _, a := range addrs {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() {
			out = append(out, ip.String())
		}
	}
	return out
}

// warnIfLocalDoorPublic logs warnPublicLocalDoor when the local door binds every interface and one of them is public.
func (s *Server) warnIfLocalDoorPublic() {
	if s.config.Logger == nil || listenHost() != "" {
		return
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return
	}
	if public := publicAddrs(addrs); len(public) > 0 {
		s.config.Logger(fmt.Sprintf(warnPublicLocalDoor, s.config.Port, strings.Join(public, ", ")))
	}
}
