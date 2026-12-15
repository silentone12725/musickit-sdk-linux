# Roadmap and known issues

Work that is queued, in rough priority order.

## Known issues

1. **Widevine identity is committed.** `sdk/aacstream/cdm/identity/` carries the emulator-derived identity (and earlier history contained one). Rotate it or move it out of the tree before making the repository public.

## Resolved


- **Security and robustness audit.** Fixed: the DRM client's HTTP/1.1 handling (framing, chunked, size cap, timeouts, redirects, retry rules, pooling, SIGPIPE) and RFC 6265 cookie scoping; the local API's per-user connection check and optional token; tool-path and export-output confinement; bounded, cancellable artwork download; slow SSE clients and stale `Last-Event-ID`; library and MV-cache key handling and schema errors; import-time filesystem side effects; session teardown, sliding expiry and per-instance state; DRM backend shutdown ordering; scheduler lifecycle; disk cache eviction and recency; dependencies (`govulncheck` clean).

- **Music-video playback stopping after about a second.** Cause: the segment handler streamed past a fragment's end into the next `moof` when FFmpeg's output burst ahead of the fragment indexer, so the browser rejected the stray partial box (`CHUNK_DEMUXER_ERROR_APPEND_FAILED`). Fixed by bounding each fragment with the end of its own `mdat` (`MVLiveIndex.FragLimitByIndex`), capping the unknown-end frontier at the parsed bytes (`ParsedBytes`), and a 64 KiB safety margin; covered by `TestMVLiveIndex_FragLimitFromMdatBeforeNextMoof`.
- **Stripped open-source ICU libs failing to load** (`__register_atfork`). `drm/build-icu-ndk.sh` now retargets the import to `pthread_atfork` after linking.

- **Architecture tests were no-ops.** `sdk/archtest` still matched the old `engine/...` import paths, so no rule ever ran. It now uses the SDK module path, fails if package discovery returns too few packages, and was verified against a deliberate forbidden import.
- **OpenAPI coverage.** `api/openapi.json` describes every route, and `server/openapi_test.go` fails when a registered route is missing from the spec.
- **Documentation accuracy.** `api.md` and `configuration.md` were checked against the handlers (for example `/library/sync` returns 410, VLC routes return 503 when unavailable).

- **DRM client TLS.** Server names are now verified against the certificate (previously only the chain was), and `MUSICKIT_TLS_PINS` enables optional SPKI SHA-256 pinning. No pins ship by default, so Apple certificate rotation cannot break playback.
- **Hard-coded `HiRes`.** It follows `BackendConfig.DisableHiRes` (`MUSICKIT_DISABLE_HIRES=1`). The account token carries no subscription tier, so hi-res is still assumed available otherwise.

- **Widevine identity loading.** Read from `MUSICKIT_WIDEVINE_DIR`, then the app's `~/.config/adam/adamplay`, then the embedded emulator-derived identity (re-added on purpose; see Known issues).

- **Vendored wrapper licence.** Upstream is MIT; licence texts added under `drm/native/`.

- **MV seek latency (step 1).** The from-0 download is parked while a seek producer gets playable (`aacstream.HoldBackground`), because CDN bandwidth is shared across connections.

- **MV seek, fragment-level path.** Seeks fetch and decrypt only the fragment holding the target (about 1.4 s against 2.8 s for the whole segment on the real CDN), with automatic FFmpeg fallback; see [architecture.md](architecture.md#mv-seeking).

## Deferred from the audit

- **The renderer sandbox and Apple's CSP** are left as they were in the Electron app: the AppImage runs without the Chromium sandbox (FUSE mounts break the zygote) and the page's CSP is stripped so it can reach the engine. Both need to be verified against the packaged app before changing.
- **The app and this SDK share their engine code and are kept in step by hand.** Making the app consume the SDK as a module would remove the duplication.
- **Last sync with the app (Adam 01991a2, 2026-12-15; previous 0761f49).** Brought over the engine changes since: the route table and its route inventory (`verification/routes`), `GET /diagnostics`, `POST /drm/authenticate/cancel`, the device-identity routes and identity store (export/import bundles), private temp dirs, the stricter loopback certificate, resumable-download and cache fixes, and the many new tests. The hybris backend (`adamplay_backend` tag, `drm-hybris/`) and its device-HLS option are ported too. Earlier sync (0761f49, 2026-11-10): Ported: the DRM manager layer (sign-in failure classes and attempt limiter, one sign-in at a time, full sign-out and forget-device, device identity, web-session tokens) running on this SDK's own Widevine backend, the matching CBCS client/server and key pre-warm, export hardening, HLS/library/disk-cache fixes for Windows, session keep-alive (`POST /playback/{id}/touch`), real stream duration, MV licence fallback, the stricter browser-origin check, the VLC gate and cgo-free build, `appdir`/`vlog`. Kept although the app retired them: the `video`, `video-dl`, `video-dl-info`, `video-raw`, `video-es` routes and the decrypted-MV disk cache.
- **Hybris backend (optional build).** `-tags adamplay_backend` with `drm-hybris/` signs in and plays lossless through Apple's Android libraries (fetched by `scripts/fetch-fairplay-libs.sh`, never bundled); AAC and music video stay on Widevine. The default build keeps the clean-room backend. The Widevine device identity is the emulator-derived one, read from the config directory (or copied from the app's `adam/adamplay`), never committed. Some exported helpers the app deleted as dead code (for example `ampapi.Search`, `vlc.SeekURL`) are gone from the merged packages; restore them from git history if a consumer needs them.
- **Large units.** `server.NewAPIServer` (about 290 lines), `server/handlers_playback.go` (about 1,450 lines) and `aacstream.DownloadMVSegmentsStreaming` mix wiring, HTTP and orchestration. Splitting them is a refactor with no behaviour change, so it wants its own tests first.
- **Error responses are plain text** from most handlers and JSON from a few; unifying them changes the API contract.
- **The library cache key is stored beside the ciphertext**, so it only guards against accidental disclosure. A real fix means the OS keyring.
- **`drm_https_fetch` has no caller** in the engine; it is exported API. The key and URL flows go through Apple's libraries.
- **Bulk `gosec` classes** (unchecked errors on best-effort writes, integer conversions in media parsing) were reviewed for the risky cases only.
- **Generated protobuf code** (`sdk/aacstream/cdm/wv_proto2.pb.go`) uses a deprecated API; regenerate with a current `protoc-gen-go`.

## Planned
- Validate fragment-level MV seeks against real Widevine-decrypted output in the player (the decrypt and the player's probe have only been exercised with synthetic and FFmpeg-built streams); consider promoting more of the seek flow into a small client library.

- Surface lease-recovery state (`Running`, `Scheduled`, `Refreshing`, `Failed`) in `/drm/status` and the SSE `drm` event.
- Progressive MV (itun) decryption through the in-process library.
- Split `server` handlers into focused packages behind small interfaces so individual areas (library, export, catalog) can be embedded without the rest.
- Provide a real recommendations client example that renders artwork and deep links.
- CI: build, `go test ./...` in all modules, `sdk/archtest`, `gofmt` check.
