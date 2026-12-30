# Quick Start

This example exposes `localhost:3000` through `tunnels.example.com` with direct ACME for public HTTPS and the control certificate. Replace the domain and token with your own values. For a local-only test, use the explicit loopback example at the end.

## 1. Prepare DNS, firewall rules, and authentication

Point both `tunnels.example.com` and `*.tunnels.example.com` to the server. Allow inbound TCP on `7000` for TLS control, `80` for ACME challenges and redirects, and `443` for public HTTPS.

Create a long random token on the server and keep it available for the client:

```bash
export KOMODO_AUTH_TOKEN="$(openssl rand -hex 32)"
printf 'Client token: %s\n' "$KOMODO_AUTH_TOKEN"
```

A token is required outside explicit loopback development. Default bind addresses are loopback, so the public listeners below are intentional.

## 2. Start the server

```bash
export KOMODO_DOMAIN=tunnels.example.com
export KOMODO_CONTROL_LISTEN_ADDR=0.0.0.0:7000
export KOMODO_HTTP_LISTEN_ADDR=0.0.0.0:80
export KOMODO_HTTPS_LISTEN_ADDR=0.0.0.0:443
export KOMODO_CONTROL_TLS_MODE=tls
export KOMODO_HTTPS=true
export KOMODO_ACME_EMAIL=admin@example.com
export KOMODO_ACME_CACHE=/var/lib/komodo/certs
./komodo-server
```

With no manual HTTPS certificate, ACME supplies public HTTPS and can also supply control TLS. Persist the cache. Certificate issuance requires working DNS and reachable ports; it was not tested against a real CA during this change.

You can instead run `./komodo-server --setup`. The wizard generates a token and saves `server.json`. For a non-localhost domain it offers ACME. Declining ACME requires paths to a signed certificate and key, which it configures for control and public HTTPS.

## 3. Start your local application

Make sure it responds on the client machine:

```bash
curl http://localhost:3000
```

The client refuses to register a port when its initial connection to that local port fails.

## 4. Start the client

```bash
export KOMODO_SERVER=tunnels.example.com:7000
export KOMODO_AUTH_TOKEN='paste-the-server-token-here'
export KOMODO_CONTROL_TLS_MODE=tls
export KOMODO_TLS_SERVER_NAME=tunnels.example.com
./komodo 3000
```

The client verifies the server certificate with system roots. If you use a private CA, also set:

```bash
export KOMODO_TLS_CA_FILE=/path/to/private-ca.pem
```

The server name must match a DNS or IP SAN in the certificate. There is no option to skip verification.

After registration, output looks like:

```text
  Tunnel ready!

  Local   → http://localhost:3000
  Public  → https://a3f1c9d4e2b8.tunnels.example.com

  Press Ctrl+C to stop
```

Use the URL printed by your client. The random ID in this example is not a value you should expect to receive.

For a fixed name, run `./komodo --sub myapp 3000` and use `myapp.tunnels.example.com` if that subdomain is available.

## 5. Test the tunnel

Open the printed URL or run:

```bash
curl https://a3f1c9d4e2b8.tunnels.example.com/
```

The base-domain dashboard requires authentication. Use Basic username `komodo` and the same token as password. For JSON:

```bash
curl -H "Authorization: Bearer paste-the-server-token-here" \
  https://tunnels.example.com/_komodo/tunnels
```

Stop the client with Ctrl+C. Closing its control session removes the tunnel from the server registry and releases a raw TCP port if one was allocated.

## Local-only test without TLS

TLS remains the default even with loopback binds. For an explicitly unencrypted local test, set on both server and client:

```bash
export KOMODO_CONTROL_TLS_MODE=plaintext
export KOMODO_INSECURE_MODE=loopback
```

Use the default `KOMODO_DOMAIN=localhost`, default loopback listeners, and `KOMODO_SERVER=localhost:7000`. Only this explicit all-loopback policy allows an empty token. If you set a token on the server, configure the same token on the client.

For local DNS-independent HTTP testing, set Host explicitly because wildcard resolution for `*.localhost` varies by system:

```bash
curl -H 'Host: a3f1c9d4e2b8.localhost' http://127.0.0.1:8080/
```

Use an active ID printed by the client. Local dashboard access without a token also requires a loopback request address under the same explicit policy.

## Next steps

- [Client Usage](Client-Usage.md) for multiple ports, raw TCP, and reconnection
- [Configuration](Configuration.md) for every variable and role-specific files
- [Server Setup](Server-Setup.md) for manual certificates, Docker, and systemd
- [Troubleshooting](Troubleshooting.md) if TLS, registration, or the printed URL fails
