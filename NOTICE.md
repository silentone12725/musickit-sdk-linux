# Third-party code and credits

This project is MIT licensed (see `LICENSE`). It includes or depends on the following; each retains its own licence.

| Component | Where | Notes |
|---|---|---|
| cJSON v1.7.19 | `drm-hybris/native/cJSON.*` | MIT, Dave Gamble and contributors |
| Vendored FairPlay wrapper, libhybris loader | `drm-hybris/native/`, `drm-hybris/libhybris-core.so`, `drm-hybris/hybris-linker/q.so` | The wrapper derives from an MIT-licensed wrapper (the `zhaarey/wrapper` lineage it was forked from declares no licence); libhybris keeps its own licence. Apple's Android libraries are downloaded at run time and never redistributed |
| Cavern patch | `scripts/cavern-pipe.patch`, `sdk/cavern/cavern-pipe.patch` | Contains lines of [VoidXH/Cavern](https://github.com/VoidXH/Cavern), which has its own, non-MIT licence; those lines are not covered by this project's MIT licence. `scripts/install-cavern.sh` builds Cavern from its own source |
| Widevine device identity | `sdk/aacstream/cdm/identity/` | An emulator-derived CDM identity, used as the last-resort default. It is not this project's work and the MIT licence grants no rights to it; supply your own with `MUSICKIT_WIDEVINE_DIR` |
| Recorded catalog responses | `sdk/pages/testdata/` | Test fixtures: Apple's public catalog and editorial data, which belongs to Apple and the rights holders |
| `github.com/zhaarey/go-mp4tag` | Go dependency of `sdk/export` | MP4 tagging library |
| Other Go modules | `sdk/go.mod`, `server/go.mod` | See each module's licence |

"Apple", "Apple Music" and "FairPlay" are trademarks of Apple Inc. "Widevine" belongs to Google LLC. This project is not affiliated with either company.

## Use

This software talks to Apple's services with your own account and subscription. Using it may break Apple's terms of service, and working with DRM is restricted by law in some countries. You are responsible for how you use it. It is not for sharing or redistributing music you have no right to share.
