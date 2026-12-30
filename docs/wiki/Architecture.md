# Architecture

## Components

Komodo Tunnel consists of two programs:

- `komodo` runs beside the local service, registers tunnels, accepts yamux streams, and copies bytes to `localhost`.
- `komodo-server` accepts TLS control connections, keeps the active tunnel registry, routes public HTTP or raw TCP traffic, and serves the authenticated dashboard.

There is no external database or broker. The registry is an in-memory Go map protected for concurrent access.

## Registration flow

For each requested local port, the client connects to `KOMODO_SERVER`, default `localhost:7000`. TLS is the default transport. The client verifies the server certificate against system roots plus any CA in `KOMODO_TLS_CA_FILE`, using `KOMODO_TLS_SERVER_NAME` for SNI and hostname or IP verification. TLS 1.2 is the minimum and the control ALPN is `komodo/1`.

The server uses either `KOMODO_CONTROL_TLS_CERT` with `KOMODO_CONTROL_TLS_KEY`, or the ACME manager created by `KOMODO_HTTPS=true` without a manual HTTPS certificate. A manual HTTPS certificate is not implicitly shared with control.

```text
Client                                      Server
  │                                           │
  │  TCP + TLS, certificate verification      │
  │◄──────────────────────────────────────────►│
  │                                           │
  │  AUTH <token> PORT 3000 SUB myapp          │
  │───────────────────────────────────────────►│
  │                                           │ validate token, port, and name
  │                                           │ create ID and in-memory entry
  │                                           │ reserve TCP listener when needed
  │  OK myapp https://myapp.example.com        │
  │◄───────────────────────────────────────────│
  │                                           │
  │       yamux session inside this TLS connection
```

Without authentication or a custom name, the command is `PORT 3000`. Raw TCP mode uses `TCP <port>`. The server reads at most 1024 bytes for the textual handshake. The token and subsequent yamux frames use the same TLS connection. There is no mutual TLS: the certificate authenticates the server and the shared token authenticates registration.

Plaintext requires explicit `KOMODO_CONTROL_TLS_MODE=plaintext` plus `KOMODO_INSECURE_MODE=loopback` on actual loopback, or `KOMODO_INSECURE_MODE=protected` on a declared protected network. Client and server must select the same transport. There is no automatic downgrade.

Random HTTP and TCP tunnel IDs are six cryptographically random bytes encoded as 12 hexadecimal characters. A custom HTTP subdomain replaces the random ID after syntax and availability checks. The server checks custom-name uniqueness again during registry insertion to close the race between concurrent registrations.

Each tunnel has its own control connection and yamux session. Opening three ports in one client command creates three sessions, not one shared session.

## Deadlines and readiness

On the server, one socket deadline covers TLS, the textual handshake, listener reservation, yamux initialization, and the `OK` or `ERR` response. It is cleared only after a successful `OK`, allowing long-lived sessions.

On the client, one `KOMODO_HANDSHAKE_TIMEOUT` context covers five TCP dial attempts and their waits, TLS, handshake write, and the response read. The default is 10 seconds. The same value configures yamux `StreamOpenTimeout` on both sides.

HTTP servers use `ReadHeaderTimeout=30s` and `IdleTimeout=120s`. There are no global HTTP read or write deadlines, so slow responses, SSE, long polling, and upgrades can remain open.

For raw TCP, the allocator reserves the real listener inside its allocation map. The listener is bound, the registry entry is present, and the accept goroutine has started before the server sends `OK`. There is no check-close-rebind window.

Control, HTTP, and enabled HTTPS listeners are bound before the server announces readiness. Bind errors return to `main` instead of terminating from a goroutine.

## HTTP request path

The public HTTP listener normalizes and validates the request `Host` against `KOMODO_DOMAIN`:

- The exact base domain serves the authenticated dashboard and `/_komodo/tunnels`.
- One valid subdomain label selects an active HTTP tunnel from the registry.
- Any other host receives a bad-request response. An unknown or inactive tunnel ID receives not found, and nested subdomains are invalid.

