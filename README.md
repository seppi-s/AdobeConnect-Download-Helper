# Adobe Connect Toolkit

A small terminal app that fixes legacy Adobe Connect recording links, downloads
the raw session content, and merges the audio + screen-share streams into a
single playable MP4 — so you can watch recordings in any player and use speed
control (1.5x / 2x), which Adobe Connect's own player does not offer.

Works with Adobe Connect servers that still serve the legacy
`/system/get-player?urlPath=...` entry point (e.g. `meet9.myparseh.com`).

## Table of contents

- [Why this exists](#why-this-exists)
- [Features](#features)
- [Requirements](#requirements)
- [Install](#install)
- [Quick start](#quick-start)
- [CLI reference](#cli-reference)
- [Authentication](#authentication)
- [Full runbook: from link to playable MP4](#full-runbook-from-link-to-playable-mp4)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [Disclaimer](#disclaimer)

## Why this exists

Old Adobe Connect deployments expose recordings through an indirect "player"
link:

```
https://example.com/system/get-player?urlPath=/pzcgmf009dyq/
```

That entry point tries to load a legacy player that modern browsers no longer
support. Two workarounds fix this:

1. **Direct room link** — concatenate the `urlPath` value with the main domain
   and add `proto=true`, which forces the HTML5 web player:

   ```
   https://example.com/pzcgmf009dyq?proto=true
   ```

2. **Raw content download** — the recording assets can be fetched as a zip
   (requires a login session):

   ```
   https://example.com/pzcgmf009dyq/output/content.zip?download=zip
   ```

   The zip contains raw FLV streams (`cameraVoip_*.flv`, `screenshare_*.flv`,
   ...) and XML timeline files. This app merges them into one MP4.

## Features

- **Link fix** — converts any `get-player` URL (or already-fixed link) into the
  direct view link + content.zip download link
- **Download** — progress bar, retries, save-path creation, and validation that
  the server really returned a zip (not a login page)
- **Authentication** — username/password login via the Adobe Connect XML API,
  or paste a `BREEZESESSION` cookie from your browser
- **A/V merge** — auto-detects the audio and screen-share streams, re-encodes
  to H.264/AAC MP4 with live progress (Adobe Connect streams like `vp6f` /
  `nellymoser` / `speex` are not MP4-compatible, so they are re-encoded;
  already-compatible streams are stream-copied instantly)
- **One-shot pipeline** — link → download → merge in a single run
- **Zero runtime dependencies** beyond `ffmpeg`/`ffprobe` (pure Go standard
  library)

## Requirements

- **ffmpeg + ffprobe** (runtime) — used to merge/encode the video
  - Debian/Ubuntu: `sudo apt-get install -y ffmpeg`
  - Fedora: `sudo dnf install -y ffmpeg`
  - Arch: `sudo pacman -S ffmpeg`
  - macOS: `brew install ffmpeg`
- **Go 1.21+** (build only — not needed if you use the prebuilt binary)

## Install

### Build from source

```bash
git clone git@github.com:seppi-s/AdobeConnect-Download-Helper.git
cd AdobeConnect-Download-Helper
go build -o adobe-connect .
```

Optional system-wide install:

```bash
sudo cp adobe-connect /usr/local/bin/
```

## Quick start

Run the interactive menu:

```bash
./adobe-connect
```

```
============================================================
 Adobe Connect — link fix, download & A/V merge
============================================================

  1) Build links from a pasted URL
  2) Download content.zip
  3) Merge zip/folder into one MP4
  4) Full pipeline (link -> download -> merge)
  5) Quit
```

Paste a link like
`https://meet9.myparseh.com/system/get-player?urlPath=/poufxrc7d567/`
and the app prints the two fixed links; then download and merge as prompted.

## CLI reference

Every menu action is also available as a subcommand (scriptable, non-TUI):

| Command | Description |
|---|---|
| `adobe-connect link <url>` | Print the direct view link and the content.zip download link |
| `adobe-connect download <url> [dir]` | Download content.zip into `dir` (default `.`, created if missing) |
| `adobe-connect merge <zip-or-dir> [out.mp4]` | Merge audio + screen-share into one MP4 |
| `adobe-connect run <url> [dir]` | Full pipeline: fix links → download → merge |

Examples:

```bash
# Just fix the link
adobe-connect link "https://meet9.myparseh.com/system/get-player?urlPath=/poufxrc7d567/"
#  [1] WATCH online: https://meet9.myparseh.com/poufxrc7d567?proto=true
#  [2] DOWNLOAD:     https://meet9.myparseh.com/poufxrc7d567/output/content.zip?download=zip

# Download the raw session content
adobe-connect download "https://meet9.myparseh.com/system/get-player?urlPath=/poufxrc7d567/" ~/Videos/Session01

# Merge an already-downloaded zip (or an extracted folder) into an MP4
adobe-connect merge ~/Videos/Session01/content-poufxrc7d567.zip ~/Videos/Session01/merged.mp4

# Everything in one go
adobe-connect run "https://meet9.myparseh.com/system/get-player?urlPath=/poufxrc7d567/" ~/Videos/Session01
```

## Authentication

The `content.zip` endpoint requires a logged-in Adobe Connect session. When the
server answers with its login page the app detects it and offers:

1. **Username + password** — logs in via `/api/xml?action=login`; the password
   input is hidden. The resulting `BREEZESESSION` cookie is reused for the
   download.
2. **Paste a `BREEZESESSION` cookie** — open your browser's dev tools
   (F12) → Application/Storage → Cookies → copy the `BREEZESESSION` value
   while logged in to the Adobe Connect server, then paste it.

Non-interactive (CI/scripting) usage via environment variables:

```bash
export ADOBE_USER="your-username"
export ADOBE_PASS="your-password"
adobe-connect run "<url>" ~/Videos/Session01
```

or with a cookie obtained from your browser:

```bash
export ADOBE_SESSION="breezbreezxxxxxxxxxxxxxx"
adobe-connect download "<url>" ~/Videos/Session01
```

If the session cookie alone is rejected, the app retries once with
`&session=<token>` appended to the download URL.

## Full runbook: from link to playable MP4

1. **Get the recording link** (the `get-player` link you were given):

   ```bash
   adobe-connect link "https://meet9.myparseh.com/system/get-player?urlPath=/poufxrc7d567/"
   ```

   - Open link `[1]` in a browser to **watch online** (HTML5, `proto=true`).
   - Link `[2]` is the raw content download.

2. **Download and merge in one step** (you will be asked to log in or paste a
   cookie when needed):

   ```bash
   adobe-connect run "https://meet9.myparseh.com/system/get-player?urlPath=/poufxrc7d567/" ~/Videos/Session01
   ```

   Or do it step by step with `download` and `merge`.

3. **Play the result**:

   ```bash
   vlc ~/Videos/Session01/merged.mp4
   ```

   To change playback speed in VLC: **Playback → Speed → 1.50x / 2.00x**, or
   use the `[` / `]` keys.

4. **Only need audio?** Merge just plays both tracks, but you can open
   `cameraVoip_*.flv` (the voice stream) directly in VLC — it also supports
   speed control.

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `server requires login (no valid Adobe Connect session)` | The server returned its HTML login page. Choose login (username/password) or paste a `BREEZESESSION` cookie — see [Authentication](#authentication). |
| `login failed: status=... field="password"` | Wrong username or password. |
| Download says `not a valid zip archive` | The server returned an error page (404/expired link). Check the link in a browser first. |
| `Could not find tag for codec nellymoser/vp6f ...` | Normal: these FLV codecs cannot be copied into MP4. The app detects this and re-encodes to H.264/AAC automatically. |
| Encoding seems slow | Long recordings (50+ min of 1080p screen share) take several minutes to re-encode. The app shows live progress (`Encoding ... 42%`). |
| `moov atom not found` while the merge is running | The MP4 is still being written; metadata is added at the end. Wait for the app to report success. |
| Output is black / video missing | Some recordings keep video in `mainstream.flv` instead of `screenshare_*.flv`. Re-run `merge` on the extracted folder after renaming the desired video file to match `screenshare_*.flv`, or adjust the detection globs. |
| Audio/video out of sync at the end | The merge aligns both streams at t=0; Adobe Connect writes them against the same session timeline, so drift is rare. For frame-perfect sync the XML timeline files would need to be parsed (out of scope). |

## Development

```bash
gofmt -l .        # should print nothing
go vet ./...
go test ./...
go build -o adobe-connect .
```

Project layout:

```
main.go        menu + CLI subcommands + flows
link.go        get-player URL surgery (view / download links)
download.go    download with progress, retries, zip validation
auth.go        Adobe Connect login (XML API) + cookie sessions
merge.go       stream detection, ffmpeg merge (copy or H.264/AAC re-encode)
*_test.go      unit tests (URL parsing, auth, download, merge helpers)
```

## Disclaimer

Only download and record sessions you are allowed to access. This tool talks to
Adobe Connect exactly like a browser does (login, download of the session
content the server grants you). Respect your organization's policies and
applicable copyright law.
