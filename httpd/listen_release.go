//go:build !dev

package httpd

// listenHost is the host the local door binds: every interface. A release server serves its network (a clinic's
// computers reach it on the LAN); only a development build (-tags dev) stays on 127.0.0.1.
func listenHost() string { return "" }
