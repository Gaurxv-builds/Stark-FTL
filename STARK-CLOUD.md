# Stark Cloud — development candidate

Based on EverythingSuckz/TG-FileStreamBot **v3.4.1** (upstream tree fc88ee496c3e300ee72afd1f130f52cbe893400b), AGPL-3.0. Upstream license and attribution retained. This package contains source and tests, **not a tested container image**. No real Telegram credentials, channel IDs, granted user IDs or live database are bundled.

## Design
Keep original LOG_CHANNEL as read-only legacy archive. Existing /stream/:messageID?hash=... links continue resolving there using the original hash length. New files go only to a distinct configured writable channel. Indexed references are keyed by channel and message; no file bytes are stored in SQLite. The existing Telegram streaming engine remains in use. Use /web to obtain a one-time five-minute Telegram login link. Login exchanges a random token for a secure, HTTP-only cookie; authorization is checked on every private request. /share ID explicitly creates a 24-hour transferable direct link. Revocation invalidates the user's session and issued shares for subsequent requests; existing active streams can finish. Historical legacy links remain shareable as before.

## Commands
- /files, /files PAGE (zero-based), /search NAME, /recent, /web, /share ID
- /adduser then enter numeric ID within two minutes, or /adduser ID on|off
- /permissions ID on|off, /removeuser ID, /users, /request, /requests, /reject ID
- /channels, /addchannel CHANNEL_ID read|write, /storage CHANNEL_ID, /settings
- /sync CHANNEL_ID FIRST_MESSAGE_ID LAST_MESSAGE_ID; /sync CHANNEL_ID resumes a stopped job from last checkpoint.
- /stats (owner only).
- New eligible channel posts are indexed from Telegram updates; if updates are missed during downtime, run /sync. Import batches are rate limited and idempotent. /sync must be given upper and lower message IDs, not a whole-channel history call. A deleted/unavailable item is not silently copied; verify source access. Photos may show unknown size until served; only supported document/photo messages are catalogued.

## Telegram presentation
- /start and /help welcome the user by username (or first name), show commands appropriate to their role, and include Gaurxv Verse branding. Unauthorized users see the access request command only.
- Upload responses and /share use a filename, formatted file size, direct download URL, and two inline URL buttons for stream and download. New upload responses issue a durable, opaque direct link without browser sign-in. Use /link ID to issue or retrieve the link for an already-indexed file. /unlink ID (owner) revokes that permanent direct link; a subsequent /link issues a new token. Existing numbered dashboard URLs stay private to prevent enumeration; /share still creates a 24-hour transferable link. A stream button opens the media URL; playback depends on the browser and media format.
- BOTFATHER-COMMANDS.txt is the ready-to-paste standard menu. Owner commands appear in the owner welcome only; access remains validated server-side.

## Setup and release
1. Run `go test ./...` and `go vet ./...` with Go 1.25+ and dependencies. CI workflow runs both and builds a container. Verify against mock Telegram tests.
2. Use a separate test bot, test archive and writable channel, and a public HTTPS endpoint. Verify log-in, unauthorized access, owner-only edits, revoke, same message ID across two channels, old links with old HASH_LENGTH, medium and 4 GB files, interrupted streams, range/seek, channel access, dedupe, and imports. Do not run two bots using the live token.
3. Publish a pinned, successfully tested image to an authorized registry. Publish corresponding source to all network users of the modified software and set CLOUD_SOURCE_URL to the exact source release. No credentials in code or CI. Do not run the bundled upstream auto-upgrade command or scripts; this is a custom fork.
4. Preserve the existing Altare app's image digest and settings, backup private state, and set permanent data folder /data. Add CLOUD_STORAGE_CHANNEL, CLOUD_INITIAL_UPLOAD_USERS, CLOUD_DB_PATH, CLOUD_SOURCE_URL and OWNER_ID via Altare Variables. Keep existing LOG_CHANNEL, HOST, API_ID, API_HASH, BOT_TOKEN and HASH_LENGTH unchanged. Do not configure USER_SESSION or worker tokens. Pin the new image digest; disable automatic updates.
5. After cutover, confirm working Telegram authentication and root health, then /sync for archive and new storage. Verify the owner and initial allowlisted user through the bot or /web. If health/permissions/import checks fail, roll back to the original image + settings. No archive content is deleted during this process.

