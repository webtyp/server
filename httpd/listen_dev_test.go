//go:build dev

// Root-level test (justified): exercises listenHost — the address ListenAndServe binds is not observable through the exported API without opening real listeners on the machine's network interfaces.
package httpd

import "testing"

// A development server signs in by itself (DEV_AUTOLOGIN): nobody on the network may reach it unless the developer
// asks for the network (WEBTYP_DEV_NETWORK=1, to try the app from a phone).
func TestDevListen_LoopbackUnlessNetworkAsked(t *testing.T) {
	t.Setenv(EnvDevNetwork, "")
	if got := listenHost(); got != "127.0.0.1" {
		t.Errorf("dev build listens on %q, want 127.0.0.1", got)
	}
	t.Setenv(EnvDevNetwork, "1")
	if got := listenHost(); got != "" {
		t.Errorf("dev build with %s=1 listens on %q, want every interface", EnvDevNetwork, got)
	}
}
