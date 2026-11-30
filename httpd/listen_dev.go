//go:build dev

package httpd

import "os"

// EnvDevNetwork, set to "1", makes a development server (-tags dev) listen on every network interface, to try the
// app from a phone on the same network. Without it a development server listens only on 127.0.0.1: nobody on the
// network reaches a server that signs in by itself (DEV_AUTOLOGIN), and autologin answers loopback callers only.
const EnvDevNetwork = "WEBTYP_DEV_NETWORK"

// listenHost is the host the local door binds: 127.0.0.1 in a development build unless EnvDevNetwork asks for the
// network.
func listenHost() string {
	if os.Getenv(EnvDevNetwork) == "1" {
		return ""
	}
	return "127.0.0.1"
}
