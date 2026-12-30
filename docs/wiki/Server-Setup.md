# Server Setup

An internet-facing server needs control and public listeners, certificates, DNS, and advertised URLs that describe the same topology. The defaults bind only to loopback, so public exposure requires explicit addresses.

## Prerequisites

- A host with public routes to the ports you will use.
- A base domain such as `tunnels.example.com`.
- DNS records for both the base domain and `*.tunnels.example.com`, pointing to the same komodo-server instance.
- A shared random token stored with restricted read access. It is required outside explicit loopback development.
- A control TLS certificate, or direct ACME configuration that can supply one.
- Inbound access to the control listener and the public HTTP or HTTPS listeners.
- For raw TCP, a configured allocation range, explicit public bind host, and inbound access to those ports.

A single base-domain DNS record is not enough for random or custom HTTP subdomains. A platform that provides only one HTTP hostname and no raw TCP control route does not satisfy these requirements.

Install the server using [Installation](Installation.md), then configure it using [Configuration](Configuration.md).

## Public ACME configuration

Use this configuration when public ports 80 and 443 reach komodo-server directly and you want ACME to supply both public HTTPS and control TLS:

```env
KOMODO_DOMAIN=tunnels.example.com
KOMODO_AUTH_TOKEN=paste-a-long-random-token-here
KOMODO_CONTROL_LISTEN_ADDR=0.0.0.0:7000
KOMODO_HTTP_LISTEN_ADDR=0.0.0.0:80
KOMODO_HTTPS_LISTEN_ADDR=0.0.0.0:443
KOMODO_CONTROL_TLS_MODE=tls
KOMODO_HTTPS=true
KOMODO_ACME_EMAIL=admin@example.com
KOMODO_ACME_CACHE=/var/lib/komodo/certs
```

Start the server from the environment where these values are set:

```bash
./komodo-server
```

The ACME HTTP-01 listener must be reachable on public port 80. HTTPS normally uses 443 and also supports TLS-ALPN-01. Both base and wildcard records must resolve correctly, and the service account must be able to write to the cache directory.

The host policy allows the base domain and one label belonging to an active HTTP tunnel. Unknown, nested, and unrelated names do not pass the policy. Removing a tunnel blocks future approvals for its subdomain, although an existing cached certificate is not deleted. HTTP redirects validate Host and return 400 without `Location` for invalid values.

Public URLs use HTTPS and omit port 443. Without an override, komodo derives advertised ports from `KOMODO_HTTP_LISTEN_ADDR` and `KOMODO_HTTPS_LISTEN_ADDR`. The legacy `KOMODO_HTTP_PORT` and `KOMODO_HTTPS_PORT` are fallbacks only when the full listen address is unavailable. If an external router maps different public ports, set `KOMODO_PUBLIC_HTTP_PORT` and `KOMODO_PUBLIC_HTTPS_PORT`. These overrides change URLs and redirects, not the bind or forwarding configuration.

Real certificate issuance and renewal were not tested against Let's Encrypt during this change. Validate DNS, firewall rules, HTTP-01 or TLS-ALPN-01, cache persistence, and renewal in your environment before relying on ACME.

## Manual certificates and private CA

Manual public HTTPS and control certificates are configured independently. You may use the same pair in both places when its SANs cover every required name:

```env
KOMODO_DOMAIN=tunnels.example.com
KOMODO_AUTH_TOKEN=paste-a-long-random-token-here
KOMODO_CONTROL_LISTEN_ADDR=0.0.0.0:7000
KOMODO_HTTP_LISTEN_ADDR=0.0.0.0:80
KOMODO_HTTPS_LISTEN_ADDR=0.0.0.0:443
KOMODO_CONTROL_TLS_CERT=/etc/komodo/tls/server.crt
KOMODO_CONTROL_TLS_KEY=/etc/komodo/tls/server.key
KOMODO_HTTPS=true
KOMODO_HTTPS_TLS_CERT=/etc/komodo/tls/server.crt
KOMODO_HTTPS_TLS_KEY=/etc/komodo/tls/server.key
```

The client verifies `KOMODO_TLS_SERVER_NAME`, which defaults to the host in `KOMODO_SERVER`:

```env
KOMODO_SERVER=tunnels.example.com:7000
KOMODO_AUTH_TOKEN=paste-the-same-token-here
KOMODO_TLS_SERVER_NAME=tunnels.example.com
KOMODO_TLS_CA_FILE=/etc/komodo/tls/private-ca.pem
```

The control certificate needs `DNS:tunnels.example.com` in its SAN. A public certificate for wildcard HTTP tunnels also needs `DNS:*.tunnels.example.com`. An IP control address requires an IP SAN instead. The private CA file is added to system roots and must contain valid PEM certificates.

For a disposable Bash-only test setup, the following commands create a private CA and a signed server certificate. Run them in a dedicated temporary directory, protect the generated keys, and do not reuse this CA for a public deployment:

```bash
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -subj "/CN=komodo disposable test CA" \
  -addext "basicConstraints=critical,CA=true" \
  -keyout private-ca.key -out private-ca.pem

openssl req -newkey rsa:2048 -nodes \
  -subj "/CN=tunnels.example.com" \
  -addext "subjectAltName=DNS:tunnels.example.com,DNS:*.tunnels.example.com" \
  -keyout server.key -out server.csr

openssl x509 -req -in server.csr \
  -CA private-ca.pem -CAkey private-ca.key -CAcreateserial \
  -days 30 -out server.crt \
  -extfile <(printf 'subjectAltName=DNS:tunnels.example.com,DNS:*.tunnels.example.com\nextendedKeyUsage=serverAuth\n')
```

