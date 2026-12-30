# Komodo Tunnel wiki

Komodo Tunnel is a self-hosted HTTP and raw TCP tunnel client and server written in Go. It exposes a local port through your own reachable server. HTTP tunnels use subdomains of your base domain; raw TCP tunnels use ports allocated from a configured range.

There is no Komodo Tunnel account or hosted control plane. Your infrastructure, provider quotas, network, and Komodo Tunnel's connection and stream limits still apply.

TLS and certificate verification protect the client-to-server control connection and its yamux streams by default. Listeners bind to loopback by default, and public exposure requires explicit addresses and a token. Plaintext is available only through an explicit loopback or protected-network exception.

## Pages

| Page | Description |
|------|-------------|
| [Installation](Installation.md) | Binaries, source builds, Docker, and release targets |
| [Quick Start](Quick-Start.md) | Configure TLS and authentication, then expose a local HTTP port |
| [Server Setup](Server-Setup.md) | DNS, certificates, ACME, Docker, and systemd |
| [Client Usage](Client-Usage.md) | HTTP, TCP, TLS, subdomains, and reconnection |
| [Configuration](Configuration.md) | Variables, defaults, role files, and migration |
| [Architecture](Architecture.md) | Handshake, routing, yamux, limits, and state |
| [Troubleshooting](Troubleshooting.md) | Connection, TLS, DNS, dashboard, and proxy failures |
| [Release Process](Release-Process.md) | Tags, GoReleaser, artifacts, and publication |

Start with the main [README](../../README.md) for the security model, migration steps, and current limitations. Public HTTPS and control TLS protect different hops. Neither authenticates visitors to an exposed application, and raw TCP services still need their own protocol protection.