For ordinary HTTP, Go's `httputil.ReverseProxy` forwards the request through a transport whose connections are yamux streams. HTTP keep-alive can reuse a stream for multiple requests, so a stream represents a proxied transport connection rather than necessarily one request. The transport pool is tied to a specific yamux session and cleaned up when that session closes.

The proxy preserves the public `Host` value and replaces incoming forwarding headers through Go's forwarding-header handling. WebSocket and other HTTP upgrades use the reverse proxy's upgrade handling. CONNECT has a separate raw-byte forwarding path. Streaming responses have no global response-header deadline.

The client accepts each stream and dials `localhost:<registered-port>`. Two copy loops carry bytes in both directions and wait for both directions to finish. EOF is propagated with `CloseWrite` when available, allowing a peer to finish its response after the request sender closes its writing direction. A yamux close provides the corresponding half-close behavior until both peers close.

## Raw TCP path

A valid `KOMODO_TCP_PORT_RANGE` creates a server-side allocator. For each raw TCP tunnel, it finds an unassigned port and binds the actual listener on `KOMODO_TCP_LISTEN_HOST`. The success response is `OK <id> tcp://<domain>:<port>` only after the listener is ready.

Each accepted public TCP connection opens one yamux stream. The client copies that stream to the local TCP port. Closing the tunnel closes the listener and returns the allocation to the range.

The allocator does not publish Docker ports, change firewall rules, or configure a hosting provider. A successful local bind is not proof that the internet can reach that port. komodo adds no separate TLS or visitor authentication to the public raw TCP endpoint; the exposed protocol must protect itself.

## Connection and stream limits

The server applies these finite controls:

- `KOMODO_MAX_CONTROL_CONNS`, default 100, limits accepted control connections process-wide before TLS work.
- `KOMODO_MAX_PUBLIC_HTTP_CONNS`, default 1000, is shared by HTTP and HTTPS connections, including hijacked connections.
- `KOMODO_MAX_PUBLIC_TCP_CONNS`, default 1000, is shared by all allocated public TCP listeners.
- `KOMODO_MAX_STREAMS`, default 1024, is the process-wide budget for server-opened streams across all HTTP, CONNECT, and raw TCP tunnels.
- `KOMODO_MAX_STREAMS_PER_TUNNEL`, default 256, is an additional budget for server-opened streams in each tunnel.
- `KOMODO_MAX_CONNS_PER_IP`, default 5, limits concurrent control connections per observed IP.
- `KOMODO_CONN_RATE_PER_MIN`, default 30, limits new control attempts per observed IP in a one-minute window.

Connection slots are acquired at accept time and released exactly once on close. The server opens streams for HTTP transport, CONNECT, and public TCP. Each open acquires the per-tunnel slot first and then the global slot. Failure to acquire the global slot rolls back the per-tunnel acquisition, and an `OpenStream` failure releases both. One close guard releases both exactly once after full close. `CloseWrite` sends FIN but retains both slots while the other direction remains active.

CONNECT closes its stream before checking for `http.Hijacker`. HTTP/2 and other writers without a Hijacker return 500, and failed hijacks or writes also close the stream, releasing both budgets for subsequent requests.

The current flow does not include server-initiated acceptance of peer-opened streams, so there is no separate peer-stream limit. These are functional connection and stream controls, not limits on memory, CPU, bandwidth, goroutines, or bytes.

## ACME and HTTPS redirects

With `KOMODO_HTTPS=true` and no manual HTTPS certificate, one `autocert.Manager` supports HTTP-01 on the HTTP listener and TLS-ALPN-01 on HTTPS. It can also supply the control certificate. The ACME cache is persistent when the operator persists `KOMODO_ACME_CACHE`.

The host policy permits the normalized base domain and exactly one valid label belonging to an active HTTP tunnel. Unknown names, nested subdomains, unrelated suffixes, and raw TCP tunnel names are rejected. Removing a tunnel prevents future policy approvals for that name. Existing cached certificates are not deleted.

