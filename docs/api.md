# HTTP API reference

The complete machine-readable description is [`api/openapi.json`](../api/openapi.json) (OpenAPI 3.0, all routes); a test in `server/` fails if a route is added or removed without updating it. Base URL: `https://127.0.0.1:<port>/api/v1` (the port is the `--api` flag). The certificate is generated per run for loopback use; clients must either trust it for that connection (`curl -k`) or pin it.

Conventions:

- Bodies are JSON unless noted. Errors are plain-text bodies with an appropriate status code.
- `{id}` path values and `sf` (storefront) query values are validated against `^[A-Za-z0-9._-]{1,64}$`; anything else returns `400`.
- Language comes from the `Accept-Language` header (default `en-US`).
- Stability: **stable** (relied on by the reference frontend), **evolving**, **dormant** (implemented and tested, not used by any bundled frontend).

## System

| Method | Path | Description | Stability |
|---|---|---|---|
| GET | `/status` | Health check | stable |
| GET | `/capabilities` | Feature flags: `lossless`, `hiRes`, `atmos`, `musicVideo`, `downloads`, `lyrics`, plus a `drm` object (`process`, `fairplay`, `session`, `cbcs`) | stable |
| GET | `/events` | Server-Sent Events channel (see below) | stable |
| GET | `/tools` | `{"ffmpeg": {"available", "path", "version"}}`: whether ffmpeg was found on `PATH` | evolving |
| GET | `/metrics` | Internal latency and cache metrics | evolving |
| GET | `/diagnostics` | Support snapshot: versions, booleans, state names and sizes only (no paths, account or token state) | evolving |
| GET | `/debug/runtime` | Go runtime stats: goroutines, heap, stack, total alloc, GC count and pause, next GC | evolving |
| GET | `/debug/pprof/*` | Go pprof; only registered when `MUSICKIT_DEBUG=1` (heap dumps can contain key material) | debug |

### Events (SSE)

`GET /events` streams `id: N`, `event: <type>`, `data: <json>`. Reconnect with `Last-Event-ID` to replay missed events from the replay buffer. Event types: `engine.snapshot` (sent first), `drm`, `drm.refresh_due`, `playback.created`, `playback.deleted`, `export`.

Two control events tell a client to resynchronise. `replay.truncated` follows the snapshot when the replay buffer no longer holds everything after your `Last-Event-ID` — or when that ID is newer than anything this engine has issued (it restarted and IDs began again). `stream.lagged` is the last event on a connection the engine dropped because the client stopped reading; reconnect with `Last-Event-ID` to catch up.

## DRM session

| Method | Path | Body | Description |
|---|---|---|---|
| GET | `/drm/status` | — | DRM snapshot (process, manager, authentication, FairPlay, session, recovery state), selected backend, session age and TTL. `available` is `false` when the build has no DRM layer |
| POST | `/drm/authenticate` | `{"email","password"}` | Start a login (max 4 KB). `202` with the DRM snapshot; `409` while another sign-in is running; `429` with `Retry-After` after repeated failures; `503` when the DRM backend is unavailable |
| POST | `/drm/authenticate/cancel` | — | End a pending sign-in or verification-code wait; a cancelled re-sign-in does not sign the account out |
| POST | `/drm/challenge` | `{"reply"}` | Answer a pending 2FA challenge. `200` with the DRM snapshot; `409` if no challenge is pending or the reply is rejected |
| POST | `/drm/logout` | — | Sign out and keep the device identity; `200` with the DRM snapshot plus `serverSignOut`. If the sign-out must finish in the next process the engine answers, then exits with status 3 so its supervisor can start it again |
| DELETE | `/drm/session` | — | Same sign-out as `/drm/logout` |
| POST | `/drm/forget-device` | — | Sign out and also drop the device identity, so the next sign-in is treated as a new device (Apple asks for a verification code) |
| GET | `/drm/identity` | — | Device identity state (active, presets, saved, lock, limits) and a rotating change token (`Cache-Control: no-store`); `503` without a DRM layer |
| POST | `/drm/identity/apply`, `save`, `delete`, `export`, `import` | per route | Change the device identity. Each needs the token from `GET /drm/identity` in `X-Adam-Identity-Token` (`403` otherwise); `409` while signed in or a profile is forced; `400` for a bad request or bundle |

## Playback

