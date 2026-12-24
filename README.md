<div align="center">

# musickit-sdk-linux

A local engine and HTTP API that gives Linux applications Apple Music playback with real FairPlay DRM, lossless audio, lyrics, library access and downloads.

</div>

> [!IMPORTANT]
> **Disclaimer.** This project is not affiliated with, authorized by, or endorsed by Apple Inc. "Apple Music" and related marks belong to Apple Inc. It is an independent implementation for personal use and requires an active Apple Music subscription. Review Apple's terms before using it.

## What it is

`musickit-sdk-linux` is a Go engine that runs next to your application and talks to Apple Music on its behalf. Your application (a desktop player, a TUI, a script) speaks plain HTTPS/JSON to `127.0.0.1`; the engine handles everything that is hard to do from a UI process:

- **FairPlay DRM** — key exchange and sample decryption, through an in-process DRM client. Two backends: the clean-room one (`drm/`, default) and an optional hybris backend (`drm-hybris/`) that signs in and plays lossless through Apple's own Android libraries. AAC and music video always use Widevine.
- **Streaming** — HLS parsing, segment download, CBCS decryption, ALAC / AAC / Dolby Atmos / music video.
- **Playback** — optional in-process libvlc output for gapless lossless audio.
- **Catalog & library** — album, playlist and artist detail, encrypted local library cache, lyrics, metadata, artwork.
- **Personalisation** — recommendations, heavy rotation and recently played feeds (see [docs/recommendations.md](docs/recommendations.md); these are provided as ready-to-use but unused endpoints).
- **Prefetch & cache** — a scheduler warms upcoming tracks; persistent disk and segment caches.
- **Export** — queue-based track export with tagging.
- **Events** — a Server-Sent Events channel for DRM state, playback and export progress.

## Quick start

With Go 1.26 or newer, one command gives a running engine and a web page to search with (no C libraries, no DRM build):

```sh
git clone https://github.com/silentone12725/musickit-sdk-linux.git && cd musickit-sdk-linux
CGO_ENABLED=0 MUSICKIT_UI_DIR=examples/web-ui go run ./server/cmd/musickit-engine --api 20025
```

Open <https://127.0.0.1:20025/ui/> and accept the self-signed certificate once. Browsing and search work without signing in; playback and your library need a sign-in (see [docs/api.md](docs/api.md#a-ui-of-your-own)). Point `MUSICKIT_UI_DIR` at your own folder to use your own UI.

## What you get

| Area | Endpoints under `/api/v1` |
|---|---|
| Ready-made pages (home, new, radio, charts, search, album, artist, playlist, library, history) | `/pages/*` |
| Account actions (favourite, suggest less, delete, playlists, station queue) | `/account/*` |
| Playback: AAC, ALAC, Atmos, music video, live radio | `/playback`, `/radio/play` |
| Playing on the engine's own sound card (needs libvlc) | `/vlc/*` |
| Sign-in with 2FA (needs a DRM build) | `/drm/*` |
| Lyrics, artwork, metadata | `/lyrics/{id}` and friends |
| Export, cache control, headphone EQ, spatial audio | `/export`, `/cache/*`, `/eq*`, `/spatial` |
| Progress and state as server-sent events | `/events` |

Pages share one shape, `{title, sections: [{title, kind, items: [...]}]}`, so one renderer draws every screen.

## Full build (lossless, sign-in, the engine's own player)

```sh
# 1. Build the DRM client library and the engine (see docs/building.md; Windows is covered there too)
make -C drm libdrm_client.so
scripts/build-engine.sh dist

#    Optional: the hybris backend (sign-in and lossless through Apple's Android libraries)
#    make -C drm-hybris libdrm_client.so && scripts/fetch-fairplay-libs.sh && BACKEND=hybris scripts/build-engine.sh dist

# 2. Run it
cd <directory containing drm/>   # or set drm-binary-path in config.yaml
./dist/musickit-engine --api 20025
```

```sh
# 3. Talk to it (self-signed loopback certificate, hence -k)
curl -sk https://127.0.0.1:20025/api/v1/status
curl -sk https://127.0.0.1:20025/api/v1/capabilities
```

The engine only accepts requests whose `Host` is a loopback address and whose browser `Origin`, if any, is `https://music.apple.com` or a loopback origin on the engine's own port (`MUSICKIT_ALLOW_LOCAL_ORIGINS=1` allows any loopback port). See [docs/security.md](docs/security.md).