Use the resulting paths in the manual configuration above. The automated tests generate ephemeral certificates in Go instead; these shell commands are operator examples, not evidence of external CA or ACME validation.

Manual certificates are loaded at startup and are not watched for changes. Restart the server after replacing them. The client reads its CA file again on every connection and reconnection.

## Local-only development

The default bind addresses are loopback, but TLS still needs a certificate. For an explicitly unencrypted local test, keep those addresses and set on both sides:

```env
KOMODO_DOMAIN=localhost
KOMODO_CONTROL_TLS_MODE=plaintext
KOMODO_INSECURE_MODE=loopback
```

Use `KOMODO_SERVER=localhost:7000` on the client. An empty token is allowed only when every enabled listener is loopback and this policy is explicit. If the server has a token, the client must still present it.

`KOMODO_INSECURE_MODE=protected` is a separate declaration for a protected network. It permits plaintext when `KOMODO_CONTROL_TLS_MODE=plaintext`, and permits public HTTP without HTTPS. It does not remove the remote token requirement and is not a recommended public migration path.

## systemd service

The following Linux example uses a dynamic service account, persistent state, and manual certificate paths. Adapt it to your certificate layout and distribution. The capability setting permits binding to ports 80 and 443 without running as root.

Create `/etc/komodo/komodo-server.env` with the desired configuration. Use an absolute `KOMODO_ACME_CACHE=/var/lib/komodo/certs` for ACME, or absolute manual certificate paths. Then create `/etc/systemd/system/komodo-server.service`:

```ini
[Unit]
Description=komodo HTTP and TCP tunnel server
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/komodo/komodo-server.env
ExecStart=/usr/local/bin/komodo-server
Restart=on-failure
RestartSec=5
DynamicUser=yes
StateDirectory=komodo
WorkingDirectory=/var/lib/komodo
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
```

Enable and inspect the service:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now komodo-server
sudo systemctl status komodo-server
journalctl -u komodo-server
```

Ensure the service account can read certificates and keys but unrelated users cannot. SIGINT and SIGTERM initiate bounded shutdown using `KOMODO_SHUTDOWN_TIMEOUT`, default 5 seconds. A timeout is an error and does not guarantee that every active byte or hijacked connection drains.

## Docker Compose

The supplied Compose example builds only the server and configures public wildcard listeners, TLS control, and HTTPS with ACME. It requires both values in the shell running Compose:

```bash
export KOMODO_DOMAIN=tunnels.example.com
export KOMODO_AUTH_TOKEN="$(openssl rand -hex 32)"
docker compose up -d
```

The example publishes:

- control port `7000`;
- HTTP port `80` for ACME challenges and redirects;
- HTTPS port `443`;
- raw TCP range `20000-20099`, mapped to the same container range.

It sets `KOMODO_TCP_LISTEN_HOST=0.0.0.0` and mounts `./certs` at `/app/certs` for ACME state. Allow the control, HTTP, HTTPS, and intended TCP ports through external firewalls. The previous 8080 mapping is not part of this HTTPS example.

`.dockerignore` keeps local environment files, certificate material, VCS metadata, native binaries, logs, and build artifacts out of the Docker build context. It does not protect secrets mounted or injected at runtime.

The image build and Compose startup were not executed during this change. The files were reviewed statically. ACME and public reachability still require environment-specific validation.

## Reverse proxies and hosted platforms

The control port requires raw TCP forwarding with TLS. An HTTP-only reverse proxy cannot accept the komodo client handshake. Public HTTP routing must preserve the subdomain in Host, including for WebSocket upgrades and streaming responses.

When a proxy terminates public TLS and forwards HTTP to komodo, a non-loopback internal HTTP listener requires `KOMODO_INSECURE_MODE=protected`. Use that only if the internal network is actually protected. Keep control TLS enabled with its own certificate. The client prints `https` only when Komodo Tunnel's own HTTPS mode is enabled, so externally terminated TLS can make the printed scheme differ from the public URL.

When komodo terminates HTTPS, its own Host policy and redirects apply. A reverse proxy in front should still restrict unrelated hosts and preserve the expected Host and SNI values.

The server stores active tunnel state in memory. Keep control and public traffic on the same instance and do not assume horizontal scaling will work.

## Internet-facing checklist

- Set a long random `KOMODO_AUTH_TOKEN`; startup rejects tokenless non-loopback listeners.
- Keep control TLS enabled and verify the server certificate. Use plaintext only under an explicit loopback or protected-network policy.
- Protect exposed applications independently. Registration and dashboard authentication do not authenticate public visitors.
- Serve the dashboard through HTTPS outside a protected network. Public HTTP without HTTPS is rejected unless `KOMODO_INSECURE_MODE=protected` is explicit.
- Open only required ports and restrict source addresses for sensitive raw TCP services where your network allows it.
- Review global and per-IP limits. They do not cap memory, CPU, bandwidth, goroutines, or bytes.
- Persist and protect ACME state and private keys. Restart after replacing manual certificates.
- Test reconnection, immediate raw TCP connection after `OK`, and bounded shutdown in your environment.
- Do not treat the presence of Docker configuration as proof of external connectivity or production readiness.
