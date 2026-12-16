# webtyp/server
<img src="docs/img/badges.svg">

Short summary
 - `server` provides a specialized HTTP server handler for WebTyp applications.
 - It operates in two execution modes:
    1. **Internal (Default)**: Runs a lightweight `net/http` server within the application process, routed via `httpd.NewRouter`. Best for development speed and zero-file generation start.
    2. **External**: Generates a standalone main Go file, compiles it, and runs it as a separate process. Best for customization and production-like validation.
 - It also supports two compilation modes: **In-Memory** (default) and **On-Disk**.
 - It seamlessly handles the transition between execution modes via `SetExternalServerMode`.
 - The `httpd` subpackage (`webtyp.com/server/httpd`) is the batteries-included `router.Router` adapter used internally and available for production use (see below).

Public API (types and functions)

- func `New() *ServerHandler` — creates a handler with default `Config` (`AppRootDir: "."`, `SourceDir/OutputDir: "web"`, `AppPort: "8080"`). Configure it with the setters below (fluent methods return `*ServerHandler` where noted).

- type `ServerHandler`
	- Setters:
		- `SetAppRootDir(dir string)`
		- `SetSourceDir(dir string)`
		- `SetOutputDir(dir string)`
		- `SetPublicDir(dir string) *ServerHandler`
		- `SetMainInputFile(name string)`
		- `SetPort(port string)` / `Port() string`
		- `SetHTTPS(enabled bool) *ServerHandler`
		- `SetLogger(fn func(...any)) *ServerHandler`
		- `SetExitChan(ch chan bool) *ServerHandler`
		- `SetOpenBrowser(fn func(port string, https bool)) *ServerHandler`
		- `SetStore(s Store) *ServerHandler`
		- `SetUI(ui UI) *ServerHandler`
		- `SetBeforeExternalServerStart(fn func() error) *ServerHandler` — hook invoked synchronously before every external-mode start.
		- `SetGitIgnoreAdd(fn func(string) error) *ServerHandler`
		- `SetCompileArgs(fn func() []string)`
		- `SetRunArgs(fn func() []string)`
		- `SetDisableGlobalCleanup(disable bool)`
	- Routing:
		- `RegisterRoutes(fn func(router.Router))` — appends a route-registration callback (using `webtyp.com/router`'s `Router` contract). Call before `StartServer`. Used by both Internal and External modes.
	- Lifecycle:
		- `StartServer(wg *sync.WaitGroup)` — starts the server (async).
		- `StopServer() error`
		- `RestartServer() error`
		- `SetExternalServerMode(external bool) error` — switches between Internal and External execution modes. When switching to External, it generates files (if missing), compiles, and starts the process. Cannot switch back to Internal.
		- `NewFileEvent(fileName, extension, filePath, event string) error` — handles hot-reloads (recompiles external server or no-op for internal).
		- `MainInputFileRelativePath() string`
		- `UnobservedFiles() []string`

Notes and behaviour
- **Routes Registration**: Use `RegisterRoutes` to register handlers via the `router.Router` contract (e.g., `r.Get("/path", handler)`) so they work immediately in Internal mode and are carried over to External mode.
- **Port Management**: When switching modes, the handler automatically waits for the port to be free before starting the new strategy.

Minimal usage example

```go
package main

import (
    "fmt"
    "os"
    "sync"

    "webtyp.com/router"
    "webtyp.com/server"
)

func main() {
    handler := server.New()
    handler.SetAppRootDir(".")
    handler.SetLogger(func(messages ...any) { fmt.Fprintln(os.Stdout, messages...) })

    handler.RegisterRoutes(func(r router.Router) {
        r.Get("/hello", func(ctx router.Context) {
            fmt.Fprint(ctx, "Hello from Internal Server!")
        }).Public()

        r.Get("/api/items/{id}", func(ctx router.Context) {
            fmt.Fprintf(ctx, "Item ID: %s", ctx.Param("id"))
        }).Public()
    })

    var wg sync.WaitGroup
    wg.Add(1)
    go handler.StartServer(&wg)
    wg.Wait()

    // To switch to external mode later:
    // handler.SetExternalServerMode(true)
}
```

## `httpd` subpackage

`webtyp.com/server/httpd` implements `router.Router`/`router.Context` on top of
`net/http`, with production batteries built in: gzip, no-cache headers, static file
serving, TLS (AutoCert/DNS01/custom cert/PlainHTTP, default: local CA), a `/health` endpoint, an optional `/_routes`
JSON listing, and closed-by-default RBAC enforcement (`Config.Authn` for global identity,
`Config.Authorize` for per-route `Requires(resource, action)` checks, and `Config.Policy`
to report which roles hold each route's required permission; `Authorize` answers "may this user do this?",
while `Policy` answers "who may do this?"; routes must opt into `Public()` to allow anonymous access;
routes demanding a second factor via `RequiresMFA()` issue a 401 challenge on single-factor access).

### Capacity is the machine's

`httpd` sizes its request gate from `device.ServerRequestsAtOnce()` (`N`), with no configuration options:

| Limit | Value | When exceeded |
|---|---|---|
| Working at once | `N` | Extra requests wait in the queue |
| Waiting in queue | `4 * N` | Immediate `503 Service Unavailable` + `Retry-After: 2` |
| Longest wait in queue | `10 s` | `503 Service Unavailable` + `Retry-After: 2` |

Open SSE streams (`route.sh != nil`) do not pass through the gate and do not occupy a working or waiting slot.

It also supports two doors: configuring `InternetPort` starts a second listener on that port. The local door
marks requests with `router.NetworkLocal`, while the internet door marks them with `router.NetworkInternet` (accessible via `router.FromInternet(ctx)`).
On the internet door, every route that needs an identity (guarded or authenticated) demands a passkey session
(a multi-factor assurance level), issuing a 401 challenge on single-factor access. `Public()` routes remain accessible to anyone on both doors.

```go
s := httpd.New(httpd.Config{
    Port:   "8080",
    Health: true,
})
s.Mount(myAPIModule) // webtyp.com/router.APIModule
if err := s.ListenAndServe(); err != nil {
    log.Fatal(err)
}
```

For TLS via DNS-01 (e.g. for servers not reachable from the internet), inject the lego provider built with your secret token. Certificates are stored in `certs/` and renewed automatically when fewer than 30 days remain. The token is a production secret: only on the server.

```go
config := cloudflare.NewDefaultConfig()
config.AuthToken = os.Getenv("CF_DNS_API_TOKEN") // Zone Read + DNS Edit for the one zone
provider, err := cloudflare.NewDNSProviderConfig(config)
if err != nil {
    log.Fatal(err)
}

s := httpd.New(httpd.Config{
    TLS: httpd.TLSConfig{
        DNS01:  provider,
        Domain: "app.example.com",
    },
})
```

`Handler()` returns the fully wired `http.Handler` (static files, batteries, routes, RBAC)
without opening a port, marked as local, for use with `httptest`. `InternetHandler()` returns the exact same handler marked as coming from the internet. See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)
for design details.

