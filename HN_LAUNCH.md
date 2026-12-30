# Show HN: Komodo Tunnel, materiales de lanzamiento

## Título

```text
Show HN: Komodo Tunnel, a self-hosted HTTP/TCP tunnel written in Go
```

Alternativa más centrada en el caso de uso:

```text
Show HN: Komodo Tunnel, expose localhost through your own server and domain
```

## Primer comentario

```text
Hey HN! I built Komodo Tunnel, a small self-hosted tunnel client and server in Go. It
exposes a local HTTP service on a subdomain of your own domain, or a local TCP
service on a public port allocated by your server.

I wanted a direct setup without a separate hosted control plane. You run
komodo-server on a reachable host, run komodo next to the local application, and
connect the two with a shared token. Each tunnel uses yamux to multiplex
streams over one TLS connection.

What the current source does:
• HTTP and raw TCP tunnels
• TLS 1.2+ for control and yamux data, with certificate verification
• Manual certificates/private CAs or shared ACME for control and public HTTPS
• Loopback listeners by default and required tokens outside explicit local use
• Random 12-character HTTP subdomain IDs, or a requested fixed subdomain
• Multiple local ports from one client process
• WebSocket, SSE, long-polling, and streaming HTTP passthrough
• Global connection and stream limits, per-IP controls, and per-tunnel stream budgets
• An authenticated dashboard and JSON endpoint with reduced metadata
• Separate server.json/client.json setup files with legacy config migration

What it does not do:
• UDP
• Per-user accounts, mutual TLS, or authentication for public visitors
• End-to-end encryption of every hop, including localhost or public raw TCP
• Persistent or shared tunnel state across server replicas
• Memory, CPU, bandwidth, goroutine, or byte-quota limits

Those boundaries matter if you want to expose something sensitive. The token
authenticates registration and the dashboard, not visitors to your application.
The exposed application still needs its own security. Plaintext control exists
only as an explicit loopback or protected-network exception; there is no
automatic downgrade or skip-verification option.

ACME policy is limited to the base domain and active HTTP tunnel names, and
HTTPS redirects validate Host. Those paths have local tests. Real certificate
issuance and renewal were not tested during this change. Docker and Compose
were reviewed statically, not built or started. The local race detector remains unverified because CGO/gcc is
unavailable. Linux CI now declares the race test, but that job has not been
executed or observed for this change.

The source is Apache 2.0:
  [insert the public repository URL before posting]

Build with Go 1.26.3 or newer:
  go build -o komodo-server ./cmd/komodo-server
  go build -o komodo ./cmd/komodo

Then run ./komodo-server --setup and ./komodo --setup, or use the environment
variables in the README. The server wizard generates a token and configures
ACME or manual certificates. A normal HTTP tunnel looks like:
  ./komodo 3000

The README covers public bind addresses, certificate SANs, private CAs,
migration from plaintext, role-specific config files, and dashboard API auth.
The Compose example uses ACME and publishes a bounded raw TCP range.

Previous release artifacts should not be assumed to contain the current
source changes. I will verify and publish new artifacts before announcing these
features as part of a downloadable release.

I would especially like feedback on the certificate and migration model, the
connection/stream limits, and whether the remaining trust boundaries are clear.
What would you need before using this for your own development tunnels?
```

## Antes de publicar

1. Comprueba que el enlace del repositorio abre la versión que quieres mostrar y que las instrucciones del README funcionan desde un entorno limpio.
2. Publica los binarios de Komodo Tunnel y comprueba los archivos y checksums antes de anunciar la versión.
3. Si cambia el protocolo o la seguridad, actualiza el comentario y el README a la vez. No uses frases como «sin límites», «cero configuración», «cifrado de extremo a extremo» o «siempre disponible».
4. No afirmes validación de Docker, ACME real, `-race` sin evidencia nueva. Las pruebas funcionales de límites no son benchmarks ni pruebas de carga.
5. Responde con detalles técnicos y reconoce las limitaciones cuando alguien las señale. No inventes usuarios, métricas, pruebas de carga ni testimonios para defender el proyecto.
6. Conserva las preguntas concretas del final. Sirven para pedir revisión sobre decisiones reales, no solo para pedir valoración genérica.
