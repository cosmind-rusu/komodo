# Troubleshooting

Check the exact error, then verify the network hop involved. Public HTTPS and client-to-server control TLS are separate listeners with separate reachability requirements.

## The server refuses to start

Recent versions validate security settings and reject invalid values instead of silently using defaults.

- `TLS control requires ...`: configure `KOMODO_CONTROL_TLS_CERT` and `KOMODO_CONTROL_TLS_KEY`, or enable `KOMODO_HTTPS=true` without a manual HTTPS certificate so ACME can supply control TLS. A manual HTTPS certificate is not reused implicitly.
- `KOMODO_AUTH_TOKEN is required ...`: set a token. Tokenless startup requires `KOMODO_INSECURE_MODE=loopback` and loopback binds for every enabled listener, including the raw TCP host.
- `plaintext control requires ...`: select `KOMODO_INSECURE_MODE=loopback` on actual loopback or `KOMODO_INSECURE_MODE=protected` for a protected network. Plaintext is never the default.
- `a non-loopback HTTP listener requires ...`: enable HTTPS, or explicitly declare a protected internal network with `KOMODO_INSECURE_MODE=protected`. This prevents accidental public dashboard Basic credentials over HTTP.
- `KOMODO_DOMAIN ...`: use only a DNS hostname such as `tunnels.example.com`. Schemes, ports, paths, IPv4, and IPv6 values are rejected. Public listeners require a non-loopback public hostname. ACME also requires a non-loopback DNS name.
- Invalid booleans, ports, durations, TCP ranges, limits, or timeouts: correct the value. Limits and timeouts must be greater than zero. Empty optional values use documented defaults.

Remember that `*_LISTEN_ADDR` overrides the corresponding legacy host and port pair. Default addresses are loopback, so a remote client cannot connect until you explicitly configure a public bind.

## The client says nothing is listening on the local port

The client checks `localhost:<port>` before registering a tunnel.

1. Start the local application first.
2. Test it from the client machine with `curl http://localhost:3000` for HTTP, or the appropriate TCP client.
3. Confirm the port argument matches the listener. An application bound only to another host or interface is not a supported target; komodo always dials `localhost`.

## `cannot reach komodo-server`

1. Confirm the server process is running and has not logged a bind or configuration error.
2. Verify `KOMODO_SERVER` includes the actual control host and port, for example `tunnels.example.com:7000`.
3. Confirm the server bind is not its loopback default when the client is remote.
4. Test raw TCP connectivity with `nc -zv tunnels.example.com 7000`. This checks reachability, not certificate verification or registration.
5. Check host, container, cloud, and provider firewall rules. An HTTP health check to port 443 or 8080 does not test this listener.
6. If a proxy is involved, make sure it forwards raw TCP with TLS rather than HTTP only.

## TLS handshake or certificate verification fails

- Use the same `KOMODO_CONTROL_TLS_MODE` on both sides. A new TLS client cannot negotiate with an old plaintext server, and an old plaintext client cannot negotiate with a new TLS server. There is no automatic fallback.
- Set `KOMODO_TLS_SERVER_NAME` to a DNS name or IP covered by the certificate SAN. It defaults to the host part of `KOMODO_SERVER`, without the port.
- For a private CA, set `KOMODO_TLS_CA_FILE` to a readable PEM file containing the CA. The file is added to system roots and must contain at least one valid certificate.
- Check certificate expiration, key usage, SAN, and chain. Control requires a server certificate, not only a CA certificate.
- With ACME shared between control and HTTPS, verify the base-domain name normally covered by the certificate. A manual HTTPS certificate must be paired with a separate control certificate configuration.
- Restart the server after replacing manual certificate or key files. The client rereads its CA file on each connection and reconnection.
- For intentional local plaintext, use `KOMODO_CONTROL_TLS_MODE=plaintext` and `KOMODO_INSECURE_MODE=loopback` on both sides. Do not solve a public certificate error by selecting plaintext.

## Authentication fails

Errors such as `el servidor pide contraseña` and `la contraseña no coincide` mean the token is missing or different.

