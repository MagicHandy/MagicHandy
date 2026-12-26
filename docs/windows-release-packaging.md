# Windows Release Packaging

MagicHandy can build two Windows x64 artifacts from one staged payload:

- `MagicHandy-<version>-windows-amd64-setup.exe`
- `MagicHandy-<version>-windows-amd64-portable.zip`

The setup EXE is a thin Inno Setup shell with a native x64 loader and non-solid
`zip/9` payload compression. This avoids the 32-bit loader and opaque solid
ultra-LZMA stream used by the withdrawn alpha.6 package. Microsoft completed its
review of that exact alpha.6 file as `Not malware` and removed the detection.
ADR 0014 therefore permits alpha.8 through alpha.11, alpha.13 through
alpha.64, alpha.66 through alpha.94, 1.0.0, 1.1.0, 1.2.0, 1.3.0, 1.3.1, 1.3.2, 1.4.0 and 1.5.0 setup publication through a
dedicated policy bound to those versions and case. Alpha.9 through alpha.11,
alpha.13 through alpha.64, alpha.66 through alpha.94, 1.0.0, 1.1.0, 1.2.0, 1.3.0, 1.3.1, 1.3.2, 1.4.0 and 1.5.0 also add a
Defender scan of the exact public artifact directory. Alpha.12's portable-only
GitHub Release was withdrawn; its source tag remains immutable. A later unsigned
setup fails closed until another explicit review decision. The exception does
not establish publisher identity; trusted Authenticode remains the production
target.
The portable archive contains the app, workers, optional-module helper scripts,
license, source notice, and release manifest. It does not bundle models,
Python, CUDA, llama.cpp, or Parakeet; those remain explicit setup choices.

Release versions and tag policy are defined in
[Versioning And Releases](versioning-and-releases.md). Local build and test
commands never publish. The tag-triggered workflow publishes only after its own
quality, installer-policy, Defender, and exact setup lifecycle gates pass.

## Build Prerequisites

The release builder, unlike the installed app, needs:

- Go from `go.mod`;
- Node.js 24 and npm;
- Inno Setup 7 (the native x64 setup loader is not available in version 6); and
- Git metadata for clean-source provenance verification.

On this machine Inno Setup is normally discovered at:

```text
C:\Program Files\Inno Setup 7\ISCC.exe
```

Windows workflows install the official Inno Setup 7.0.2 x64 asset from its
immutable upstream release URL and verify the pinned SHA-256 before execution.
The compiler path is passed explicitly to the release builder; the older
Chocolatey version 6 package is not an allowed fallback.

## Build

From the repository root:

```powershell
$commit = git rev-parse HEAD
.\scripts\release\Build-WindowsRelease.ps1 `
  -Version 0.0.0-local `
  -Commit $commit
```

The script runs `npm ci` and the production frontend build, cross-builds the
core and three Go voice adapters with `CGO_ENABLED=0`, stages the payload,
creates the portable ZIP, optionally compiles a native-x64 unsigned Inno Setup
lifecycle candidate, and writes
`MagicHandy-<version>-windows-amd64-SHA256SUMS.txt` under `artifacts\`.

Useful build-only options:

| Option | Purpose |
| --- | --- |
| `-OutputRoot PATH` | Write artifacts outside the default `artifacts\` folder |
| `-ISCCPath PATH` | Select a specific Inno compiler |
| `-SkipFrontendBuild` | Reuse the existing canonical `web/dist`; local debugging only |
| `-SkipInstaller` | Build a portable-only artifact set for fallback or local inspection |
| `-KeepStaging` | Retain the temporary payload for inspection |
| `-AllowDirty` | Permit a local smoke build and mark its source state dirty/unverified; never publish it |

By default, packaging refuses a dirty worktree or a source tree whose Git
metadata cannot be verified. This prevents a binary built from local edits from
claiming that it corresponds exactly to `HEAD`.

## Payload Contract

The staged `MagicHandy` directory contains:

- `magichandy.exe`;
- `voice-parakeet-worker.exe`;
- `voice-openai-tts-worker.exe`;
- `voice-elevenlabs-worker.exe`;
- `bluetooth-worker.exe`, the shared Handy and Coyote Bluetooth helper;
- setup and TTS PowerShell/Python helpers under `scripts\`;
- the managed llama.cpp installer plus its pinned upstream MIT license under
  `scripts\`;
- the project documentation tree, so relative links in the packaged README stay
  usable offline;
- `LICENSE`, `README.md`, and `SOURCE.txt`; and
- `release-manifest.json` with version, exact commit, source URL, file sizes,
  and per-file SHA-256 hashes.

`magichandy.exe` carries the brand icon, linked from
`cmd/magichandy/resource_windows_amd64.syso`. The setup executable takes its
icon and wizard images from `assets/brand/`
([ADR 0074](decisions/0074-windows-icon-and-installer-artwork.md)). The
worker executables have no icon.

The manifest is generated after all payload files except the manifest itself
are staged. Setup-bearing CI and reviewed public packages cover the portable ZIP
and setup EXE in the outer checksum. A portable-only package covers only the ZIP.

## Local Acceptance

Build with a disposable version, then verify the payload and isolated
current-user install lifecycle:

```powershell
$commit = (git rev-parse HEAD).Trim()
.\scripts\release\Test-WindowsRelease.ps1 `
  -Version 0.0.0-local `
  -Commit $commit `
  -ArtifactPolicy UnsignedCI `
  -ExerciseInstaller
