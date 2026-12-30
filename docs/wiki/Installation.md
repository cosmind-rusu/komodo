# Installation

Run `komodo-server` on your public host and `komodo` beside your application. Use matching versions. If upgrading, follow the [migration guide](../../README.md#migration-and-compatibility).

## Release artifacts

The release configuration targets these platforms.

| Platform | Architectures |
|----------|---------------|
| Linux | amd64, arm64 |
| macOS | amd64, arm64 |
| Windows | amd64 |

Archives use the project name, version, OS, and architecture in their filenames. Windows artifacts are ZIP files; other platforms use tar archives. Each archive includes the client, server, README, and license. A separate `checksums.txt` is generated for release artifacts.

Extract the archive, compare its checksum with the release checksums, and place the binaries somewhere suitable for your user or service account. On Unix-like systems, putting them in a directory on `PATH` avoids the `./` prefix used in the examples.

Release automation creates drafts. Verify publication and the contents of the archive before installation.

## Build from source

Run the commands below from the repository root. Building requires [Go](https://go.dev/dl/) 1.26.3 or newer. The canonical module path is `github.com/cosmind-rusu/komodo`.

```bash
go build -o komodo-server ./cmd/komodo-server
go build -o komodo ./cmd/komodo
```

Verify the binaries:

```bash
./komodo -v
./komodo-server -v
```

A direct source build reports `dev`. Version, commit, and date are injected by GoReleaser for release builds.

### Cross-compilation

The binaries build with CGO disabled in release automation. For example, to build a Linux arm64 server from another development machine:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o komodo-server-linux-arm64 ./cmd/komodo-server
```

Run a smoke test on each target before deployment.

## Docker

The repository's `docker-compose.yml` builds only the server and configures public wildcard listeners, TLS control, and HTTPS with ACME. Before starting it:

1. Set `KOMODO_DOMAIN` and `KOMODO_AUTH_TOKEN` in the shell running Compose. Both are required by the file's interpolation.
2. Confirm base and wildcard DNS, plus routes to control `7000`, HTTP `80`, and HTTPS `443`.
3. Confirm the raw TCP range and firewall rules if you will use `--tcp`.

```bash
export KOMODO_DOMAIN=tunnels.example.com
export KOMODO_AUTH_TOKEN="$(openssl rand -hex 32)"
docker compose up -d
```

The example publishes control `7000`, HTTP `80`, HTTPS `443`, and raw TCP range `20000-20099`. It mounts `./certs` at `/app/certs` for ACME state. Port 8080 is not published in this direct HTTPS configuration.

`.dockerignore` excludes local secret files, certificates, VCS metadata, binaries, logs, and build artifacts from the build context. It does not manage runtime secrets.

The image build and Compose startup were not executed during this change. Real ACME issuance, certificate renewal, and external port reachability were not validated. See [Server Setup](Server-Setup.md) for certificate requirements and [Configuration](Configuration.md) for every variable.
