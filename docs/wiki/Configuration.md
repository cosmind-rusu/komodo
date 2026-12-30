# Configuration

Komodo Tunnel reads process environment variables, role-specific JSON files written by its setup wizards, a legacy JSON file, and a simple local `.env` file. Command-line flags select client modes and can override the requested subdomain.

## Validation and defaults

The control channel uses TLS by default. Control, HTTP, HTTPS, and public TCP binds use loopback by default. A default TLS control listener still needs a certificate: startup fails unless you configure a control certificate or enable HTTPS with ACME. For a local plaintext test, use the explicit loopback example below.

Configuration errors stop startup. Unknown booleans, invalid integers or durations, malformed addresses and TCP ranges, and limits or timeouts less than or equal to zero are not replaced with defaults. Empty optional variables use the defaults shown below.

Booleans accept `1`, `true`, `yes`, or `on` for true, and `0`, `false`, `no`, or `off` for false, without case sensitivity. Durations use Go syntax such as `10s` or `1m30s`.

Set `KOMODO_DOMAIN` to a DNS hostname such as `tunnels.example.com`, without a scheme, port, path, or IP address. The server rejects `host:port`, URLs, paths, IPv4, and IPv6 values. It normalizes case and a trailing dot. `localhost` remains valid for local development.

## Server (`komodo-server`)

| Variable | Default | Description |
|----------|---------|-------------|
| `KOMODO_DOMAIN` | `localhost` | Base hostname for Host routing, certificate policy, and public URLs |
| `KOMODO_AUTH_TOKEN` | empty | Shared token for registration and dashboard access; required outside explicit loopback development; whitespace is forbidden |
| `KOMODO_CONTROL_LISTEN_ADDR` | `127.0.0.1:7000` | Complete control bind address |
| `KOMODO_HTTP_LISTEN_ADDR` | `127.0.0.1:8080` | Complete public HTTP bind address |
| `KOMODO_HTTPS_LISTEN_ADDR` | `127.0.0.1:443` | Complete public HTTPS bind address, validated when HTTPS is enabled |
| `KOMODO_CONTROL_LISTEN_HOST` | `127.0.0.1` | Legacy host used with `KOMODO_CONTROL_PORT` when the full address is unset |
| `KOMODO_HTTP_LISTEN_HOST` | `127.0.0.1` | Legacy host used with `KOMODO_HTTP_PORT` when the full address is unset |
| `KOMODO_HTTPS_LISTEN_HOST` | `127.0.0.1` | Legacy host used with `KOMODO_HTTPS_PORT` when the full address is unset |
| `KOMODO_CONTROL_PORT` | `7000` | Legacy control port |
| `KOMODO_HTTP_PORT` | `8080` | Legacy HTTP port and fallback for advertised HTTP URLs |
| `KOMODO_HTTPS_PORT` | `443` | Legacy HTTPS port and fallback for advertised HTTPS URLs |
| `KOMODO_CONTROL_TLS_MODE` | `tls` | `tls` or `plaintext`; plaintext requires an explicit insecure policy |
| `KOMODO_CONTROL_TLS_CERT` | empty | PEM certificate for control TLS; requires `KOMODO_CONTROL_TLS_KEY` |
| `KOMODO_CONTROL_TLS_KEY` | empty | PEM private key for control TLS |
| `KOMODO_HTTPS` | `false` | Enable the public HTTPS listener |
| `KOMODO_HTTPS_TLS_CERT` | empty | Manual PEM certificate for public HTTPS; requires HTTPS and its key; disables ACME |
| `KOMODO_HTTPS_TLS_KEY` | empty | PEM private key for manual public HTTPS |
| `KOMODO_ACME_EMAIL` | empty | Optional contact passed to `autocert` |
| `KOMODO_ACME_CACHE` | `certs` | Directory for ACME account and certificate state |
| `KOMODO_PUBLIC_HTTP_PORT` | empty | External HTTP port override; when empty, derives from `KOMODO_HTTP_LISTEN_ADDR`, with `KOMODO_HTTP_PORT` only as the legacy-address fallback |
| `KOMODO_PUBLIC_HTTPS_PORT` | empty | External HTTPS port override for URLs and redirects; when empty, derives from `KOMODO_HTTPS_LISTEN_ADDR`, with `KOMODO_HTTPS_PORT` only as the legacy-address fallback |
| `KOMODO_INSECURE_MODE` | empty | Explicit exception: `loopback` or `protected` |
| `KOMODO_MAX_CONTROL_CONNS` | `100` | Process-wide accepted control connections, including TLS and handshake work |
| `KOMODO_MAX_PUBLIC_HTTP_CONNS` | `1000` | Process-wide connections shared by HTTP and HTTPS |
| `KOMODO_MAX_PUBLIC_TCP_CONNS` | `1000` | Process-wide connections across all public raw TCP listeners |
| `KOMODO_MAX_STREAMS` | `1024` | Process-wide server-opened yamux streams shared by all tunnels |
| `KOMODO_MAX_STREAMS_PER_TUNNEL` | `256` | Additional server-opened yamux stream budget per tunnel |
| `KOMODO_MAX_CONNS_PER_IP` | `5` | Concurrent control connections per observed remote IP |
| `KOMODO_CONN_RATE_PER_MIN` | `30` | New control attempts per observed remote IP in a one-minute window |
| `KOMODO_TCP_PORT_RANGE` | empty | Inclusive `START-END` range from 1 to 65535; empty disables raw TCP tunnels |
| `KOMODO_TCP_LISTEN_HOST` | `127.0.0.1` | Bind host for every allocated raw TCP port |
| `KOMODO_HANDSHAKE_TIMEOUT` | `10s` | Deadline for connection establishment, TLS, registration, and `OK`; also yamux stream-open timeout |
| `KOMODO_SHUTDOWN_TIMEOUT` | `5s` | Budget for HTTP shutdown and control-handler draining |

