# Client Usage

The `komodo` client connects local ports on its own machine to `komodo-server`. It always dials `localhost:<port>`; there is no flag for forwarding a different local hostname or a remote third machine.

## Setup and basic commands

```bash
./komodo --setup             # Run the interactive configuration wizard
./komodo 3000                # Expose localhost:3000 over HTTP
./komodo 3000 4000 5000      # Open three independent HTTP tunnels
./komodo --sub myapp 3000    # Request a fixed HTTP subdomain
./komodo --tcp 22            # Expose localhost:22 through a public raw TCP port
./komodo -h                  # Show command help
./komodo -v                  # Show the compiled version string
```

Start the local applications first. Before connecting to the server, the client opens one extra TCP connection to each requested port with a two-second timeout. It closes the probe immediately without sending data so a sequential service can accept the next connection. The probe may appear in logs as a connection with no request.

In an interactive terminal, running without arguments starts the wizard when `KOMODO_SERVER` is unset, then asks for a port when needed. Non-interactive use requires ports as arguments; the server address can come from the default, saved files, or the environment.

The wizard saves `client.json`, separate from `server.json`. A remote server requires a token. A loopback server selects explicit plaintext development. See [Configuration](Configuration.md) for migration from legacy `config.json`.

## TLS and authentication

TLS is the default control transport. A typical remote client configuration is:

```bash
export KOMODO_SERVER=tunnels.example.com:7000
export KOMODO_AUTH_TOKEN='paste-the-server-token-here'
export KOMODO_TLS_SERVER_NAME=tunnels.example.com
./komodo 3000
```

`KOMODO_CONTROL_TLS_MODE=tls` is already the default. The client verifies the certificate with system roots, TLS 1.2 or newer, and the `komodo/1` ALPN. `KOMODO_TLS_SERVER_NAME` defaults to the host in `KOMODO_SERVER` and controls both SNI and DNS or IP verification.

For a private CA:

```bash
export KOMODO_TLS_CA_FILE=/path/to/private-ca.pem
```

The file must contain valid PEM certificates and is added to system roots. It is read again on each connection and reconnection. There is no skip-verification option and no mutual TLS.

The token is mandatory outside explicit loopback development and cannot contain whitespace. If the server has a token, the client must present the same value even locally.

For explicit local plaintext development, set on both sides:

```bash
export KOMODO_CONTROL_TLS_MODE=plaintext
export KOMODO_INSECURE_MODE=loopback
```

Use `KOMODO_SERVER=localhost:7000` and keep server listeners on loopback. Only this explicit local policy permits an empty token. `KOMODO_INSECURE_MODE=protected` is a separate protected-network exception and still requires a remote token. It does not provide encryption or certificate-based server authentication.

A new TLS client cannot connect to an old plaintext server without this explicit compatibility configuration, and an old plaintext client cannot connect to a new TLS server. There is no automatic downgrade.

## HTTP tunnels

HTTP is the default mode. The server proxies requests to the local HTTP service and supports streaming responses, Server-Sent Events, long polling, and upgrades such as WebSocket.

```bash
./komodo 3000
# Example with direct HTTPS on port 443:
# https://a3f1c9d4e2b8.tunnels.example.com
```

The generated ID is 12 hexadecimal characters. It is assigned again when a new tunnel is registered, so do not treat a random URL as permanent.

The public `Host` value is preserved for the local application. Applications that generate absolute links must also handle the public scheme and forwarding headers correctly, especially when an external proxy terminates TLS.

HTTP mode expects the local service to speak HTTP. To carry another protocol, including a service with its own TLS listener, use raw TCP mode.

## Multiple ports

```bash
./komodo 3000 4000 5000
```

Each port gets a separate control connection and yamux session. The default server limit of five concurrent control connections per source IP therefore applies to tunnels, not to the number of client processes. The process-wide default is 100 accepted control connections.

`--sub` and `KOMODO_SUBDOMAIN` apply only to the first port and only in HTTP mode. Other ports receive random IDs.

The server also has a default global budget of 1024 server-opened streams shared by all tunnels, plus a budget of 256 streams per tunnel. HTTP keep-alive can reuse a stream for multiple requests. Reaching either stream budget or a connection limit rejects or closes new affected work until capacity is released.

## Fixed subdomains

```bash
./komodo --sub myapp 3000
```

The server normalizes the requested name to lowercase. The result must have 1 to 63 letters, digits, or hyphens, and cannot start or end with a hyphen. Registration fails if another active tunnel already owns the name. The name becomes available after that tunnel closes, but another client can claim it first.

A fixed name provides stable routing while you can retain it. It does not reserve the name across server restarts or while your client is disconnected. ACME policy approval for a subdomain also depends on its tunnel being active.

## Raw TCP tunnels

Set an allocation range and explicit public bind host on the server first:

```bash
export KOMODO_TCP_PORT_RANGE=20000-20100
export KOMODO_TCP_LISTEN_HOST=0.0.0.0
./komodo-server
```

Then expose the local TCP service:

```bash
./komodo --tcp 5432
# Example result: tcp://tunnels.example.com:20000
```

Use the printed host and port in the client for that service. Every public port must be reachable through the host firewall and any container or provider networking. The server binds and starts the listener before sending `OK`, so an immediate connection does not need to wait for a later bind. The allocated port can still change when the tunnel is re-created.

Control TLS protects the client-to-server connection and yamux data by default. Raw TCP adds no separate authentication or encryption between public visitors and the exposed protocol. Use the service's own protections and restrict public access before exposing SSH, a database, or another sensitive service. UDP is not supported.

## Reconnection and shutdown

After a session drops, the client waits three seconds and then retries. Failed registration attempts retry every five seconds. A random HTTP ID or raw TCP port can change after reconnecting; the client prints an updated URL when that happens.

`KOMODO_HANDSHAKE_TIMEOUT`, default 10 seconds, covers five TCP attempts and waits, TLS, handshake write, and response read. The client CA file is read again for each retry.

Ctrl+C stops the client process. Active public connections tied to its closed yamux sessions end with those sessions. Bidirectional copies preserve half-close semantics while a session remains active, allowing a response to finish after the request sender closes its writing direction.

## Environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `KOMODO_SERVER` | `localhost:7000` | Control address in `host:port` form |
| `KOMODO_AUTH_TOKEN` | empty | Shared token required outside explicit loopback development |
| `KOMODO_CONTROL_TLS_MODE` | `tls` | `tls` or explicit `plaintext`, matching the server |
| `KOMODO_TLS_SERVER_NAME` | host from `KOMODO_SERVER` | DNS name or IP for SNI and certificate verification |
| `KOMODO_TLS_CA_FILE` | empty | Additional private CA certificates in PEM format |
| `KOMODO_INSECURE_MODE` | empty | `loopback` or `protected` exception |
| `KOMODO_HANDSHAKE_TIMEOUT` | `10s` | Total connection and registration timeout |
| `KOMODO_SUBDOMAIN` | empty | Fixed HTTP subdomain, overridden by `--sub` |
| `KOMODO_HTTP_PORT` | `8080` | Legacy fallback only if the server does not return a URL |

See [Configuration](Configuration.md) for role paths, `.env` syntax, strict validation, and precedence.