HTTP redirects apply the same host rules. Invalid hosts receive 400 without `Location`. Valid redirects use a parsed URL with scheme `https`, preserve path and query, and return 301. `KOMODO_PUBLIC_HTTPS_PORT` overrides the external port. Without an override, komodo derives it from `KOMODO_HTTPS_LISTEN_ADDR`, with `KOMODO_HTTPS_PORT` only as the legacy-address fallback. The port is omitted only when it is 443.

Manual HTTPS certificates disable ACME and require a separate control certificate when control uses TLS. Manual certificate files are loaded at startup and are not reloaded automatically.

## Dashboard and metadata

The base domain serves `/` and `/_komodo` as HTML, and `/_komodo/tunnels` as JSON. Dashboard styles, illustrations and fonts are served under the same authentication policy. Unknown base-domain paths return 404. Only GET and HEAD are accepted; other methods, including OPTIONS, receive 405 with `Allow: GET, HEAD`.

The dashboard uses the same `KOMODO_AUTH_TOKEN` as registration. Browsers can use Basic authentication with username `komodo` and the token as password. JSON accepts Bearer authentication and also Basic. Unauthorized requests receive 401 and a Basic challenge. Tokenless access is limited to the explicitly validated loopback development policy and requests whose remote address is also loopback.

The server emits no `Access-Control-Allow-Origin` header. Responses include `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, and `Referrer-Policy: no-referrer`. JSON contains `id`, `type`, `public_url`, optional `public_tcp_port`, and `created_at`. Client IPs and local ports are not exposed in HTML or JSON.

Dynamic dashboard rendering uses DOM nodes and `textContent`, not dynamic HTML markup. HTTP and HTTPS endpoints are links. TCP endpoints are selectable text. Both have copy buttons.

The Go package in `web/dashboard.go` embeds the HTML and a limited set of assets using `go:embed`. The handler in `cmd/komodo-server/dashboard.go` checks the method and credentials before serving HTML, JSON or assets. Opening `web/dashboard-preview.html` via `file:` enables sample scenarios. The HTTP version always polls the same-origin API, waits five seconds between requests and aborts a pending request after ten seconds.

## Reconnection and lifecycle

After a session drops, the client waits three seconds and then retries. Failed registration attempts retry every five seconds. This is a new registration:

- a random ID can change;
- a fixed subdomain must still be available;
- a raw TCP port can change;
- active connections from the old session do not migrate.

The client reads `KOMODO_TLS_CA_FILE` again for each connection, including reconnections. Manual server certificates require a process restart after replacement.

SIGINT and SIGTERM cancel the server context. Shutdown closes the control listener and tracked control connections, waits for the accept loop, closes registered sessions, and then shuts down HTTP and HTTPS while waiting for control handlers. `KOMODO_SHUTDOWN_TIMEOUT`, default 5 seconds, bounds this drain.

HTTP shutdown does not guarantee draining of hijacked connections. Those connections also depend on session closure. If the timeout expires, the server returns an error and work can remain pending until process exit. This is bounded shutdown, not a guarantee that every byte completes.

## State and scaling

Tunnel metadata and session references live only in the server process. There is no persistence, replication, or shared registry between replicas. Restarting the server drops registrations, and adding another replica does not make either one aware of the other's tunnels.

Komodo Tunnel does not authenticate public visitors or add encryption to a raw TCP service. Applications and network controls must provide those protections where required. UDP is not supported.

## Code structure

```text
komodo/
├── cmd/
│   ├── komodo/           # Client, TLS configuration, registration, reconnection
│   ├── komodo-server/    # Control, TLS, limits, proxy, TCP allocator, dashboard
│   ├── komodo-test-tcp/       # Manual raw TCP check
│   └── komodo-test-websocket/ # Manual WebSocket check
└── internal/
    ├── tunnel/         # Registry, stream limits, bidirectional proxy
    ├── wizard/         # Role-specific setup and configuration migration
    └── logger/         # Timestamped logging
```