## Known limitations / verification gates
- No Go compiler, Go module download or Docker daemon in this execution environment. These source changes have not been compiled; CI and live testing are mandatory before deployment.
- Peer access for historical messages depends on Telegram permissions and access-hash availability; an admin channel update may be needed to populate the bot's peer cache. No personal account session is needed by the design.
- This version uses command-based access requests (not inline approval buttons). The dashboard is a server-rendered paginated file listing; channel and user administration is through Telegram commands. No web uploads, only Telegram uploads. Search covers indexed metadata, not unindexed history.
- The dashboard and old numbered URLs remain private. New upload and /link links are short, no-sign-in capabilities for one file, not a grant to browse the library. Permanent links remain valid until the owner revokes them via /unlink or an indexed message changes media; removing a user does not revoke an existing permanent file link. /share links expire in 24 hours and are revoked when their issuer is removed. Never publish links to sensitive files. Existing active transfers may finish. New links use a case-sensitive six-character random code (62^6 possibilities) and /s/CODE/filename for the player, /d/CODE/filename for downloading. The old 64-character links remain valid, and /link ID issues a short alias. A global limit of 60 invalid short-code guesses per minute applies across all short routes, temporarily returning 429 for short links if exhausted. Short links are weaker than long links: use only for trusted sharing. Revocation retires both aliases and never reuses short codes.
- Concurrent streams and scanning are bounded, but RAM/CPU and a 4 GB transfer are not benchmarked. Automatic backlog resume requires owner /sync; scan cursor persists. Do not use public indexing for protected content.

### Browser player and cache
The Stream button appends `?watch=true` to the existing named file/share path.
Video.js 8.24.2 is self-hosted in the container (Apache-2.0); native controls
remain available if the script fails. Raw URLs, old ID-only URLs, and
`?d=true` downloads remain unchanged. Browser codec support is still required.
No transcoding or persistent video cache is used.

Metadata cache: 10 MiB RAM (one-hour entry expiration); Telegram retains actual
file data. Streaming concurrency is capped at 4 fetches, queued buffer setting
at 8 blocks, and up to 3 requests are admitted simultaneously. Each block is
at most 1 MiB; the bounded payload working set is roughly 39 MiB across three
streams, excluding networking, Go/runtime and Telegram overhead. The 1 GiB
disk limit is for application, SQLite/session metadata and other server files.
A multi-GiB file is fetched in chunks and never written as a full local file.

Set HOST to the canonical HTTPS origin only after DNS and TLS are verified.
CLOUD_ALLOWED_ORIGINS accepts comma-separated explicit previous HTTPS origins
for dashboard sign-in; it does not bypass the Telegram session or share token.

Audio and subtitle controls use the native or Video.js track lists. The player labels detected language tracks and offers one selected subtitle or Off. Format and browser support determine which embedded tracks appear; unsupported MKV/HEVC/audio codecs and bitmap/ASS subtitles may require an external player. No server-side transcoding or extraction is enabled on this small instance.

### Browser-side audio compatibility
The optional Fix silent audio control uses [Mediabunny 1.66.8](https://github.com/Vanilagy/mediabunny)
and its AC-3/E-AC-3 and DTS extensions. They demux the same-origin range URL
and decode audio in the browser; the existing native video pipeline is untouched.
The separate audio track/volume controls are enabled after discovery. Audio is
scheduled against a stable playback clock. It prebuffers four seconds of audio
before playback, pauses the native video briefly when decoded audio runs low,
and refills without restarting the decoder on ordinary video stalls. Up to ten
seconds of decoded audio and a 32 MiB browser range cache are used, with one
parallel HTTP request. The audio pass may consume additional network bandwidth. No additional server-side media processing or full-file downloads.
Browser codec and WebAudio support still vary; use native mode or an external
player if synchronization or decoding fails. Native subtitles remain unchanged.
The package source and build instructions are published at the upstream repository
for the exact version; MPL-2.0 and FFmpeg LGPL license notices are included in the image.


### Unified MKV playback (Movi Player)
MKV watch URLs default to the self-hosted Movi Player 0.4.1 slim web component
(https://github.com/MrUjjwalG/movi-player, Apache-2.0). The video and audio are
demuxed together, with WebCodecs video acceleration where available and FFmpeg
WASM audio decoding. The built-in settings menu exposes embedded audio and
subtitles. No simultaneous native video or separate compatibility-audio fetch
is created. A native-player link reloads the page with the previous Video.js
pipeline; non-MKV videos default to native and may opt into Movi.
Only versioned JS and WASM assets use immutable HTTP caching and optional gzip.
Watch pages and file bytes remain no-store. All assets are served from the same
domain and the watch page is cross-origin isolated for the optional fast path.
The raw stream, download URLs, aliases and database are unchanged. Startup and
codec performance still depend on the browser, device hardware and bitrate.
The public /cloud/player-test page uses a small generated test clip with two
synthetic test tones (AC-3 and E-AC-3 5.1) and one text caption. It is provided
for browser diagnostics without accessing user files. No film or music is included.