| Method | Path | Description |
|---|---|---|
| POST | `/playback` | Create a session. Body below. `201` with session metadata (codec, sample rate, bit depth, duration, artwork URL, `expiresIn`); `401` without tokens; `503` when Apple's servers are unreachable (circuit open) |
| GET | `/playback/{id}/audio` | Stream audio (ALAC/AAC/Atmos). Supports `Range`; ALAC is served from the disk cache |
| GET | `/playback/{id}/video` | Music video stream |
| GET | `/playback/{id}/video-es`, `video-raw`, `video-dl`, `video-dl-info` | Alternative music-video delivery modes (evolving) |
| GET | `/playback/{id}/vseg/manifest`, `init`, `seg/{n}`, `seek?t=<seconds>` | Segmented video for MSE players (evolving). `seek` requires `t` ≥ 0 and returns `{n, t}`, plus `direct`, `tsOffset` and `reinit` for fragment-level seeks (see [architecture.md](architecture.md#mv-seeking)); `?direct=0` forces the FFmpeg path |
| DELETE | `/playback/{id}/vseg` | Stop a segmented-video producer |
| POST | `/playback/{id}/precache` | Warm a session's audio into the cache |
| POST | `/playback/{id}/touch` | Keep a session alive while the client still has it open; `204`, or `404` when it is gone |
| DELETE | `/playback/{id}` | Release a session |
| PUT | `/playback/context` | Tell the engine the current queue so the prefetcher can warm upcoming tracks. Returns `202 {"jobId"}` |
| GET / DELETE | `/jobs/{id}` | Inspect (job snapshot) or cancel (`204`) a cache-warm job |

`POST /playback` body:

```json
{
  "assetId": "1488408568",
  "storefront": "us",
  "token": "<optional developer JWT override>",
  "mediaUserToken": "<optional Music-User-Token override>",
  "capabilities": { "lossless": true, "atmos": false, "video": false },
  "mvMaxHeight": 0
}
```

`assetId` is required (max body 64 KB). If `token`/`mediaUserToken` are omitted the engine uses its cached tokens and the DRM session's.

`PUT /playback/context` body (max 512 KB, up to ~50 tracks):

```json
{
  "context": { "type": "album", "id": "…", "reason": "play" },
  "currentIndex": 0,
  "tracks": [ { "id": "…" } ],
  "lossless": true
}
```

## In-process player (libvlc)

When libvlc is not installed these routes return `503 libvlc not available` (there is no capability flag for it; treat that `503` as "use the HTTP audio stream instead").

| Method | Path | Body |
|---|---|---|
| POST | `/vlc/load` | `{"sessionId","startMs"}`; `404` if the session is unknown. Plays from the disk cache when available, otherwise from the session's `/audio` URL |
| POST | `/vlc/pause`, `/vlc/resume`, `/vlc/stop` | — |
| POST | `/vlc/seek` | `{"posMs","sessionId"}` → `{"actualStartMs"}` |
| POST | `/vlc/volume` | `{"volume": 0-100}` |
| GET | `/vlc/time` | `{"posMs","lengthMs","state"}` |

## EQ, spatial audio and radio

| Method | Path | Description |
|---|---|---|
| GET / PUT / DELETE | `/eq` | The active and saved manual EQ; `?device=<key>` writes a device preset instead |
| GET | `/eq/models`, `targets`, `bands`, `response`, `cache` | AutoEQ headphone list, target curves, bands, response curves and the progress of the background preset download (starts 2 minutes after the server; `MUSICKIT_AUTOEQ_WARM=0` turns it off) |
| POST / GET | `/eq/apply`, `/eq/import`, `/eq/export` | Apply a headphone model; import or export EqualizerAPO text |
| GET / PUT / DELETE | `/eq/devices`, `/eq/devices/{key}`, `/eq/devices/{key}/alias` | Per-output-device presets |
| PUT | `/eq/output`, `/eq/output-settings`, `/eq/active` | Report the current output; turn per-device EQ on or off; bypass or restore |
| GET / PUT | `/eq/backup` | Back up and restore the EQ |
| GET / PUT | `/spatial` | Atmos rendering mode and output layout (`binaural`, `5.1`, `7.1`, `7.1.2`, `7.1.4`) |
| GET / POST | `/cavern`, `/cavern/install` | Cavern state, and building CavernPipeServer from a pinned commit (or run `scripts/install-cavern.sh`) |
| POST | `/radio/play` | `{"stationId"}`: play a live station in the in-process player; stop it with `/vlc/stop` |

## Metadata, artwork, lyrics

| Method | Path | Description |
|---|---|---|
| GET | `/metadata/{id}?sf=` | Track info and available qualities (`StreamInfo`: codec, sampleRate, bitDepth, bitrate) |
| GET | `/artwork/{id}?sf=&size=` | Proxy an artwork image from Apple's CDN. `size` is clamped to 50-3000 (default 500) |
| GET | `/lyrics/{id}?sf=&format=&type=` | Lyrics. `format`: `lrc` (default), `ttml` or `vtt`; `type`: `lyrics` (default) or `syllable-lyrics`. The response is text (`application/xml` for ttml, `text/vtt`, otherwise `text/plain`); `404` when unavailable |
| GET | `/audioanalysis/{id}?sf=&token=` | Cross-fade timing and loudness: `{assetId, fadeIn, fadeOut, bpm, key, loudness}` (times in ms). `204` when Apple has no analysis for the track; `token` optionally overrides the developer JWT |

## Catalog

Thin, validated proxies for Apple Music catalog detail. Query: `sf` (storefront).

| Method | Path |
|---|---|
| GET | `/catalog/albums/{id}` |
| GET | `/catalog/playlists/{id}` |
| GET | `/catalog/artists/{id}` (includes albums and top songs) |

## Personalised feeds (dormant)

See [recommendations.md](recommendations.md).

| Method | Path |
|---|---|
| GET | `/recommendations` |
| GET | `/recommendations/heavy-rotation` |
| GET | `/recommendations/recently-played` |

## Library

An AES-256-GCM encrypted local cache of the listener's library. The engine does not fetch the library itself: the client (which holds the user's MusicKit session) downloads it and hands it over with `/library/ingest`.

| Method | Path | Description |
|---|---|---|
| POST | `/library/token` | Hand the engine the listener's tokens. Body: `{"musicUserToken": "…", "developerToken": "…"}` (developer token optional; max 16 KB). Returns `{"ok": true}`. Needed for `/recommendations*` and live library fetches |
| POST | `/library/ingest` | Replace the cache with a payload (max 100 MB). Returns `{"songs","albums","playlists","syncedAt"}` |
| POST | `/library/sync` | **Deprecated**: always `410 Gone`. Use `/library/ingest` |
| GET | `/library/status` | `{"songs","albums","playlists","syncedAt","needsSync"}`; `503` if the store is unavailable |
| GET | `/library/playlists` | `{"playlists": [...]}` from the cache |
| GET | `/library/playlists/{id}/tracks` | `{"tracks": [{"lid","cid"}], "cached": bool}`. `lid` is the library song ID, `cid` the catalog ID. On a cache miss with tokens available, the engine fetches live and caches the result; with no tokens it returns an empty list and `cached:false` |
| GET | `/library/albums/{id}/tracks` | `{"tracks": [{"lid","cid"}], "cached": true}` from the local database. `l.` is prefixed to the ID if missing |

`POST /library/ingest` body (items follow Apple Music API resource objects):

```json
{
  "songs": [ { "id": "i.…", "type": "library-songs", "attributes": { } } ],
  "albums": [ ],
  "playlists": [ ],
  "playlistTracks": { "<playlistId>": [ ] },
  "revision": "<opaque token for delta sync>"
}
```

## Cache

| Method | Path | Description |
|---|---|---|
| GET | `/cache/stats` | `{"persistent": {"available","sizeBytes","limitBytes","ttlDays","count"}, "prewarm": {"entries","sizeBytes","limitBytes"}}`. Defaults shown when no limit is set: 500 MB persistent, 1 GB prewarm |
| PUT | `/cache/config` | Body (max 4 KB): `{"prewarmLimitMB": N, "persistLimitMB": N, "persistTTLDays": N}`; omitted fields are unchanged. Returns the effective config |
| DELETE | `/cache/playback?what=` | `persistent` (cached songs), `prewarm`, `segments`, or empty for all. `204` |
| GET | `/cache/mv` | `{"enabled","maxBytes","sizeBytes","quality"}` for the music-video cache |
| PUT | `/cache/mv` | Body (max 4 KB): `{"enabled": bool, "maxBytes": N}`, both optional. Returns the same shape as `GET` |
| DELETE | `/cache/mv` | Clear the music-video cache. `204` |

## Export

Exports are queued jobs; progress is also pushed as `export` SSE events.

| Method | Path | Description |
|---|---|---|
| POST | `/export` | Enqueue a job (max 64 KB). `202` with the job. `401` if no developer token or media token is available (supply `token` and `mut` in the body, or start playback first). `400` for an invalid request |
| GET | `/export` | List all jobs |
| GET | `/export/{id}` | One job; `404` if unknown |
| DELETE | `/export/{id}` | Cancel; `204`, or `404` |
| POST | `/export/{id}/retry` | Retry a `failed` or `cancelled` job; `202` with the job, `400` if not retryable, `404`, `401` without tokens |
| POST | `/export/{id}/priority` | Body: `{"priority": N}`. Higher runs sooner, FIFO among equals. `200` with the job, `404` unknown, `409` if already running or finished |

`POST /export` body:

```json
{
  "assetId": "1488408568",
  "storefront": "us",
  "token": "<optional developer JWT>",
  "mut": "<optional Music-User-Token>",
  "language": "en-US",
  "capabilities": { "lossless": true, "atmos": false, "video": false,
                    "playlist": false, "libraryPlaylist": false },
  "mvMaxHeight": 0,
  "outputDir": "/home/me/Music",
  "filenameTemplate": "{album_artist}/{album}/{track_number:02d} - {title}",
  "options": {
    "embedArtwork": true, "artworkSize": 3000,
    "embedLyrics": true, "lrcFormat": "lrc", "lrcType": "lyrics", "saveLrcSidecar": false,
    "overwritePolicy": "skip",
    "convertToFlac": false, "keepOriginal": false,
    "explicitChoice": "[E]", "cleanChoice": "[C]", "masterChoice": "[M]"
  },
  "hintTitle": "", "hintArtist": "", "hintArtwork": "",
  "priority": 0
}
```

- `capabilities.playlist` expands a playlist into one job per track (children inherit `priority`); `libraryPlaylist` uses the library API for `p.…` IDs.
- `overwritePolicy`: `skip` (default), `overwrite` or `rename`. `lrcFormat`: `lrc` or `ttml`. `lrcType`: `lyrics` or `syllable-lyrics`.
- Filename template variables: `{title}`, `{artist}`, `{album_artist}`, `{album}`, `{track_number}`, `{track_number:02d}`, `{disc_number}`, `{year}`, `{genre}`, `{codec}`, `{ext}`.
- `hint*` fields only let a UI show the job row before the catalog lookup finishes.

A job looks like:

```json
{
  "jobId": "…", "assetId": "…", "phase": "downloading", "percent": 42,
  "queuePos": 7, "queueIndex": 0, "priority": 0,
  "title": "…", "artistName": "…", "artworkUrl": "…",
  "bytesDone": 0, "bytesTotal": 0, "output": "", "error": "",
  "source": "network", "limitBps": null, "throttled": false,
  "createdAt": "…", "updatedAt": "…"
}
```

`phase` is one of `queued`, `resolving`, `downloading`, `tagging`, `moving`, `done`, `failed`, `cancelled`. `source` is `cache`, `playback` or `network`: where the bytes came from.

## Pages

Ready-made screens. Each returns `{kind, title, sections[], nextOffset?, total?}`; a section has `id, kind, title?, items[], hasMore` (`kind` is one of `hero shelf grid bricks list links banner`); an item has `id, kind, name, subtitle?, artwork?{url,width,height}` and more (see `sdk/pages`). In an artwork URL replace `{w}`, `{h}` and `{f}`. The developer token is fetched by the engine when none was supplied; `sf` picks the storefront, `Accept-Language` the language.

| Route | Parameters | Sign-in |
|---|---|---|
| `GET /pages/home` | `limit` | yes |
| `GET /pages/recommendation/{id}` | | yes |
| `GET /pages/new`, `/pages/radio`, `/pages/genres` | | no |
| `GET /pages/charts` | `genre`, `limit` | no |
| `GET /pages/search/landing` | | no |
| `GET /pages/search/suggestions` | `term` (answers `{terms, top}`) | no |
| `GET /pages/search` | `term`, `scope=library`, `types`, `limit`, `offset` | library scope only |
| `GET /pages/album/{id}`, `/pages/artist/{id}` | | no |
| `GET /pages/playlist/{id}` | `pl.` catalog, `p.` library playlist, `l.` library album | library ids |
| `GET /pages/room/{id}`, `/pages/music-video/{id}` | | no |
| `GET /pages/library`, `/pages/library/{kind}` | `limit`, `offset`, `sort`; kind is `albums artists songs playlists music-videos` | yes |
| `GET /pages/history` | | yes |

## Account

Actions on the signed-in listener's account. `kind` is one of `songs albums artists playlists music-videos`, or the same with `library-`.

| Route | Body or parameters |
|---|---|
| `GET /account/rating` | `kind`, `id`; answers `{rating}`: 1 favourite, -1 suggest less, 0 neither |
| `PUT /account/favorite` | `{"kind","id","on"}` |
| `PUT /account/suggest-less` | `{"kind","id","on"}` |
| `DELETE /account/library/{kind}/{id}` | |
| `GET /account/playlists`, `/account/profile` | |
| `POST /account/stations/{id}/next` | the next songs of a station |
| `GET /account/uploaded-videos/{id}` | `maxHeight`; answers `{url}` (it expires: ask each time) |

## A UI of your own

`MUSICKIT_UI_DIR=<folder>` serves a folder of static files at `/ui/`, same-origin with the API; `examples/web-ui` is a minimal one. To sign in without a DRM build, hand over the tokens MusicKit JS holds: `POST /library/token` `{"musicUserToken","developerToken"}`. Never log either.

## Errors

| Status | Meaning |
|---|---|
| 400 | Malformed input or failed validation |
| 401 | Missing credentials/tokens (for example no Music-User-Token) |
| 403 | Forbidden host/origin, or Apple rejected the token |
| 502 | Apple's service failed or returned an unexpected status |
| 503 | A required backend (DRM, VLC) is unavailable |
