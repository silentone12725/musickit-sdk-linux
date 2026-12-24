# The GrandSlam sign-in spike

A research spike into signing in to Apple Music through **GrandSlam**, the newer
authentication system Apple's own apps use, as an alternative to the password + 2FA
flow this SDK signs in with today (the FairPlay "wrapper" session, documented in
[`docs/drm.md`](../../docs/drm.md)). It is exploratory code from a sibling project
(`apple-music-linux`), carried over here because the SDK is the natural home for a
sign-in method, not a desktop app.

**Status: does not sign in yet.** Two independent approaches were tried; both got real
network traffic flowing and real Apple servers responding, and both stopped short of a
working session. Nothing here should be treated as a working feature — it is a map of
what was tried, how far it got, and where it stopped, so the next attempt does not
repeat the same dead ends.

## What GrandSlam is

GrandSlam (`GsService2`, internally "AMSCore"/"AuthKit") is the sign-in and token
system behind recent Apple ID logins, replacing the older plain `/WebObjects/`
password endpoints. Apple's own apps carry a native library (`libAMSKit.so` /
`libAuthKit`) that:

1. Looks up Apple's current service endpoints (`GET .../grandslam/GsService2/lookup/v2`).
2. Builds an `authenticate` request (SRP-based password exchange, or a stored
   credential token) and sends it with **anisette** headers — `X-Apple-I-MD` /
   `X-Apple-I-MD-M`, a one-time code derived from a per-device identity that Apple's
   servers provision and recognise ("ADI": Anisette Device Identity).
3. On success, returns tokens this project's existing wrapper gets a different way.

Why look at it at all: the current sign-in needs a full Android FairPlay client
(`drm-hybris/`) running Apple's Android libraries end to end, with all that implies for
build complexity and the 2FA UX. GrandSlam is comparatively narrow — one lookup call, one
authenticate call, one anisette identity — and is what Apple's own Android/macOS clients
actually use today. If it can be driven directly, it is a much smaller sign-in surface
than the current wrapper.

## Two approaches, two dead ends

### 1. Forging Apple's own responses by hand (`notes/grandslam-request-format.md`)

Apple's native GrandSlam code (`libAMSKit.so`, a C++ library built with OLLVM
obfuscation) was hosted directly via the existing hybris loader and driven by hand —
calling its C++ task objects (`CredentialsAuthenticateTask`) without a JVM, and
intercepting its HTTP calls at the `IHTTPProvider::submitRequest` vtable slot to inspect
what it sends and hand-craft what it receives.

**How far this got:**
- Captured the *exact* first request GrandSlam makes on Linux: a plain
  `GET https://gsd.apple.com/grandslam/GsService2/lookup/v2` with a specific
  Android-flavoured `User-Agent` — no body, no anisette yet.
- Diagnosed error 3169 (`idmsAccountLoginFailed` / `authenticationFailed`) as a real
  local decision, not a network failure: the task gives up *before* sending anything
  else, because it has no credential and no working anisette.
- Wired in real extracted-session credentials and a proper `AccountCredential` object,
  which got the task past credential preparation (error 3169 → ~49) for every credential
  type tried, but still only ever sent that one lookup request.
- Confirmed anisette is not (yet) the gate: the library's anisette provider was never
  even called — the task fails earlier, immediately after the lookup.
- Traced the real blocker to the lookup *response*: forging that response's bytes by
  hand into the library's internal buffer never produces a usable result. The library
  tries to decode the response body as a dictionary using an internal parser chosen by
  the HTTP `Content-Type` header. The forging code could place the response bytes but not
  a well-formed C++ header map next to them (the library exports no public constructor
  for one), so the decode fails with "Body was not of AnyMap type" regardless of whether
  the forged body was empty or Apple's real 4550-byte reply.

**Why it stopped:** making the library accept a forged response means hand-building an
internal C++ container (a `libc++` hash map) byte-for-byte, with no public API to do it
safely — a fragile, implementation-detail-dependent approach that breaks on the next
library update and risks memory corruption even when it "works". The dead-end is
recorded in detail in `notes/grandslam-request-format.md`, including the exact decode
error and the offsets involved, so a future attempt does not re-derive them.

Device-level provisioning for the anisette identity this approach would eventually need
*was* solved on its own, independent of the above — see "What does work" below.

### 2. Hosting Apple's real library inside a JVM (`amskit-jvm/`)