## Self-hosted server (environment)

| Variable | What it is | Where it comes from | Without it |
|---|---|---|---|
| `APP_DOMAIN` | The name the app is reached by, inside the office network and from the internet | The deployment's compose | No real certificate; with a token or an internet port set, `FromEnv` returns the matching error |
| `CLOUDFLARE_DNS_API_TOKEN` | Cloudflare token allowed to edit DNS of that domain, used only to obtain the certificate (or `CLOUDFLARE_DNS_API_TOKEN_FILE` with the path of a file holding it, for Docker secrets) | Created once in the Cloudflare dashboard (Zone Read + DNS Edit, that zone only); stored only on the server | `ErrEnvDomainWithoutToken` |
| `INTERNET_PORT` | Port of the internet door, reached only by the tunnel | The deployment's compose | No internet door; the app is reachable only inside the network |


## Documentation

- `Decode` picks its source per method: a GET decodes its query, every other method its body. The `Path()` method returns the path only, and `RawQuery()` returns the query.
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — what the `httpd` subpackage is and why:
  the generated server entry point, RBAC enforcement, and the development TLS chain.
- [`docs/DESIGN.md`](docs/DESIGN.md) — decisions and rejected alternatives, including
  [why the dev certificate uses `smallstep/truststore` and not `mkcert`](docs/DESIGN.md#why-the-local-certificate-uses-smallsteptruststore-and-not-mkcert).
- [`docs/handoff-protocol.md`](docs/handoff-protocol.md) — the graceful module-swap
  sequence used when a WASM module is recompiled while the server is running.

## [Contributing](https://github.com/cdvelop/cdvelop/blob/main/CONTRIBUTING.md)
