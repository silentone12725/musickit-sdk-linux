# Third-party code and credits

This project is MIT licensed (see `LICENSE`). It includes or depends on the following; each retains its own licence.

| Component | Where | Notes |
|---|---|---|
| cJSON v1.7.19 | `drm-hybris/native/cJSON.*` | MIT, Dave Gamble and contributors |
| Vendored FairPlay wrapper, libhybris loader | `drm-hybris/native/`, `drm-hybris/libhybris-core.so`, `drm-hybris/hybris-linker/q.so` | The wrapper derives from an MIT-licensed wrapper (the `zhaarey/wrapper` lineage it was forked from declares no licence); libhybris keeps its own licence. Apple's Android libraries are downloaded at run time and never redistributed |
| `github.com/zhaarey/go-mp4tag` | Go dependency of `sdk/export` | MP4 tagging library |
| Other Go modules | `sdk/go.mod`, `server/go.mod` | See each module's licence |

"Apple", "Apple Music" and "FairPlay" are trademarks of Apple Inc. "Widevine" belongs to Google LLC. This project is not affiliated with either company.
