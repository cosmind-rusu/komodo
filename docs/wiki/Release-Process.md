# Release Process

Releases are driven by version tags and GoReleaser. Publishing is a separate maintainer action because automation creates a draft release.

## Before tagging

1. Use Go 1.26.3 or newer, matching `go.mod`, CI, the Docker build, and the release workflow. The canonical module path is `github.com/cosmind-rusu/komodo`.
2. Run formatting and the required read-only checks:

   ```bash
   go fmt ./...
   go test -mod=readonly ./...
   go vet -mod=readonly ./...
   go build -mod=readonly ./...
   ```

3. Review integration coverage for TLS verification, authentication, ACME host policy, redirects, connection and stream limits, dashboard authentication, half-close, immediate TCP readiness, role-file migration, and shutdown.
4. Run `go test -mod=readonly -race ./...` in an environment with CGO and a C compiler when possible. Record the result explicitly if it cannot be run. The recent local Windows environment could not run it because gcc was unavailable. CI on Linux also declares `go test -race -mod=readonly ./...` with `CGO_ENABLED=1`, but that GitHub job was not executed or observed for this change.
5. Check that CI uses the version declared by `go.mod` and review the release notes and public documentation for version, protocol, configuration, security, and migration changes.
6. Choose a semantic version tag such as `v0.5.0`. This is an example, not a statement that a release with that version exists.

## Automated release

Tag the intended commit and push the tag:

```bash
git tag v0.5.0
git push origin v0.5.0
```

A tag matching `v*` triggers `.github/workflows/release.yml`. The workflow:

1. checks out the full Git history;
2. reads the Go version from `go.mod`;
3. runs `go test ./...`;
4. runs GoReleaser v2 with `release --clean`.

The current `.goreleaser.yaml` builds:

- Linux amd64 and arm64;
- macOS amd64 and arm64;
- Windows amd64.

Windows arm64 is explicitly excluded. CGO is disabled, and version, commit, and date are injected through linker flags. GoReleaser creates archives and `checksums.txt`, generates a changelog from commits, and creates a draft GitHub release.

## Publish the draft

1. Open Releases.
2. Inspect the draft version, commit, changelog, and every artifact.
3. Verify the archive contents and checksums.
4. Confirm that the release binaries contain the protocol and security behavior described in the documentation. A source-tree change is not proof that an older archive includes it.
5. Publish only when the intended binaries are present and tested.

A completed automation run does not make the draft publicly available by itself.

## Local artifacts without creating a release

With GoReleaser v2 installed, build the configured targets locally:

```bash
goreleaser build --clean
```

Inspect its output before distributing anything. Cross-compilation alone is not a runtime compatibility test.

For a single local binary with explicit version metadata:

```bash
go build -ldflags="-X main.komodoVersion=v0.5.0 -X main.komodoCommit=$(git rev-parse --short HEAD) -X main.komodoDate=$(date -u +%Y-%m-%d)" -o komodo ./cmd/komodo
go build -ldflags="-X main.komodoVersion=v0.5.0 -X main.komodoCommit=$(git rev-parse --short HEAD) -X main.komodoDate=$(date -u +%Y-%m-%d)" -o komodo-server ./cmd/komodo-server
```

Without those linker variables, `-v` reports `dev`.

## Deployment claims

Build, test, and release checks do not validate external networking. Keep these claims separate in release notes:

- Docker image build and Compose startup require their own execution.
- ACME issuance, renewal, DNS, and public challenge routes require a real environment.
- Functional limit tests are not benchmarks or load tests.

The recent implementation did not perform those Docker or ACME validations.

## Pre-release tags and changelog

GoReleaser's `prerelease: auto` setting marks tags it recognizes as pre-releases. Use a conventional suffix such as `v0.5.0-rc.1`, and inspect the resulting draft rather than assuming its classification.

The changelog sorts commits in ascending order and excludes commit subjects beginning with `docs:`, `test:`, or `chore:`, plus matching merge-commit subjects. Using `feat:` and `fix:` for relevant changes makes the generated draft easier to review, but maintainers remain responsible for editing the final notes.
