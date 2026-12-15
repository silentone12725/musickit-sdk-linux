# DRM

There are two in-process DRM backends. A build carries one of them, chosen by build tag; the engine picks whichever is compiled in (`adamplay` first, then `widevine`).

| | Clean-room backend (default) | Hybris backend (optional) |
|---|---|---|
| Build tag | `widevine_backend` | `adamplay_backend` |
| Native library | `drm/` → `libdrm_client.so` | `drm-hybris/` → `libdrm_client.so` |
| Sign-in and lossless (ALAC) | The web player's token counts as the account; FairPlay keys come from the Go side | In-app sign-in (credentials, verification code) and FairPlay through Apple's Android libraries run by libhybris |
| Device-library HLS playlist (hi-res tier) | Not available | `get-m3u8-from-device` in `config.yaml` |
| Needs Apple's Android libraries | No | Yes (`scripts/fetch-fairplay-libs.sh`, never bundled) |
| Session is "signed in" when | `mpl_db/accounts.sqlitedb` has content, or `session-ready` exists | Only when `session-ready` exists (Apple's library creates an empty login database even when nobody is signed in) |

AAC and music video are the same in both: content keys come from Widevine in Go (`aacstream.AcquireKey`). Without either tag the backend is a stub: DRM is disabled and the engine falls back to AAC.

## Widevine device identity

Widevine requests need a device identity: `device_private_key` (PEM) and `device_client_id_blob`. Apple only accepts an emulator-derived identity; a self-generated one is rejected (`-42585`). It is loaded, in order, from:

1. `$MUSICKIT_WIDEVINE_DIR`, or `~/.config/musickit-sdk-linux/widevine`;
2. the app's copy, `~/.config/adam/adamplay` (copied into the first directory, never moved; skipped when `MUSICKIT_WIDEVINE_DIR` is set);
3. the identity embedded in this repository (`sdk/aacstream/cdm/identity/`).

An explicit `MUSICKIT_WIDEVINE_DIR` is never second-guessed: if it holds no identity, AAC/MV key requests fail with `ErrNoDeviceIdentity`.

## Components (clean-room backend, `drm/`)

| File | Role |
|---|---|
| `drm_linux.c` | The flat `drm_*` API the Go backend calls: session directory, account lookup, key contexts, AES-128-CBC sample decryption (OpenSSL `EVP`). The only file built into the Windows DLL |
| `drm_client.*`, `drm_types.h` | Clean-room client types and helpers shared with the Linux build |
| `fairplay*.c`, `fp_*.c` | Clean-room FairPlay building blocks (SPC/CKC parsing, HTTP exchange); built on Linux, not on the playback path |

## Session and key flow

1. `drm_init` records the session directory (`<base>/mpl_db`, `MUSIC_TOKEN`, `STOREFRONT_ID`) and reports `RUNNING` through the state callback. Credentials passed to it are ignored.
2. For each `skd://` key URI the engine acquires the content key in Go: `aacstream.AcquireKey` builds a Widevine PSSH, runs the software CDM, posts the challenge to Apple's `acquireWebPlaybackLicense` endpoint with the developer token and the user's music token, and unwraps the returned licence to a 16-byte AES key.
3. The backend opens a key context (`drm_open_key_context`), injects the key (`drm_set_key_context_key`) and decrypts samples in place with `drm_decrypt_sample_at` (whole 16-byte blocks, CBC, zero IV for CBCS ALAC).
4. There is **no zero-key fallback**: if a real key cannot be obtained, opening fails and the stream errors instead of emitting garbage audio.

## Hybris backend (`drm-hybris/`)

`libdrm_client.so` there is built from `drm_linux.c` (flat `drm_*` API), `drm_hybris.c` (loads Apple's Android libraries from `rootfs/system/lib64` through the embedded libhybris: `libhybris-core.so` and `hybris-linker/q.so` are tracked blobs), and `native/` (the vendored wrapper: FairPlay sign-in, lease and recovery). The Go side is `sdk/drm/adamplay_backend*.go`. See [drm-hybris/README.md](../drm-hybris/README.md).

## Layout

```
<drm dir>/libdrm_client.so|.dll    next to the engine binary ($ORIGIN rpath on Linux, exe directory on Windows)
<drm dir>/files/                   session data (created at runtime): mpl_db/, MUSIC_TOKEN, STOREFRONT_ID, …
```

On Windows the DLL needs `libcrypto-3-x64.dll` and `libwinpthread-1.dll` from the MSYS2 UCRT64 `bin/` directory beside it.

## Optional: Apple's Android libraries

Nothing from Apple is bundled with this repository. A backend that runs Apple's Android FairPlay libraries (the hybris backend in `drm-hybris/`, built with `-tags adamplay_backend`) needs them on disk; the built-in Widevine backend does not. `scripts/fetch-fairplay-libs.sh` downloads them from the sources pinned in `drm/fairplay-libs.lock` (shared by both backends), refuses any file whose SHA-256 differs, and skips files that are already current:

```sh
scripts/fetch-fairplay-libs.sh                    # to ~/.config/musickit-sdk-linux/drm/rootfs/system/lib64
scripts/fetch-fairplay-libs.sh --dest DIR --quiet
```

It exits 0 only when every library is in place and verified. `drm/rootfs/` is git-ignored: never commit the downloaded files.

## Failure modes

| Log line | Meaning |
|---|---|
| `DRM backend name=…` absent, `lossless=false` | The engine was built with neither `-tags widevine_backend` nor `-tags adamplay_backend` |
| `DRM backend unavailable` after a hybris build | `libdrm_client.so` from `drm-hybris/` is missing next to the engine, or Apple's libraries were not fetched |
| `key context refused …` | Key acquisition failed; check the session (`/api/v1/drm/status`) |
| `session: empty` in capabilities | No `MUSIC_TOKEN` / `STOREFRONT_ID` in the session directory yet |

## Testing

`go test ./sdk/drm` covers the manager, state machine and the CBCS protocol server with a fake backend; with `-tags adamplay_backend` (after `make -C drm-hybris libdrm_client.so`, linked through a spaceless path) it also covers the hybris backend's in-flight accounting. `make -C drm-hybris test` runs the C tests. Verify with a real playback.