- Set exactly the same `KOMODO_AUTH_TOKEN` on both sides and restart processes after changes. Remote startup and client validation require a token.
- Use a token without whitespace. The textual protocol separates fields with spaces.
- Check which configuration source each process loaded. Role JSON has priority over legacy `config.json`, which has priority over `.env`; existing process environment values win over all files.
- Remove accidental quotes from `.env`; the parser treats them as part of the token.
- Do not use `$(openssl rand -hex 32)` inside `.env`. Run that command in the shell and paste the result.
- If you relied on the old shared `config.json`, run both wizards to create `server.json` and `client.json`. The legacy file remains intact as a role-filtered fallback.

## A custom subdomain is invalid or already used

Use 1 to 63 lowercase letters, digits, or hyphens, with no leading or trailing hyphen. Active names are first-come, first-served.

The server releases a name when its tunnel closes, but does not reserve it afterward. If a reconnection cannot reclaim the name, choose another or stop the conflicting tunnel.

## The URL changed after reconnecting

This is expected for random HTTP IDs and allocated raw TCP ports. Reconnection creates a new registration. Use `--sub` for an HTTP name you want to request again, and monitor the client output for URL changes.

## `tcp tunnels disabled` or `no tcp ports available`

- Set a valid inclusive range such as `KOMODO_TCP_PORT_RANGE=20000-20100` on the server and restart it. A malformed range now prevents startup.
- Check that enough ports are free on the host and not allocated to other active komodo tunnels.
- Set `KOMODO_TCP_LISTEN_HOST=0.0.0.0` or another explicit public address when remote visitors need access. Its default is loopback.
- Check Docker and provider port mappings. Compose publishes `20000-20099`; setting a different range without matching routes does not make it reachable.

The listener is bound and its accept loop starts before `OK`. An immediate refusal is therefore more likely to indicate external routing, firewall, or bind-address trouble than the old check-close-rebind window.

## The public URL returns `missing tunnel subdomain` or `invalid tunnel subdomain`

The request's Host does not match `KOMODO_DOMAIN` or one active HTTP tunnel label.

1. Confirm `KOMODO_DOMAIN` is the base hostname, not a URL with a scheme or path.
2. Configure DNS for both the base and wildcard names.
3. Preserve Host through every reverse proxy.
4. Use exactly one subdomain label. Nested subdomains are not supported.
5. For a local test without wildcard DNS, set the header explicitly:

```bash
curl -H 'Host: a3f1c9d4e2b8.localhost' http://127.0.0.1:8080/
```

Use an active ID shown by your client or authenticated dashboard.

## The public URL returns `tunnel unavailable`

A `404` normally means the requested ID is not registered. Check that the client is still connected and that the URL was not replaced after reconnection.

A `502` means the server found a tunnel but could not proxy the request or open its stream. Inspect server logs and confirm the local application is still accepting connections. Ordinary reverse-proxy stream exhaustion can also use this path.

CONNECT returns `503` when either the global or per-tunnel stream budget is exhausted. A raw TCP connection that cannot obtain a stream is closed. Wait for active streams to close or review `KOMODO_MAX_STREAMS` and `KOMODO_MAX_STREAMS_PER_TUNNEL` deliberately.

HTTP/2 and other response writers without `http.Hijacker` return 500 for CONNECT. Failed hijacks and writes also close the stream. These paths release the global and per-tunnel slots, so later requests can proceed when capacity is otherwise available.

## WebSockets, SSE, or long polling fail through a proxy

Direct komodo HTTP tunnels include upgrade and streaming paths. An external proxy can still buffer responses, strip upgrade headers, change Host, or enforce an idle timeout.

Configure that proxy for HTTP/1.1 upgrades, disable buffering for streaming endpoints, preserve the original host, and use timeouts appropriate for long-lived connections. Test the komodo public listener directly to separate proxy behavior from tunnel behavior.

Komodo Tunnel does not impose global HTTP read or write deadlines. Its HTTP servers use 30-second header and 120-second idle timeouts, and yamux stream opens use `KOMODO_HANDSHAKE_TIMEOUT`.

## HTTPS certificates are not issued

1. Confirm both the base domain and wildcard DNS resolve to this server.
2. Confirm public port 80 reaches `KOMODO_HTTP_LISTEN_ADDR` and public port 443 reaches `KOMODO_HTTPS_LISTEN_ADDR`.
3. Keep `KOMODO_HTTPS=true` and leave `KOMODO_HTTPS_TLS_CERT` empty to use ACME. A manual HTTPS certificate disables ACME.
4. Check that the service account can create and write `KOMODO_ACME_CACHE`, and persist that directory across restarts.
5. Inspect server logs for ACME errors. `KOMODO_ACME_EMAIL` is a contact setting, not proof that DNS or networking is correct.
6. Request the base domain or an active HTTP tunnel name. Unknown, nested, unrelated, and raw TCP names fail host policy. After removing a tunnel, future approvals for its name stop, although cached certificates remain.
7. Check HTTP-01 and TLS-ALPN-01 reachability separately. Real CA issuance and renewal were not validated during this change.