## Requirements

- Go 1.26+. Linux x86_64 is what is used; see [docs/building.md](docs/building.md) for Windows.
- For the full build: gcc, make, OpenSSL development files and libvlc.
- `ffmpeg` for music video, export and some Atmos paths.
- Lossless and Atmos need a DRM build. With the hybris backend, `scripts/fetch-fairplay-libs.sh` downloads Apple's Android libraries, which are not in this repository.
- AAC and music video use a Widevine device identity; see [docs/drm.md](docs/drm.md).
- An active Apple Music subscription.

## Settings

The ones a UI developer needs; the full list is in [docs/configuration.md](docs/configuration.md).

| Variable | Effect |
|---|---|
| `MUSICKIT_UI_DIR` | Serve this folder at `/ui/` |
| `MUSICKIT_ALLOW_LOCAL_ORIGINS=1` | Let a UI on another loopback port (a dev server) call the API |
| `MUSICKIT_API_TOKEN` | Require this token on requests |
| `MUSICKIT_AUTOEQ_WARM=0` | Do not download headphone presets in the background |
| `MUSICKIT_EXPORT_ROOTS` | Folders exports may write into |

## Security

The API listens on loopback only, over TLS with a certificate made at start. It has no login of its own unless `MUSICKIT_API_TOKEN` is set. It refuses non-loopback `Host` headers and foreign browser origins. Do not expose it to a network. See [docs/security.md](docs/security.md).

## Documentation

| Document | Contents |
|---|---|
| [docs/architecture.md](docs/architecture.md) | Components, data flow, package map |
| [docs/api.md](docs/api.md) | Every HTTP endpoint, request and response shapes |
| [docs/recommendations.md](docs/recommendations.md) | The personalised feed endpoints |
| [docs/drm.md](docs/drm.md) | The two DRM backends, key flow, the Widevine identity, runtime layout |
| [docs/building.md](docs/building.md) | Prerequisites and build steps |
| [docs/configuration.md](docs/configuration.md) | `config.yaml`, flags, environment variables, paths |
| [docs/FINDINGS.md](docs/FINDINGS.md) | How Apple Music behaves, learned while building a client |
| [docs/embedding.md](docs/embedding.md) | Using the engine from your own application (curl, JavaScript, Go) |
| [docs/security.md](docs/security.md) | Threat model, hardening, known issues |
| [docs/ROADMAP.md](docs/ROADMAP.md) | Known issues and planned work |
| [NOTICE.md](NOTICE.md) | Third-party code and credits |

## Repository layout

The SDK is deliberately split into parts that can be used, built and replaced independently.

```
musickit-sdk-linux/
├── drm/        C library (libdrm_client.so): clean-room FairPlay session, key exchange, decrypt
├── drm-hybris/ Optional hybris backend: runs Apple's Android FairPlay libraries (adamplay_backend tag)
├── sdk/        Go module: reusable libraries — media, pipeline, playback, hls, fairplay,
│               drm, ampapi, pages, library, export, prefetch, vlc, …  (no HTTP server)
├── server/     Go module: the HTTP API as an importable package + cmd/musickit-engine
├── examples/   Go module: runnable examples (SDK-only Go program, curl and Node clients)
├── api/        openapi.json (every route; checked against the server by a test)
├── verification/routes/  generated route inventory (checked against the server by a test)
├── scripts/    build helpers
└── docs/       documentation
```

`sdk` never imports `server`, so you can use the libraries without the engine, or write a different front end. Details in [docs/architecture.md](docs/architecture.md); each part has its own README ([sdk](sdk/README.md), [server](server/README.md), [drm](drm/README.md), [drm-hybris](drm-hybris/README.md), [examples](examples/README.md)).

## What is and is not tested

`go test ./...` in `sdk`, `server` and `examples` runs offline against fakes and recorded responses. The `/pages` and `/account` endpoints and the web-ui example are new: they have not been run against Apple. Windows is untested for them.

Linux x86_64. ALAC/AAC playback and the DRM client are in daily use. Music-video playback and some endpoints are still evolving; each endpoint's stability is noted in [docs/api.md](docs/api.md).

## License

MIT — see [LICENSE](LICENSE). Third-party components keep their own licences; see [NOTICE.md](NOTICE.md).
