# Privacy and the network receipt

FileForge is local-first, but "local-first" is not "never touches the network".
This document lists every request the app can make, what the receipt proves,
what it cannot prove, and how Offline mode blocks new requests. The wording is
deliberately narrow: it describes what FileForge observed, not what the operating
system or a child process did.

## What can leave the machine

FileForge makes no network request during a job unless it updates itself,
installs a tool or model, downloads media from a link you added, or fetches a
remote image referenced by a Markdown document.

The complete inventory, verified by reading the code:

| Surface | Hosts | Who makes the request | Measured? |
| --- | --- | --- | --- |
| Update check and update download (`internal/update`) | `api.github.com`, the release asset hosts the feed names | FileForge, through `internal/netguard` | Yes: host, purpose, bytes |
| Toolchain binaries and models (`internal/toolchain`) | `github.com`, `raw.githubusercontent.com`, `huggingface.co`, `qaihub-public-assets.s3.us-west-2.amazonaws.com` | FileForge, through `internal/netguard` | Yes: host, purpose, bytes |
| Toolchain package installs (`internal/toolchain`) | `conda.anaconda.org` (conda-forge) and `pypi.org` (wheels may come from their CDNs) | `micromamba` and `pip` child processes | No byte count; recorded at spawn as `attributed: child-process` |
| Web Download and link metadata probe (`internal/web`) | whatever host the link names (for example `www.youtube.com`) | the `yt-dlp` child process | No byte count; recorded at spawn as `attributed: child-process` |
| Remote images in Markdown → PDF (`internal/doc/engine`) | whatever host the Markdown image URL names | FileForge, through `internal/netguard` | Yes: host, purpose, bytes |

Two `net/http` uses are local and make no outbound request: the loopback media
server (`internal/media`, `127.0.0.1` only) and the Wails asset/SPA handlers
(`internal/app`). A package-import test fails the build if any other package
imports `net`, `net/http` or `net/http/httptest` outside the explicit allowlist.

The MCP server is stdio. It is not a network listener.

## The local egress log

Every request FileForge itself makes is recorded by `internal/netguard` at
`os.UserConfigDir()/fileforge/privacy.json`. One entry contains only:

- **host** (lowercased, no scheme, port, user info, path, query or fragment),
- **purpose** (`update`, `tool-download`, `remote-image`, `web-download`,
  `web-probe`),
- **bytes** FileForge counted (zero for attributed child entries),
- **at** (local timestamp in milliseconds),
- **source** (`go` for FileForge, `child-process` for an attributed spawn).

The log keeps at most 500 entries and drops anything older than 90 days. It is
never uploaded and is cleared from Settings → Privacy. A URL, path, query
string, file name or user name can never enter an entry: the recorder stores
`url.Hostname()`, and a redaction test pins that.

## Per-job receipt

Every terminal `JobResult` carries `network`:
`{used, operations, attributedOnly}`.

- A job that never dialed reports `used: false, operations: 0`.
- `tool.web.download` reports `used: true, attributedOnly: true`: the downloader
  contacted the host on the user's behalf, and FileForge does not claim a byte
  count it cannot see.
- A Markdown export that fetched a remote image reports `used: true` with
  `attributedOnly: false`, because FileForge made that request and counted it.

The result card derives the badge from this object, not from a guess:

- `No network` — title: "FileForge made no network request during this job."
- `Downloaded from <host>` — title: "The downloader contacted <host> on your
  behalf."
- `Used network` — the job made a request FileForge itself measured.

## Offline mode

Settings → Privacy has one toggle. When it is on, `internal/netguard` refuses
every new request **before the dial**; the Web Download tool refuses to spawn
the downloader **before the process starts**; and the toolchain installer
refuses to spawn micromamba or pip, all with the typed `NETWORK_OFFLINE` error
(or its netguard form for the installer). The message names the host and says
where to turn the toggle off.

Limits of the toggle:

- It blocks new requests and new downloader spawns. A downloader that is already
  running cannot be stopped by the toggle; cancel the job instead.
- It does not block a child process from doing something after it started.
- It does not disable the operating system, the network stack, or another app.

## What this proves — and what it does not

**Proves:** which hosts FileForge itself contacted, why, when, and how many
response bytes it read while a job ran; that a non-network job made no request
through FileForge; and that a downloader job was attributed to the host the user
added.

**Does not prove:** what a child process actually did after it started (yt-dlp
makes its own HTTP requests, which FileForge cannot count); that the machine
made no request at all (the OS and other applications are outside the receipt);
or that a request could not be inspected by DNS/TLS providers. The per-job
receipt covers requests made while the job ran. The updater's and toolchain's
own requests happen outside jobs, so they appear in the egress log with their
purpose but are not attributed to a job. This is a receipt, not a firewall.

## Wording rules

The UI uses the sentence "FileForge made no network request during this job."
It never says "your files are safe" and never makes a firewall claim. Attributed
jobs say "the downloader contacted <host> on your behalf", because that is what
was observed.