A `*_LISTEN_ADDR` value takes precedence over its corresponding `*_LISTEN_HOST` and `*_PORT` pair. Address ports must be between 1 and 65535. For advertised URLs and redirects, an explicit `KOMODO_PUBLIC_*_PORT` override wins. Otherwise komodo derives the port from the corresponding `*_LISTEN_ADDR`; the legacy `*_PORT` is only a fallback when that full address is unavailable. Public-port overrides do not open listeners or configure forwarding.

All seven connection and stream limits must be integers greater than zero. They are finite operational starting points, not measured capacity guarantees. Socket limits reject new connections by closing them. Stream exhaustion produces 503 for CONNECT, the reverse proxy's 502 path for ordinary HTTP, or a closed public TCP connection. Per-tunnel and global stream slots roll back on acquisition or open failure and are released exactly once on full close. A half-closed stream retains both slots. CONNECT also closes its stream on HTTP/2, missing Hijacker, hijack failure, and write failure paths.

There are no memory, CPU, bandwidth, goroutine, or byte-quota limits.

## Security policies

### Token requirement

Outside explicit loopback development, `KOMODO_AUTH_TOKEN` is mandatory. On the server, the tokenless exception requires all of the following:

- `KOMODO_INSECURE_MODE=loopback`;
- control, HTTP, and enabled HTTPS binds are loopback;
- `KOMODO_TCP_LISTEN_HOST` is also loopback when raw TCP is enabled.

On the client, an empty token requires `KOMODO_INSECURE_MODE=loopback` and a loopback host in `KOMODO_SERVER`. If a token is configured, the client must present it even during local development.

The token authenticates tunnel registration and the dashboard. It does not authenticate visitors to exposed applications and is not a per-user account system.

### Plaintext exceptions

`KOMODO_CONTROL_TLS_MODE=plaintext` is never selected automatically. It requires one of these policies on both sides:

- `KOMODO_INSECURE_MODE=loopback`, with a loopback control listener and loopback `KOMODO_SERVER`;
- `KOMODO_INSECURE_MODE=protected`, declaring a separately protected network. A remote token remains mandatory.

`protected` also permits a non-loopback HTTP listener without HTTPS. Use that combination only when another trusted layer protects HTTP and dashboard Basic credentials. There is no automatic downgrade or TLS verification bypass.

### Public HTTP and HTTPS

A non-loopback HTTP listener requires `KOMODO_HTTPS=true` or `KOMODO_INSECURE_MODE=protected`. With HTTPS enabled, HTTP handles valid ACME HTTP-01 challenges when ACME is active and redirects other allowed requests to HTTPS.

Without `KOMODO_HTTPS_TLS_CERT`, enabling HTTPS creates an ACME manager with HTTP-01 and TLS-ALPN-01 support. The same manager can supply the control certificate. Set the client's `KOMODO_TLS_SERVER_NAME` to a name covered by that certificate, normally the base domain.

