<p align="center">
  <img src="banner.svg" width="100%" alt="Komodo Tunnel"/>
</p>

# Komodo Tunnel

Share a local app on your own domain. Komodo Tunnel forwards HTTP requests and raw TCP connections through a server you run. Your client connects out to that server, so you can keep developing on your laptop.

[Install](#installation) · [Set up a server](#quick-start-with-the-wizard) · [HTTP](#http-tunnels) · [TCP](#raw-tcp-tunnels) · [Configuration](#configuration) · [Dashboard](#dashboard)

> **Upgrading?** Install `komodo-server` and `komodo` together. This version uses `KOMODO_*` configuration and the `komodo/1` TLS identifier. See [migration notes](#migration-and-compatibility).

## Share a demo

Once both ends are configured, start your app on port 3000 and run this on your development machine.

```bash
./komodo --sub demo 3000
```

```text
Tunnel ready!

Local   → http://localhost:3000
Public  → https://demo.tunnels.example.com
```

Send the public link to your teammate. Press Ctrl+C to close the tunnel. Replace `tunnels.example.com` with your own domain throughout this guide.

| To share | Run on the client | Public endpoint |
| --- | --- | --- |
| A webhook receiver | `./komodo 8080` | A new subdomain |
| A frontend and an API | `./komodo 3000 4000` | Two independent subdomains |
| An SSH service | `./komodo --tcp 22` | A port from the server's configured TCP range |

The shared token authorizes tunnel registration and dashboard access. **Anyone who can reach the public endpoint can contact your service.** Protect the service itself before sharing it.

## When Komodo Tunnel fits

Run one server with a reachable control port and wildcard DNS for HTTP. The server holds active tunnels in memory. The client and server use [yamux](https://github.com/hashicorp/yamux) to carry concurrent streams over a TLS connection per tunnel by default.

You manage the host, certificates and network capacity. UDP, visitor accounts and a shared registry across replicas are outside the current feature set.

## Requirements

For an internet-facing HTTP server:

1. Point both `tunnels.example.com` and `*.tunnels.example.com` to the server. Replace that name with your own base domain.
2. Set public bind addresses explicitly. The defaults are loopback only.
3. Allow inbound TCP on the control port, default `7000`, and the public HTTP port, default `8080`. Direct HTTPS normally uses ports `80` and `443` instead.
4. Configure a control TLS certificate, or enable direct ACME with public ports `80` and `443`. TLS is mandatory unless you select an explicit plaintext exception.
5. Set a shared `KOMODO_AUTH_TOKEN`. It is mandatory outside explicit loopback development.
6. For raw TCP tunnels, allow every public port in `KOMODO_TCP_PORT_RANGE` that you intend to use and set a public `KOMODO_TCP_LISTEN_HOST`.

The local application must listen on `localhost` or `127.0.0.1` on the client machine. The client checks each requested local port before opening a tunnel. HTTP mode expects a local HTTP service; `--tcp` forwards arbitrary TCP bytes, not UDP.

Building from source requires Go 1.26.3 or newer, as declared in `go.mod`. The module path is `github.com/cosmind-rusu/komodo`. The release configuration targets Linux and macOS on amd64 and arm64, and Windows on amd64. The repository does not publish proof of runtime compatibility with other platforms.

## Installation

### Build from source

From the repository root, run these commands with Go 1.26.3 or later. On Windows, append `.exe` to each output filename.

```bash
go build -o komodo-server ./cmd/komodo-server
go build -o komodo ./cmd/komodo
```

Run `./komodo-server -v` and `./komodo -v` to check the builds. Put the server on the public host and the client on the machine that runs your application. For packaged builds, verify both programs against the release checksums.

### Docker

The included Compose file builds and runs only `komodo-server`. It configures public wildcard listeners, TLS control, and HTTPS with ACME:

1. Set `KOMODO_DOMAIN` to your base domain in the shell used to run Compose.
2. Set `KOMODO_AUTH_TOKEN` in that shell and keep a copy for the client.
3. Confirm DNS and firewall rules for ports `7000`, `80`, `443`, and any raw TCP ports you will use.
4. Start the server:

```bash
export KOMODO_DOMAIN=tunnels.example.com
export KOMODO_AUTH_TOKEN="$(openssl rand -hex 32)"
docker compose up -d
```

Compose publishes control port `7000`, HTTP `80`, HTTPS `443`, and raw TCP range `20000-20099`. The `./certs` volume persists the ACME cache. It does not publish port `8080` in this HTTPS configuration.

The image build and Compose startup were not executed during this change. Validate the example in your environment, including real ACME issuance and external routes.

## Quick start with the wizard

Run the server in an interactive terminal:

```bash
./komodo-server --setup
```

The wizard generates a 64-character hexadecimal token and saves `server.json` in your user profile. For a non-localhost domain, it offers automatic HTTPS with ACME and configures public listeners. Declining ACME requires a signed certificate and private key, which the wizard configures for both control and public HTTPS. Copy the token before moving to the client.

Run the client on the machine with your local service:

```bash
./komodo --setup
```

The client wizard asks for the server address in `host:port` form, the same token, and an optional fixed subdomain. It saves `client.json` separately. Enter your running app’s port when prompted. On later runs, use `./komodo 3000` to open the tunnel directly. With a remote server, the client uses TLS and verifies the certificate using the server host by default. Set `KOMODO_TLS_SERVER_NAME` and, for a private CA, `KOMODO_TLS_CA_FILE` when your certificate layout requires them.

For `localhost`, both wizards select explicit loopback plaintext development. This is a local exception, not the remote default.

### Quick start without the wizard

This example uses direct ACME for public HTTPS and the control certificate. Configure base and wildcard DNS first:

```bash
export KOMODO_DOMAIN=tunnels.example.com
export KOMODO_AUTH_TOKEN="$(openssl rand -hex 32)"
export KOMODO_CONTROL_LISTEN_ADDR=0.0.0.0:7000
export KOMODO_HTTP_LISTEN_ADDR=0.0.0.0:80
export KOMODO_HTTPS_LISTEN_ADDR=0.0.0.0:443
export KOMODO_HTTPS=true
export KOMODO_ACME_EMAIL=admin@example.com
export KOMODO_ACME_CACHE=/var/lib/komodo/certs
./komodo-server
```

On the client, use the token generated on the server:

```bash
export KOMODO_SERVER=tunnels.example.com:7000
export KOMODO_AUTH_TOKEN='paste-the-server-token-here'
export KOMODO_TLS_SERVER_NAME=tunnels.example.com
./komodo 3000
```

`KOMODO_CONTROL_TLS_MODE=tls` is already the default on both sides. The ACME manager can supply the control certificate for the base domain. Real ACME issuance was not externally validated during this change.

After registration, the client prints a URL like:

```text
  Tunnel ready!

  Local   → http://localhost:3000
  Public  → https://a3f1c9d4e2b8.tunnels.example.com

  Press Ctrl+C to stop
```

The random ID can change when a tunnel is re-created. Request a fixed subdomain if you need a stable name.

### Local-only test without TLS

The default loopback listeners do not remove the certificate requirement. For an explicitly unencrypted local test, set this on both server and client:

```bash
export KOMODO_CONTROL_TLS_MODE=plaintext
export KOMODO_INSECURE_MODE=loopback
```

Use `KOMODO_DOMAIN=localhost` on the server and `KOMODO_SERVER=localhost:7000` on the client, with the default loopback binds. Only this explicit all-loopback policy permits an empty token. If the server has a token, the client must still present it.

## HTTP tunnels

```bash
./komodo 3000                    # One local HTTP service
./komodo 3000 4000 5000          # Three tunnels, each with its own control connection
./komodo --sub myapp 3000        # Request myapp.tunnels.example.com
```

HTTP tunneling uses Go's reverse proxy and supports ordinary requests, streaming responses, Server-Sent Events, long polling, and HTTP upgrades such as WebSocket. The public `Host` header is preserved for the local application.

Custom subdomains contain 1 to 63 lowercase letters, digits, or hyphens, and cannot begin or end with a hyphen. They are allocated on a first-come, first-served basis. When one command opens several HTTP tunnels, `--sub` or `KOMODO_SUBDOMAIN` applies only to the first port.

## Raw TCP tunnels

TCP mode is disabled until the server has a valid `KOMODO_TCP_PORT_RANGE`:

```bash
# Server environment
export KOMODO_TCP_PORT_RANGE=20000-20100
export KOMODO_TCP_LISTEN_HOST=0.0.0.0

# Client, after the local service is listening
./komodo --tcp 22
```

The server reserves and starts the public listener before returning an address such as `tcp://tunnels.example.com:20000`. Publish and allow that port through Docker, cloud firewall rules, and the host firewall. The allocated port can change when a tunnel is re-created.

TLS protects the client-to-server control connection and its yamux data by default. It does not add another TLS layer between a public TCP visitor and the exposed service. Enabling SSH or database access this way can create a serious security risk; protect the service itself and restrict source addresses where possible.

## Configuration

Komodo Tunnel reads environment variables, role-specific wizard JSON files, a legacy JSON file, or a local `.env` file. There is no standalone YAML or TOML configuration file.

### Server variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `KOMODO_DOMAIN` | `localhost` | Base DNS hostname for routing, certificates, and public URLs |
| `KOMODO_AUTH_TOKEN` | empty | Registration and dashboard token; required outside explicit loopback development; no whitespace |
| `KOMODO_CONTROL_LISTEN_ADDR` | `127.0.0.1:7000` | Full control bind address |
| `KOMODO_HTTP_LISTEN_ADDR` | `127.0.0.1:8080` | Full public HTTP bind address |
| `KOMODO_HTTPS_LISTEN_ADDR` | `127.0.0.1:443` | Full public HTTPS bind address when enabled |
| `KOMODO_CONTROL_LISTEN_HOST` | `127.0.0.1` | Legacy host combined with `KOMODO_CONTROL_PORT` |
| `KOMODO_HTTP_LISTEN_HOST` | `127.0.0.1` | Legacy host combined with `KOMODO_HTTP_PORT` |
| `KOMODO_HTTPS_LISTEN_HOST` | `127.0.0.1` | Legacy host combined with `KOMODO_HTTPS_PORT` |
| `KOMODO_CONTROL_PORT` | `7000` | Legacy control port |
| `KOMODO_HTTP_PORT` | `8080` | Legacy HTTP port and advertised-URL fallback |
| `KOMODO_HTTPS_PORT` | `443` | Legacy HTTPS port and advertised-URL fallback |
| `KOMODO_CONTROL_TLS_MODE` | `tls` | `tls` or explicit `plaintext` |
| `KOMODO_CONTROL_TLS_CERT` | empty | Control PEM certificate; requires its key |
| `KOMODO_CONTROL_TLS_KEY` | empty | Control PEM private key |
| `KOMODO_HTTPS` | `false` | Enable public HTTPS; ACME is used when no manual HTTPS certificate is set |
| `KOMODO_HTTPS_TLS_CERT` | empty | Manual public HTTPS PEM certificate; requires HTTPS and its key; disables ACME |
| `KOMODO_HTTPS_TLS_KEY` | empty | Manual public HTTPS private key |
| `KOMODO_ACME_EMAIL` | empty | Optional contact for ACME notices |
| `KOMODO_ACME_CACHE` | `certs` | Directory for ACME state; persist and protect it |
| `KOMODO_PUBLIC_HTTP_PORT` | empty | External HTTP port override; empty derives from `KOMODO_HTTP_LISTEN_ADDR`, with `KOMODO_HTTP_PORT` only as the legacy-address fallback |
| `KOMODO_PUBLIC_HTTPS_PORT` | empty | External HTTPS port override for URLs and redirects; empty derives from `KOMODO_HTTPS_LISTEN_ADDR`, with `KOMODO_HTTPS_PORT` only as the legacy-address fallback |
| `KOMODO_INSECURE_MODE` | empty | Explicit `loopback` or `protected` exception |
| `KOMODO_MAX_CONTROL_CONNS` | `100` | Global accepted control connections |
| `KOMODO_MAX_PUBLIC_HTTP_CONNS` | `1000` | Global connections shared by HTTP and HTTPS |
| `KOMODO_MAX_PUBLIC_TCP_CONNS` | `1000` | Global connections across raw TCP listeners |
| `KOMODO_MAX_STREAMS` | `1024` | Global server-opened yamux streams shared by all tunnels |
| `KOMODO_MAX_STREAMS_PER_TUNNEL` | `256` | Additional server-opened yamux stream budget per tunnel |
| `KOMODO_MAX_CONNS_PER_IP` | `5` | Concurrent control connections per observed source IP |
| `KOMODO_CONN_RATE_PER_MIN` | `30` | New control attempts per observed source IP per minute |
| `KOMODO_TCP_PORT_RANGE` | empty | Inclusive raw TCP range such as `20000-20100`; empty disables TCP |
| `KOMODO_TCP_LISTEN_HOST` | `127.0.0.1` | Bind host for allocated raw TCP ports |
| `KOMODO_HANDSHAKE_TIMEOUT` | `10s` | Connection, TLS, registration, response, and stream-open timeout |
| `KOMODO_SHUTDOWN_TIMEOUT` | `5s` | Bounded HTTP and control-handler shutdown budget |

A full `*_LISTEN_ADDR` takes precedence over its legacy host and port pair. For advertised URLs and redirects, an explicit `KOMODO_PUBLIC_*_PORT` override wins. Otherwise Komodo Tunnel derives the port from the corresponding `*_LISTEN_ADDR`; the legacy `*_PORT` is only a fallback when that full address is unavailable. Public-port variables do not open listeners, configure forwarding, or change firewall rules.

Booleans accept `1`, `true`, `yes`, `on` and their false counterparts `0`, `false`, `no`, `off`, case-insensitively. Invalid booleans, integers, durations, addresses, and TCP ranges stop startup. Limits and timeouts must be greater than zero; invalid values no longer fall back silently.

`KOMODO_DOMAIN` must contain only a DNS hostname. Schemes, ports, paths, IPv4, and IPv6 values are rejected. Case and a trailing dot are normalized, and `localhost` remains valid for local development.

### Client variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `KOMODO_SERVER` | `localhost:7000` | Server control address in `host:port` form |
| `KOMODO_AUTH_TOKEN` | empty | Token matching the server; required outside explicit loopback development |
| `KOMODO_CONTROL_TLS_MODE` | `tls` | Transport matching the server |
| `KOMODO_TLS_SERVER_NAME` | host from `KOMODO_SERVER` | DNS name or IP for SNI and certificate verification |
| `KOMODO_TLS_CA_FILE` | empty | Additional private CA certificates in PEM format, added to system roots |
| `KOMODO_INSECURE_MODE` | empty | Explicit `loopback` or `protected` exception |
| `KOMODO_HANDSHAKE_TIMEOUT` | `10s` | Total establishment timeout, including five TCP attempts and TLS |
| `KOMODO_SUBDOMAIN` | empty | Fixed HTTP subdomain; `--sub` takes precedence |
| `KOMODO_HTTP_PORT` | `8080` | Legacy URL fallback only if the server omits the URL |

There are no new CLI flags. Existing `-h`, `-v`, `--setup`, `--sub`, and `--tcp` flags remain.

### Configuration loading order

For each key, the first non-empty value wins. The client and server check these sources in order.

1. Process environment.
2. `server.json` or `client.json`, written by the respective wizard.
3. Legacy `config.json`, filtered by role.
4. `.env` beside the executable, falling back to the current directory if absent.

The JSON files live in `%APPDATA%\komodo\` on Windows (falling back to `%USERPROFILE%\komodo\`) and `$HOME/komodo/` elsewhere (falling back to `./komodo/`).

For example, a server address saved in `client.json` wins over one in `.env`. A token missing from that profile can still come from `config.json` or `.env`. Loading configuration leaves the files unchanged.

The `.env` parser accepts simple `KEY=VALUE` lines and comments beginning with `#`. It trims surrounding whitespace but does not evaluate shell expressions, expand variables, or remove quotes. Generate a token in the shell first, then paste the resulting value:

```env
KOMODO_SERVER=tunnels.example.com:7000
KOMODO_AUTH_TOKEN=paste-the-generated-token-here
KOMODO_TLS_SERVER_NAME=tunnels.example.com
KOMODO_TLS_CA_FILE=/path/to/private-ca.pem
KOMODO_SUBDOMAIN=myapp
```

Do not write `KOMODO_AUTH_TOKEN=$(openssl rand -hex 32)` in `.env`; that command would be treated as literal text. See [Configuration](docs/wiki/Configuration.md) for the complete contract.

## TLS and certificates

The control connection uses TLS 1.2 or newer and ALPN `komodo/1`. The client verifies the certificate against system roots plus `KOMODO_TLS_CA_FILE`, and verifies `KOMODO_TLS_SERVER_NAME`. There is no `InsecureSkipVerify` option and no mutual TLS.

The server has two certificate routes:

1. Set `KOMODO_CONTROL_TLS_CERT` and `KOMODO_CONTROL_TLS_KEY` to PEM files.
2. Set `KOMODO_HTTPS=true` without `KOMODO_HTTPS_TLS_CERT` to share the ACME manager between public HTTPS and control. Clients normally verify the base domain.

If neither route is available in TLS mode, startup fails. A manual HTTPS certificate is not implicitly reused for control; configure both pairs or use ACME. Manual certificates require a restart after replacement. The client rereads its CA file on every connection and reconnection.

For a manual setup:

```env
# Server
KOMODO_CONTROL_TLS_CERT=/etc/komodo/tls/server.crt
KOMODO_CONTROL_TLS_KEY=/etc/komodo/tls/server.key
KOMODO_HTTPS=true
KOMODO_HTTPS_TLS_CERT=/etc/komodo/tls/server.crt
KOMODO_HTTPS_TLS_KEY=/etc/komodo/tls/server.key

# Client
KOMODO_TLS_SERVER_NAME=tunnels.example.com
KOMODO_TLS_CA_FILE=/etc/komodo/tls/private-ca.pem
```

The control certificate needs a SAN for `tunnels.example.com`, or an IP SAN when verifying an IP. A public wildcard certificate also needs `*.tunnels.example.com`. See [Server Setup](docs/wiki/Server-Setup.md) for a disposable OpenSSL CA and certificate example.

ACME supports HTTP-01 and TLS-ALPN-01. Its policy accepts the base domain and one label belonging to an active HTTP tunnel, not arbitrary or nested subdomains. Removing a tunnel blocks future approvals but does not delete cached certificates. HTTPS redirects validate Host, reject invalid values with 400 and no `Location`, and preserve path and query in valid 301 redirects.

Automatic HTTPS protects the visitor-to-server HTTP connection. Control TLS protects the separate client-to-server hop, including its token and yamux streams. The client-to-localhost hop and public raw TCP visitor hop do not receive additional encryption from Komodo Tunnel.

Plaintext requires `KOMODO_CONTROL_TLS_MODE=plaintext` plus one of:

- `KOMODO_INSECURE_MODE=loopback` on actual loopback;
- `KOMODO_INSECURE_MODE=protected` on a declared protected network, with a token still required remotely.

A non-loopback HTTP listener also requires HTTPS or `KOMODO_INSECURE_MODE=protected`, preventing accidental public Basic credentials over plaintext HTTP. There is no automatic downgrade.

## Dashboard

The base domain serves an authenticated dashboard at `/` and `/_komodo`, and JSON at `/_komodo/tunnels`. Dashboard styles, illustrations and fonts are served under the same authentication policy. Unknown base-domain paths return 404. The dashboard refreshes every five seconds. Filter by HTTP or TCP, search for a tunnel ID, domain or port, and copy a public endpoint. A failed refresh clears the list and triggers an automatic retry. Use **Actualizar** to retry immediately.

To preview the interface, open [web/dashboard-preview.html](web/dashboard-preview.html) directly from disk. The local selector shows sample tunnels, loading, empty and error states. The server embeds this same file and the required assets at build time. Rebuild `komodo-server` after changing the dashboard. The served page always uses the live API.

For a browser, use HTTP Basic with username `komodo` and `KOMODO_AUTH_TOKEN` as the password. For JSON, use Bearer authentication:

```bash
curl -H "Authorization: Bearer paste-the-generated-token-here" \
  https://tunnels.example.com/_komodo/tunnels
```

Basic also works for JSON. Only GET and HEAD are allowed; other methods, including OPTIONS, return 405. The server emits no CORS allow-origin header. Responses use `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, and `Referrer-Policy: no-referrer`.

JSON contains `id`, `type`, `public_url`, optional `public_tcp_port`, and `created_at`. Client IPs and local ports are no longer exposed. Tokenless dashboard access is limited to the explicit loopback development policy and a loopback request address. There is no separate dashboard-disable setting.

## Deployment notes and limits

- A raw TCP service that closes its write side before reading a reply can lose that reply.
- Before registration, the client opens one extra TCP connection per requested local port and immediately closes it without sending data. This can appear as an empty connection in application logs.
- The server keeps its tunnel registry in memory. Restarting it drops active tunnels; running several replicas does not share or replicate state.
- The client retries an interrupted tunnel. A random HTTP subdomain or allocated TCP port can change after reconnection, while a fixed subdomain must be available again.
- Per-IP limits apply to Komodo Tunnel client control connections, not directly to public visitors. Clients behind the same proxy or NAT share an observed IP bucket.
- Global limits cover accepted control connections, HTTP/HTTPS connections, public raw TCP connections, and 1024 server-opened streams across the process. An additional per-tunnel budget defaults to 256 streams. Acquisition and open failures roll back stream slots, and full close releases both budgets.
- There are no server-wide caps on memory, CPU, bandwidth, goroutines, or bytes. The connection defaults are starting points, not benchmarks or capacity guarantees.
- There is no UDP forwarding, built-in access control for public visitors, high availability, or persistent tunnel inventory.
- Docker and Compose were reviewed statically, not built or started. Real ACME issuance and renewal were not tested. The local race detector was not run because this environment lacks CGO/gcc. Linux CI declares `go test -race -mod=readonly ./...`, but that GitHub job was not executed or observed for this change.

## Migration and compatibility

This release changes binary names, configuration keys, profile paths and TLS negotiation. There are no aliases for earlier names. Schedule a coordinated restart.

1. Back up the current configuration and certificates. Build or install both programs from the same revision.
2. Update service units, deployment scripts and Compose to run `komodo-server` and `komodo`. Use the variables in [Configuration](#configuration) and review any local `.env` files.
3. Recreate profiles with `./komodo-server --setup` and `./komodo --setup`, or supply configuration via the environment. The profile directory is `%APPDATA%\komodo` on Windows and `$HOME/komodo` on Unix. Profiles in other directories are not imported.
4. Configure the same token on both ends and verify the server certificate. The control channel advertises `komodo/1` via ALPN. Keep TLS enabled for remote connections.
5. Update dashboard integrations to use `/_komodo/tunnels` with Bearer authentication or HTTP Basic user `komodo`. Check that your public URL responds and the dashboard lists your tunnel.
6. If rollback is necessary, restore the previous binaries and configuration together.

## Security checklist

- Use a long random `KOMODO_AUTH_TOKEN`; non-loopback startup requires it. The wizard generates 32 random bytes displayed as 64 hexadecimal characters.
- Keep control TLS enabled and verify certificates. Use plaintext only for explicit local development or a separately protected network.
- Protect every exposed HTTP or TCP application with its own authentication, authorization, and protocol encryption where needed. Komodo Tunnel does not authenticate public visitors.
- Serve the authenticated dashboard through HTTPS outside a protected network, and do not place its token in URLs.
- Run the server with a dedicated unprivileged account, persist the ACME cache securely, protect private keys, and open only the ports you use.
- Review global and per-IP connection and stream limits. Add external resource controls for memory, CPU, bandwidth, and volumetric attacks where required.
- Keep `.env`, role JSON files, and private keys out of source control and limit their read permissions.
- Treat Docker, ACME, and external proxy behavior as environment-specific until you have tested them.

## How it works

```text
komodo 3000  ── TLS + yamux ──►  komodo-server :7000
                                     │
                          AUTH <token> PORT 3000 SUB myapp
                          OK myapp https://myapp.tunnels.example.com
                                     │
request to myapp.tunnels.example.com ─► yamux stream ─► localhost:3000
```

The client opens one TLS control connection per tunnel and verifies the server certificate. After a text handshake inside TLS, both sides run yamux on that connection. The server routes HTTP requests by the subdomain in `Host`, or raw TCP connections by their allocated public port, and opens streams to the client. The client copies bytes to `localhost:<port>`. The server never receives a persistent copy of the tunnel registry on disk.

## More documentation

- [Installation and release targets](docs/wiki/Installation.md)
- [Server setup, certificates, and systemd](docs/wiki/Server-Setup.md)
- [Client usage](docs/wiki/Client-Usage.md)
- [Configuration reference](docs/wiki/Configuration.md)
- [Architecture](docs/wiki/Architecture.md)
- [Troubleshooting](docs/wiki/Troubleshooting.md)

## Project structure

```text
komodo/
├── cmd/
│   ├── komodo/           # Client and TLS configuration
│   ├── komodo-server/    # Server, security controls, and integration tests
│   ├── komodo-test-tcp/       # Manual raw TCP test
│   └── komodo-test-websocket/ # Manual WebSocket test
└── internal/
    ├── tunnel/         # Registry, stream limits, and bidirectional proxy
    ├── wizard/         # Role-specific setup and configuration migration
    └── logger/         # Timestamped logging
```

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md) before sending a pull request. Report bugs in the repository’s Issues tab.

<div align="center">
  <img src="logo.svg" width="40" alt="Komodo Tunnel"/>
  <br/>
  <sub>Built with Go · <a href="LICENSE">Apache 2.0</a></sub>
</div>
