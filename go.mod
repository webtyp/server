module webtyp.com/server

go 1.26.8

require (
	github.com/go-acme/lego/v4 v4.35.2
	github.com/smallstep/truststore v0.13.0
	golang.org/x/crypto v0.53.0
	webtyp.com/device v0.0.0-00010101000000-000000000000
	webtyp.com/env v0.1.5
	webtyp.com/events v0.1.22
	webtyp.com/gobuild v0.0.29
	webtyp.com/gorun v0.0.29
	webtyp.com/json v0.5.40
	webtyp.com/lang v0.1.25
	webtyp.com/model v0.2.35
	webtyp.com/pwa v0.2.24
	webtyp.com/router v0.5.23
	webtyp.com/securityevent v0.0.10
)

require (
	github.com/cenkalti/backoff/v5 v5.0.3 // indirect
	github.com/go-jose/go-jose/v4 v4.1.4 // indirect
	github.com/miekg/dns v1.1.72 // indirect
	golang.org/x/mod v0.36.0 // indirect
	golang.org/x/net v0.55.0 // indirect
	golang.org/x/sync v0.21.0 // indirect
	golang.org/x/sys v0.46.0 // indirect
	golang.org/x/text v0.38.0 // indirect
	golang.org/x/tools v0.45.0 // indirect
	howett.net/plist v1.0.0 // indirect
	webtyp.com/await v0.1.2 // indirect
	webtyp.com/base64 v0.0.6 // indirect
	webtyp.com/calendar v0.1.0 // indirect
	webtyp.com/dbus v0.1.1 // indirect
	webtyp.com/escape v0.1.0 // indirect
	webtyp.com/fmt v1.0.4 // indirect
	webtyp.com/keyring v0.2.11 // indirect
	webtyp.com/msgtype v0.1.2 // indirect
	webtyp.com/time v0.6.8 // indirect
	webtyp.com/webauthn v0.1.16 // indirect
)

replace webtyp.com/env => ../env

replace webtyp.com/device => ../device

replace webtyp.com/router => ../router