With `KOMODO_HTTPS_TLS_CERT` and `KOMODO_HTTPS_TLS_KEY`, public HTTPS uses the manual certificate and ACME is disabled. This certificate is not reused implicitly for control. Configure `KOMODO_CONTROL_TLS_CERT` and `KOMODO_CONTROL_TLS_KEY` separately when control uses TLS.

Manual certificates are loaded at startup and require a restart after replacement. ACME certificates use the manager's automatic renewal and persistent cache. Real ACME issuance and renewal were not externally validated during this change.

ACME and redirects accept the base domain or one valid label belonging to an active HTTP tunnel. Unknown, nested, unrelated, and raw TCP names are rejected. Removing a tunnel blocks future policy approvals for its name, but does not delete a certificate already in the cache. Redirects reject invalid Host values with 400 and no `Location`; valid redirects return 301 and preserve path and query.

## Public ACME example

```env
KOMODO_DOMAIN=tunnels.example.com
KOMODO_AUTH_TOKEN=paste-the-generated-token-here
KOMODO_CONTROL_LISTEN_ADDR=0.0.0.0:7000
KOMODO_HTTP_LISTEN_ADDR=0.0.0.0:80
KOMODO_HTTPS_LISTEN_ADDR=0.0.0.0:443
KOMODO_CONTROL_TLS_MODE=tls
KOMODO_HTTPS=true
KOMODO_ACME_EMAIL=admin@example.com
KOMODO_ACME_CACHE=/var/lib/komodo/certs
KOMODO_MAX_CONNS_PER_IP=5
KOMODO_CONN_RATE_PER_MIN=30
KOMODO_MAX_CONTROL_CONNS=100
KOMODO_MAX_PUBLIC_HTTP_CONNS=1000
KOMODO_MAX_PUBLIC_TCP_CONNS=1000
KOMODO_MAX_STREAMS=1024
KOMODO_MAX_STREAMS_PER_TUNNEL=256
```

Public ports 80 and 443 must reach the corresponding listeners, and port 7000 must accept raw TCP with TLS. Configure DNS for both the base domain and its wildcard. Persist and protect the ACME cache.

Client:

```env
KOMODO_SERVER=tunnels.example.com:7000
KOMODO_AUTH_TOKEN=paste-the-generated-token-here
KOMODO_CONTROL_TLS_MODE=tls
KOMODO_TLS_SERVER_NAME=tunnels.example.com
```

## Manual certificate and private CA example

Server:

```env
KOMODO_DOMAIN=tunnels.example.com
KOMODO_AUTH_TOKEN=paste-the-generated-token-here
KOMODO_CONTROL_LISTEN_ADDR=0.0.0.0:7000
KOMODO_HTTP_LISTEN_ADDR=0.0.0.0:80
KOMODO_HTTPS_LISTEN_ADDR=0.0.0.0:443
KOMODO_CONTROL_TLS_MODE=tls
KOMODO_CONTROL_TLS_CERT=/etc/komodo/tls/server.crt
KOMODO_CONTROL_TLS_KEY=/etc/komodo/tls/server.key
KOMODO_HTTPS=true
KOMODO_HTTPS_TLS_CERT=/etc/komodo/tls/server.crt
KOMODO_HTTPS_TLS_KEY=/etc/komodo/tls/server.key
```

Client:

```env
KOMODO_SERVER=tunnels.example.com:7000
KOMODO_AUTH_TOKEN=paste-the-generated-token-here
KOMODO_CONTROL_TLS_MODE=tls
KOMODO_TLS_SERVER_NAME=tunnels.example.com
KOMODO_TLS_CA_FILE=/etc/komodo/tls/private-ca.pem
```

The certificate needs a SAN covering `tunnels.example.com` for control verification. A certificate used for public wildcard HTTP tunnels also needs `*.tunnels.example.com`. See [Server Setup](Server-Setup.md) for a disposable OpenSSL example.

## Explicit local development without TLS

Set these on both server and client:

```env
KOMODO_CONTROL_TLS_MODE=plaintext
KOMODO_INSECURE_MODE=loopback
```

Keep the default loopback addresses and use `KOMODO_DOMAIN=localhost` on the server and `KOMODO_SERVER=localhost:7000` on the client. An empty token is allowed only under this policy. This mode provides neither encryption nor certificate-based server authentication.

For a protected-network plaintext exception, set `KOMODO_CONTROL_TLS_MODE=plaintext` and `KOMODO_INSECURE_MODE=protected` on both sides and configure a token. Do not use this as a public migration path.