```

The test expands the portable ZIP, verifies exact version/provenance and every
manifest/outer hash, installs to an isolated custom directory, verifies the
desktop and Start Menu choices plus Add/Remove Programs metadata, performs an
active-process over-install, confirms settings survive, and exercises explicit
data retention before cleaning up.

`-ExerciseDefaultInstall` additionally tests the real Program Files default and
`%APPDATA%\MagicHandy` purge/reinstall boundary. It requires an elevated clean
test host and refuses to run if an existing install, data directory, shortcut,
or uninstall entry would be touched. CI runs this form on a disposable Windows
runner.

The reviewed public release shape is built and verified in one dedicated
directory. The exact setup then receives lifecycle verification:

```powershell
$commit = (git rev-parse HEAD).Trim()
.\scripts\release\Build-WindowsRelease.ps1 `
  -Version 1.5.0 `
  -Commit $commit `
  -OutputRoot artifacts\release `
  -SkipFrontendBuild
.\scripts\release\Test-WindowsRelease.ps1 `
  -Version 1.5.0 `
  -Commit $commit `
  -ArtifactsRoot artifacts\release `
  -ArtifactPolicy ReviewedUnsignedPublic `
  -ReviewedFalsePositiveCaseID 15c1e36d-fb35-4c5d-85de-83707169818a `
  -ExerciseInstaller
```

`ReviewedUnsignedPublic` accepts only alpha.8 through alpha.11, alpha.13
through alpha.64, alpha.66 through alpha.94, 1.0.0, 1.1.0, 1.2.0, 1.3.0, 1.3.1, 1.3.2, 1.4.0 and 1.5.0 with the recorded
Microsoft case ID and checks the x64 unsigned setup, five x64 payload executables, manifests,
and both outer hashes.
`SignedPublic` is the fail-closed long-term policy. It requires valid,
timestamped Authenticode on the setup executable and all five payload
executables, rejects self-signed certificates, and requires the approved
certificate's 40-character thumbprint through `-ExpectedSignerThumbprint`. The
current workflow does not select this policy because no protected signing
identity has been provisioned.

`PortablePublic` rejects any setup executable and requires exactly the portable
ZIP plus its one-entry checksum file. Pull-request packaging still builds and
exercises the unsigned setup as CI-only evidence.

Interactive uninstall asks whether to remove `%APPDATA%\MagicHandy`, including
settings, history, imported managed models, managed runtimes, and voice modules.
Yes is the recommended clean-reinstall choice. Silent uninstall purges by
default. `/KEEPUSERDATA` preserves that tree and `/PURGEUSERDATA` states clean
removal explicitly. External Ollama models, media/funscript folders, source
checkouts, and custom `-data-dir` paths are outside this boundary. Standalone
managed-voice setup falls back to this same app-data root. Source bootstrap
metadata under `%LOCALAPPDATA%` is separate, is not read by the packaged app,
and is not removed with a package.

## CI Workflow

`.github/workflows/package-windows.yml` runs with read-only repository access on
relevant pull requests and manual dispatch. It:

1. builds unsigned CI-only artifacts;
2. verifies the setup loader and every payload executable are x64, then checks
   portable payload provenance and every manifest hash;
3. verifies the outer checksum file;
4. verifies custom and Program Files installs, shortcuts, ARP metadata,
   over-install, explicit retention, clean purge, and fresh reinstall state;
5. uploads a visibly named, short-lived `unsigned-ci` workflow artifact for
   review.

It has no release trigger and never invokes a GitHub Release API. Artifact
retention is seven days.

`.github/workflows/release-windows.yml` runs only for a supported SemVer tag.
It requires that the exact tagged commit matches the current `origin/main` tip,
that the checkout is clean, and that matching release notes exist. It reruns
Go, race, lint, pure-Go, frontend, Python voice adapters, installer, package, and full Windows
lifecycle gates. It builds setup, portable ZIP, and checksum in the dedicated
public directory, scans the exact directory with Microsoft Defender, verifies
that setup with `ReviewedUnsignedPublic`, and creates the GitHub Release from
three explicit paths. No wildcard publishes a release asset. Prerelease tags
are marked as GitHub prereleases.

## Release Boundaries

- Reviewed public setup remains visibly unsigned. Do not bypass Defender
  or SmartScreen if a new artifact is classified as unsafe; withdraw and submit
  that exact hash for analysis. A real certificate, protected signing identity,
  timestamp service, and revocation process remain required to retire the
  unsigned exception.
- Versioned builds can discover the latest compatible GitHub Release and notify
  the user. Stable builds exclude prereleases; prerelease builds can advance
  through compatible stages. The check is cached, can be set to manual-only, and never downloads or
  runs an installer. See [Release Checks And Update Handoff](update-checks.md).
- There is no silent in-app updater. Source users run `update.ps1`; packaged
  users install a reviewed newer package over the existing app.
- The app binds loopback by default. The initial setup and Access settings offer
  Local only, LAN + local, and explicit Public access with HTTPS and accounts.
  Guided setup prepares local or public certificates and shows the required
  ports; it never changes router, firewall, or client trust settings. Public
  certificate issuance and renewal require reachable external TCP 443. See
  [HTTPS and accounts](https-and-accounts.md) for direct and proxy deployment.
- Optional external runtimes are downloaded or installed only after an explicit
  GUI action. Managed llama.cpp uses official checksum-pinned CPU/CUDA bundles
  and no compiler toolchain; its files do not inflate the core release payload.

See [ADR 0013](decisions/0013-windows-distribution-boundaries.md) for the wider
distribution boundaries and
[ADR 0014](decisions/0014-public-windows-signing-gate.md) for the public signing
gate introduced after the withdrawn alpha.6 installer.