A second approach sidesteps the forging problem entirely: instead of pretending to be
GrandSlam's HTTP layer, run the *unmodified* `libAMSKit.so` Apple ships in the Android
app inside OpenJDK on Linux (via the same hybris loader), and let it do its own real
networking through a small Java `HttpURLConnection`-based provider. No response-forging,
no C++ internals to fake — Apple's library talks to Apple's real servers.

**How far this got:**
- The full plumbing works: resolving and registering ~3800 native methods by hand (the
  library is loaded through hybris, not the JVM's own class loader, so the JVM cannot
  `dlsym` them itself), a real HTTP provider, a real anisette provider backed by the
  Linux-native ADI implementation below, and a console-based 2FA prompt.
- A GrandSlam session initialises and runs end to end — against both a freshly
  provisioned Linux identity and a real phone's live, currently valid identity (pulled
  from a debuggable clone of the Android app for comparison, never committed here).
- Sign-in itself consistently fails with `ec=-29004 "environment mismatch"` on the
  anisette-sync call. Six separate hypotheses were tried and ruled out one by one
  (credential type, device identity, account id, device fingerprint fields, app bundle
  identifiers, header byte-for-byte comparison) — all identical, logged results.

**Why it stopped:** the leading remaining hypothesis is something below the request's
logical content — TLS/HTTP transport fingerprinting (cipher order, HTTP/1.1 vs HTTP/2,
connection reuse) distinguishing this harness's plain `HttpURLConnection` from whatever
HTTP stack Apple's real Android app uses. That was not tried before the spike ended. See
`amskit-jvm/README.md` for the full gotcha list and status.

## What does work: Linux-native anisette provisioning (`provisioning/`)

Independent of both approaches above, **provisioning a device identity for anisette
(`X-Apple-I-MD`) works end to end, without an Android emulator.** `provisioning/`
contains the two pieces:

- `stage9_prov_native.c` — calls Apple's own ADI (Anisette Device Identity) functions
  directly from the Android library (`libCoreADI.so` / `libstoreapi.so`, loaded via the
  same hybris mechanism `drm-hybris/` already uses), driving the provisioning handshake
  and, once provisioned, generating the one-time anisette codes.
- `provision_linux.py` — the network half: posts to Apple's `MidService`
  (`startMachineProvisioning` / `finishMachineProvisioning`) endpoints, which (unlike the
  GrandSlam lookup/authenticate calls) need no anisette themselves, and feeds the
  exchanged values through `stage9_prov_native`.

Run together, these produce a real, Apple-recognised device identity (`adi.pb`) and can
then generate `X-Apple-I-MD` / `X-Apple-I-MD-M` values from it — the piece both
approaches above need and neither had to re-solve. This is the one part of the spike
that is a genuinely reusable building block, not just a record of a dead end.

**These two files need the libraries this repository's own DRM backend already stages**
(`libCoreADI.so` etc., plus the hybris loader) to actually run; they are not a
standalone tool. They are included here as working reference code for the ADI
handshake, not as a ready-to-run script.

## What is *not* included here

The two approaches above moved through about twenty incremental C probes
(`stage2` through `stage23` in the original exploration) as each hypothesis was tested
and discarded. Only the final state of each line of investigation is kept here — the
request-format findings for the hand-forging approach, and the JVM bridge's `README.md`
for the hosting approach. The intermediate probes, and the full AMSKit JVM bridge source
(the JNI glue and Java classes themselves), are left out of this public repository: they
were exploratory, several hundred lines each, and superseded by later steps in the same
investigation — keeping them would add a lot of code that nobody should build on without
first understanding it is a documented dead end. If the JVM-hosting approach is picked
back up, the gotcha list in `amskit-jvm/README.md` is the starting point; the actual
bridge code would need to be rebuilt (it is straightforward Java/JNI glue, not the hard
part — the hard part is the transport-level mismatch described above).

## Risk notes for anyone picking this up

- GrandSlam's `authenticate` call, once it fires, is a real sign-in attempt against
  Apple's servers under the account's real device identity. Rate limiting and account
  lockout are real risks; do not loop retries against production endpoints.
- A device identity (`adi.pb`) pulled from or matching a real phone must never be
  re-provisioned from this code — doing so re-registers that identifier with Apple under
  a different client, which can invalidate the phone's own live session. The original
  harness defaulted to refusing this (`allowReprovision=false`); keep that default if
  this is revived.
- Nothing here handles credentials beyond passing through what the caller supplies;
  there is no credential storage added by this spike.