Redirects return 400 without `Location` for invalid, unrelated, or unknown Host values. Valid redirects return 301 and preserve path and query. Set `KOMODO_PUBLIC_HTTPS_PORT` when the external port differs from the port in `KOMODO_HTTPS_LISTEN_ADDR`. Without an override, the listen-address port is used; `KOMODO_HTTPS_PORT` is only the fallback for legacy address configuration.

If TLS terminates at an external provider, also test absolute redirects. Komodo Tunnel's printed scheme is based on its own `KOMODO_HTTPS` setting, not on an external proxy's TLS termination.

## Connections are rejected or the handshake closes unexpectedly

The defaults are:

- 100 global control connections;
- 1000 global HTTP/HTTPS connections;
- 1000 global public raw TCP connections;
- 1024 server-opened streams shared by the whole process;
- an additional 256 server-opened streams per tunnel;
- five concurrent control connections per observed source IP;
- 30 new control attempts per observed source IP per minute.

Each tunnel uses one control connection, including each port in a multi-port command. Socket limits close new connections, sometimes before TLS or HTTP exists, so there may be no protocol-level error response. Per-tunnel and global stream slots roll back on acquisition or open failure and are released exactly once on full close. A half-closed stream retains both slots.

Reduce concurrent work, wait before retrying, or adjust the relevant variables deliberately. Clients behind NAT or a TCP proxy can share one IP bucket. These limits do not cap memory, CPU, bandwidth, goroutines, or bytes.

A handshake that stalls should fail within `KOMODO_HANDSHAKE_TIMEOUT`, default 10 seconds. On the client, this budget includes all five TCP attempts and their waits.

## Dashboard returns 401, 405, or lacks expected data

- For a browser, use Basic username `komodo` and `KOMODO_AUTH_TOKEN` as password.
- For JSON, send `Authorization: Bearer <token>`. Basic also works.
- Only GET and HEAD are supported. OPTIONS and other methods return 405 with `Allow: GET, HEAD`.
- The server sends no CORS allow-origin header. A cross-origin browser client that depended on the old wildcard policy must be changed.
- JSON now contains `id`, `type`, `public_url`, optional `public_tcp_port`, and `created_at`. `client_ip` and local `port` were removed deliberately.
- Tokenless access works only under the explicit all-loopback development policy and when the request's remote address is also loopback.
- `/` and `/_komodo` serve HTML; `/_komodo/tunnels` serves JSON. Dashboard styles, illustrations and fonts are served under the same authentication policy. Unknown base-domain paths return 404.

Do not send dashboard Basic credentials over public plaintext HTTP. Non-loopback HTTP without HTTPS is rejected unless `KOMODO_INSECURE_MODE=protected` is explicitly configured.

## Legacy configuration appears to be ignored

The effective order is process environment, role JSON, legacy role-filtered JSON, then `.env`. A value already set by a higher-priority source cannot be replaced by a lower-priority one.

On Windows, role files are under `%APPDATA%\komodo\`, with `%USERPROFILE%\komodo\` as fallback. On other systems they are under `$HOME/komodo/`, with `./komodo/` as fallback when HOME is empty. The legacy `config.json` is in the same directory and is not rewritten.

For `.env`, a file beside the executable takes selection priority over one in the current working directory. The parser does not expand variables or strip quotes.

## Shutdown times out

SIGINT and SIGTERM close control and tracked connections, close registered sessions, and shut down HTTP and HTTPS within `KOMODO_SHUTDOWN_TIMEOUT`, default 5 seconds. Hijacked connections do not have a separate drain guarantee and also depend on session closure.

A timeout returns an error and work can remain pending until process exit. Inspect active tunnels and long-lived connections before increasing the timeout. Do not interpret a larger timeout as a guarantee that every byte will complete.

## Getting help

Search existing issues, then open a new issue with reproduction steps and logs. Include the version or commit, OS, architecture, deployment topology, and relevant configuration with tokens, private keys, private addresses, and other secrets removed.
