# drm-hybris

The optional hybris DRM backend: `libdrm_client.so` here loads Apple's own Android FairPlay libraries through an embedded libhybris, so the engine can sign in (credentials and verification code) and play lossless (ALAC) the way the Android app does. AAC and music video still use Widevine from Go. The default build does not use this directory; see [../docs/drm.md](../docs/drm.md) for how the two backends differ.

```sh
make libdrm_client.so                 # needs OpenSSL, libcurl, g++
../scripts/fetch-fairplay-libs.sh     # Apple's Android libraries, SHA-256 pinned, never committed
BACKEND=hybris ../scripts/build-engine.sh ../dist    # engine with -tags adamplay_backend
```

| Path | Role |
|---|---|
| `drm_linux.c`, `drm_types.h` | The flat `drm_*` API the Go backend calls (session directory, account files, state callback) |
| `drm_hybris.c/.h` | Loads the Android libraries from `rootfs/system/lib64`; serialises FairPlay calls; lease-recovery check |
| `embedded_loader.c`, `libhybris-core.so`, `hybris-linker/q.so` | The embedded libhybris loader (tracked binary blobs) |
| `native/` | Vendored wrapper: FairPlay sign-in, key contexts, lease and recovery, C++ exception guard |
| `stubs/` | Sources for the `libandroid`, `libOpenSLES` and `libdl` stubs (`make android-stubs`) |
| `tests/` | C tests (`make test`) |
| `WINDOWS.md` | Windows notes |

`rootfs/` and `files/` are git-ignored: they hold Apple's libraries and the signed-in session.
Link the Go side through a spaceless path when the repository path contains a space (cgo's `-L` cannot take one); `scripts/build-engine.sh` does this.