## Client (`komodo`)

| Variable | Default | Description |
|----------|---------|-------------|
| `KOMODO_SERVER` | `localhost:7000` | Control address in `host:port` form |
| `KOMODO_AUTH_TOKEN` | empty | Token matching the server; required outside explicit loopback development |
| `KOMODO_CONTROL_TLS_MODE` | `tls` | Must match the server transport |
| `KOMODO_TLS_SERVER_NAME` | host from `KOMODO_SERVER` | DNS name or IP used for SNI and certificate verification |
| `KOMODO_TLS_CA_FILE` | empty | PEM file with one or more private CA certificates added to system roots |
| `KOMODO_INSECURE_MODE` | empty | `loopback` or `protected` under the same policy as the server |
| `KOMODO_HANDSHAKE_TIMEOUT` | `10s` | Total budget for five TCP attempts and waits, TLS, handshake write, and response read |
| `KOMODO_SUBDOMAIN` | empty | Fixed HTTP subdomain; `--sub` takes precedence |
| `KOMODO_HTTP_PORT` | `8080` | Legacy fallback only if the server does not return a public URL |

The client uses TLS 1.2 or newer and the `komodo/1` ALPN. It verifies the certificate chain and `KOMODO_TLS_SERVER_NAME`; there is no skip-verification option. A private CA file is read again for each connection and reconnection. An unreadable file or one without valid PEM certificates fails the connection. Mutual TLS is not implemented.

When opening several HTTP ports in one command, the fixed subdomain applies only to the first port. Raw TCP tunnels do not use a custom HTTP subdomain.

## Loading order and role files

Each binary fills only variables that are still empty. The effective precedence, highest first, is:

1. Variables already present in the process environment.
2. A local `.env` file.
3. Legacy `config.json`, filtered so only keys belonging to that role are loaded.
4. The role JSON: `server.json` for the server or `client.json` for the client.

Role paths are:

- Windows: `%APPDATA%\komodo\server.json` and `%APPDATA%\komodo\client.json`. If `APPDATA` is empty, `%USERPROFILE%\komodo\` is used.
- Linux and macOS: `$HOME/komodo/server.json` and `$HOME/komodo/client.json`. If `HOME` is empty, `./komodo/` is used.
- Legacy migration file: `config.json` in the same directory.

The legacy file is read for migration but never rewritten or deleted. Running each role's wizard creates its own JSON file. There is no automatic rewrite of legacy values. New role files are written with restrictive permissions where the operating system supports them; protect existing configuration files and their parent directories as well.

For `.env`, the loader prefers a file beside the executable when it exists. Otherwise it reads `.env` in the current working directory. Unlike older versions, a valid role or legacy JSON does not stop the remaining sources from being considered: higher-priority values win because lower-priority loaders only fill empty variables.

## `.env` syntax

The parser handles blank lines, comments whose first non-space character is `#`, and `KEY=VALUE` entries. It splits on the first `=` and trims whitespace around keys and values.

It does not support shell execution, variable expansion, `export` syntax, or quote removal:

```env
# Wrong: this entire expression becomes the token
KOMODO_AUTH_TOKEN=$(openssl rand -hex 32)

# Wrong for most tokens: quotes become part of the value
KOMODO_AUTH_TOKEN="abc123"

# Right: paste the generated value
KOMODO_AUTH_TOKEN=abc123
```

Generate a token in your shell with `openssl rand -hex 32`, or let the server wizard generate one. Store configuration and private keys outside source control and restrict their read permissions.

## Wizard behavior

`komodo-server --setup` generates a 64-character hexadecimal token and saves `server.json`. For a non-localhost domain, it offers ACME. Choosing ACME sets public wildcard listeners and HTTP port 80. Declining ACME requires paths to a signed certificate and private key; the wizard configures that pair for both control and public HTTPS. For `localhost`, it selects explicit loopback plaintext development.

`komodo --setup` saves `client.json` with the server address, token, optional subdomain, and TLS settings. A loopback server selects explicit plaintext development. A remote server requires a token. The wizard does not prompt for every advanced variable, so edit the role JSON or use environment variables for private CA, custom limits, and other settings.

In an interactive terminal, the server starts its wizard without `--setup` when `KOMODO_DOMAIN` is absent. The client does the same when `KOMODO_SERVER` is absent and no positional arguments were supplied, then prompts for a local port if needed. Wizard values apply to the current process and are saved for later runs.
