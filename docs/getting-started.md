# Getting Started

Everything you need to install, update, and run MagicHandy from source. The
[README](../README.md) carries the short version; this page carries the detail.

## Windows release package

Find the newest Windows x64 release on the
[MagicHandy releases page](https://github.com/MagicHandy/MagicHandy/releases).
Download its setup EXE and `SHA256SUMS` file, verify the setup hash, and run it.
The portable ZIP remains available when installer integration is not wanted.
The prebuilt core requires no Go, Node, Python, CMake, or Visual Studio and opens
the same guided setup described below.

The executables remain unsigned. Microsoft completed false-positive case
`15c1e36d-fb35-4c5d-85de-83707169818a` with final determination `Not malware`
and removed the alpha.6 detection. Each approved unsigned release uses the
x64 setup with non-solid compression. The release workflow scans the exact
public files with Defender and tests the installer lifecycle before
publication. If
Defender or SmartScreen classifies a new download as unsafe, do not bypass the
warning; retain the checksum and report the detection.
Build and acceptance commands are in
[windows-release-packaging.md](windows-release-packaging.md).

The Start menu and desktop shortcuts open a MagicHandy console window next to
the browser. It shows the app address as a link (Ctrl+click it in Windows
Terminal) and recent activity. Its keys are O to open the app, C to copy the
link, S or Esc to stop motion, D to show details and Q twice to quit. Keep
the window open while you use MagicHandy; closing it stops the app. Start
with `-console plain` to get the raw JSON logs instead.

Versioned builds check the latest compatible GitHub Release and notify through
the app. Stable builds ignore prereleases; alpha, beta, and release-candidate
builds can follow newer compatible prereleases. **Settings > General > Updates** provides an
explicit check and a manual-only preference. The app opens the release page;
it does not silently download or run an artifact. Setup over-install upgrades
replace the old program files while preserving `%APPDATA%\MagicHandy`, existing
settings, imported models, and history. The installer opens the normal app
route after an upgrade instead of forcing the setup wizard to reappear. Full
trust boundaries are in
[update-checks.md](update-checks.md).

## Windows source bootstrap (`install.ps1`)

On a machine without Git or other development dependencies, open PowerShell in
the desired parent folder and run:

```powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$bootstrap = Join-Path $env:TEMP 'MagicHandy-bootstrap.ps1'
Invoke-WebRequest -UseBasicParsing 'https://raw.githubusercontent.com/MagicHandy/MagicHandy/main/bootstrap.ps1' -OutFile $bootstrap
powershell.exe -NoProfile -ExecutionPolicy Bypass -File $bootstrap
```

From an existing project checkout:

```powershell
.\install.ps1
```

The source bootstrap can start on a clean 64-bit Windows machine. With no
feature flags, it installs or repairs only Git, WinGet, and Go as needed, builds
the core and first-party Go workers, writes a launcher, and opens `#/setup`.
App language, chat language, device, model runtime, model, Parakeet, and local
TTS choices are made in that GUI and remain available from Settings later.

This split keeps one interactive decision tree. The PowerShell scripts retain
explicit flags for unattended or managed deployments, but a normal install no
longer asks a long sequence of console questions.

The guided setup explains each optional path before it runs:

- The source bootstrap repairs Windows Package Manager (WinGet) through
  Microsoft's supported path when needed, then installs and verifies Go.
- Choosing the **managed llama.cpp runtime** downloads an official,
  checksum-pinned CPU or CUDA bundle. It does not install Git, CMake, Visual
  Studio, MSYS2, or the CUDA Toolkit.
- **Easy setup** (the default on the first page) checks your GPU, disk space
  and installers, says which of chat, voice output and voice input your computer
  can run, picks the tested model that fits, and asks only how explicit chat
  should be, whether to speak replies and whether to talk instead of typing.
  **Custom setup** keeps every step and choice.
- The Chat AI step offers tested chat models rated against your GPU: a 12B
  model for cards with about 10 GB or more, and a faster E4B model for 6 to 8 GB
  cards. The download (4 to 7 GB) runs in the install plan, resumes if
  interrupted, is checked against a pinned SHA-256, and becomes the selected
  model. Existing GGUF files and Ollama libraries can still be imported instead,
  and "Add a model later" installs only the runtime. Without an NVIDIA GPU, chat
  starts skipped because CPU replies are too slow for live use.
- Choosing an **existing Ollama** install avoids the managed llama.cpp runtime
  and its disk use.
- Managed llama.cpp is the tightly controlled path: MagicHandy pins and tunes
  the runner and owns startup, model loading, structured replies, and
  diagnostics. Ollama is the simpler space-saving choice when an existing
  installation and model library should remain externally managed.
- CUDA normally makes local LLM and TTS inference much faster on a supported
  NVIDIA GPU. It also consumes disk and VRAM and requires a compatible driver;
  the managed llama.cpp CUDA bundle needs no separately installed Toolkit.
- The bootstrap builds the core and all first-party Go voice adapters.
  The optional Parakeet runner and its roughly 646 MiB model are a separate,
  checksum-verified GUI action, and voice remains disabled until you enable it.
- Optional Faster Qwen3-TTS and Chatterbox local speech modules are choices in
  guided setup. The selected path bootstraps WinGet, uv, managed
  Python, PyTorch, and its model as needed. Those files remain isolated and
  never become normal app or llama.cpp dependencies.
- Enabled speech input and **Speak chat replies** load their configured workers
  automatically on later app starts. Installing assets alone does not enable
  either feature.
- It can write a `Start-MagicHandy.ps1` launcher, and when setup is done the
  app opens at <http://127.0.0.1:49717>.

### Useful flags

| Flag | Effect |
| --- | --- |
| `-UILanguage ja` | Set the installer and app UI locale (`en`, `es`, `pt-BR`, `zh-Hans`, or `ja`) |
| `-ChatLanguage es` | Select the matching built-in chat reply prompt |
| `-SkipLlamaBuild` | Choose Ollama and skip managed llama.cpp |
| `-Yes` | Unattended: accepts the displayed third-party package licenses and large-download choices |
| `-LlamaBackend cuda` | Select the CUDA build of managed llama.cpp |
| `-TTSModule chatterbox` | Install managed local Chatterbox (`faster-qwen3-tts` is the NVIDIA cloning-quality path) |
| `-TTSDevice cpu` | Keep Chatterbox off the GPU (`cuda` is faster on supported NVIDIA hardware) |
| `-PlanOnly` | Show the planned work without doing any of it |

Example unattended CUDA source-toolchain setup:

```powershell
.\install.ps1 -Yes -LlamaBackend cuda
```

The installer stores only non-secret choices in
`%LOCALAPPDATA%\MagicHandy\install-state.json`. Provider credentials and the
Handy connection key never enter installer state.

The UI and chat locales are stored with those choices and applied to the real
SQLite-backed app settings after a successful build. If the wrong language was
selected, run:

```powershell
.\change-language.ps1
```

The recovery script shows native language names before any language-dependent
text. If this checkout is running, it sends Emergency Stop and safely restarts
the app so an old in-memory settings snapshot cannot overwrite the change.

Package IDs, the state schema, and the full command reference live in
[source-installer.md](source-installer.md).

## Optional local TTS

Guided setup offers local cloning directly. It requires no preinstalled
Python, uv, PyTorch, or compiler: Faster Qwen receives managed Python 3.11,
while Chatterbox receives Python 3.10 for its prebuilt Windows wheels. The
standalone entry point remains available:

```powershell
.\scripts\install-tts-module.ps1
```

The script offers Faster Qwen3-TTS for NVIDIA/CUDA systems and Chatterbox
Turbo as the CPU/broader-hardware fallback. It repairs WinGet if needed and
shows the pinned source, license, model, destination, and multi-gigabyte
download warning before
consent, creates an isolated CPython virtual environment, uses `uv` to install
its packages, and writes the selected
provider and auto-launch choice into MagicHandy's SQLite settings. Use
`-PlanOnly` to inspect the operation without changing the machine.

Setup verifies real Git and `uv` executables instead of trusting aliases,
installs constrained dependency versions, and tests the final Python/native
runtime and selected CUDA backend before downloading a model. Native SoX and
FFmpeg are not required for the managed 12 Hz Qwen and WAV-only Chatterbox
paths.

The managed Python runtime, uv package cache, and uv credential lock files live
below the selected voice module in `%APPDATA%\MagicHandy`. Setup does not add
Python executables to the user PATH or register that Python globally. On
redirected or policy-restricted Windows profiles, setup validates and uses uv's
patch-specific interpreter directly when Windows refuses uv's optional
minor-version junction. It then asks that interpreter to create the virtual
environment itself, so `pyvenv.cfg` and the Windows launcher retain the real
patch-specific path instead of referring back to the rejected junction. A retry
also detects and replaces the uv trampoline environment shipped by alpha.5,
even if it still starts on that profile. Faster
Qwen verifies that the NVIDIA driver can enumerate a GPU before dependency
downloads begin.

For Faster Qwen, the command-line step installs only the runtime and model.
Add the reference WAV and its exact transcript later in Settings > Voice; an
empty reference during installation is expected and does not fail setup.

To update an installed module while preserving its choices:

```powershell
.\scripts\update-tts-module.ps1
```

Full provider behavior, reference-audio requirements, and ownership rules are
in [voice-tts-modules.md](voice-tts-modules.md).

## Updating (`update.ps1`)

```powershell
.\update.ps1
```

The updater restores the saved UI language, shows the source-bootstrap state,
and asks only whether guided setup should open after the rebuild. It updates
the core and small app-owned TTS launcher shims without rebuilding or deleting
managed llama.cpp, Parakeet, Python environments, models, or other GUI-owned
assets. It also:

- refuses to update over local source changes and only fast-forwards — `main`
  follows `origin/main`, a live feature branch follows its configured
  upstream, and a merged feature whose remote branch was deleted can safely
  advance from `origin/main` without switching branches or discarding work;
- sends Emergency Stop and terminates only the app process tree owned by this
  checkout before replacing the executable, staging binaries before
  replacement;
- opens the browser only after the rebuilt server owns the configured port and
  answers `/api/state`.

## Models

Settings > Model lists models reported by external llama.cpp/Ollama servers
and MagicHandy's managed GGUF copies. Managed llama.cpp resolves its runner
and selected model from app-owned inventories, never user-entered
executable/model paths. You can import a standalone GGUF, or scan an existing
Ollama models directory and explicitly copy a compatible model — imports show
progress, verify SHA-256, and never modify the Ollama library. Models are
never bundled or downloaded at startup. The tested downloads are listed with a
fit rating for your GPU.

**Test model** (Settings > Chat > Model) sends a short scripted conversation
through the selected model and reports silent reasoning, broken or cut-off
replies, speed, GPU placement, reply length and refusals. It never moves the
device. Known Gemma 4 builds whose chat template makes them reason silently are
fixed automatically; for others, the test offers the fix. **Reply length**
(Short, Balanced, Detailed) is in the same page and can be overridden per
persona.

The managed llama.cpp runtime is pinned by each release. When an update moves
the pin, MagicHandy installs the new runtime at the next start unless
**Settings > General > Updates > Update the llama.cpp runtime automatically** is
off, in which case the notification bell offers the update.

The Windows setup binary, portable ZIP, and first-run setup flow are documented
in [windows-release-packaging.md](windows-release-packaging.md) and
[gui-installer.md](gui-installer.md).

## Build and run by hand

Requires [Go](https://go.dev/dl/) 1.26.12 or newer. Go 1.27 installations require
1.27.5 or newer; earlier patches still contain GO-2026-7049, GO-2026-7051 and
GO-2026-7052.

```powershell
go run ./cmd/magichandy
```

- The app prefers <http://127.0.0.1:49717>. Ordinary local launches automatically
  recover from an occupied or denied port; use the URL opened by the app or
  printed in its console. A second launch with the same data directory opens
  the verified existing instance when `-open-browser` is used.
- `-addr 127.0.0.1:PORT` pins an exact address. `-port-policy fixed` also pins the
  default port. To allow recovery from an explicit local HTTP preference, add
  `-port-policy auto`. Saved custom ports, saved network policies, HTTPS, LAN and
  proxy deployments remain fixed by default. An explicit remote port is fixed
  too; the default adjacent remote port may recover during automatic local
  startup. No system network services or reservations are reset.
- Startup failures name a local report even if the UI cannot open. After a
  successful launch, Settings > Diagnostics > Download diagnostic report includes
  the current startup and retained last failure/recovery in `status.json`.
  Startup files live in the data directory's `startup` folder, with private
  temporary storage used if that folder cannot be written. Startup records
  exclude credentials, addresses, paths and chat. Share the diagnostic report
  or the named failure JSON, never the private `instance.json` identity record.
- For launch integrations, `-running-instance -data-dir PATH` prints verified
  local instance JSON containing the actual URLs and PID, or `null`, without
  starting workers or opening the database. See
  [ADR 0051](decisions/0051-local-startup-recovery.md).
- Opt-in LAN use requires an exact private IP, a matching trusted certificate,
  and a previously created account. Setup and Settings > Access can create the
  first local administrator and enable password protection. Follow
  [HTTPS and accounts](https-and-accounts.md) for the `-tls-cert` / `-tls-key`
  flags, React login, and security boundaries. Wildcard/public/plain-HTTP LAN
  listeners are rejected; account setup alone never enables LAN.
- Your data lives under your OS config directory
  (`MagicHandy/magichandy.db`); pass `-data-dir .\.local-data` to keep it
  somewhere else.
- If SQLite detects physical corruption at startup, MagicHandy preserves the
  exact database and sidecars under the data directory's `recovery` folder,
  starts a fresh schema, and reports that backup path in app status and logs.
  Keep that recovery folder when collecting support evidence.
- The browser UI ships prebuilt, so you don't need Node just to run the app.
  To work on the UI itself (Vite + React + TypeScript, built at build time and
  embedded in the binary), see [`web/`](../web/) and
  [ADR 0009](decisions/0009-react-frontend.md).

## End-of-turn review handoff

Every completed contributor or agent turn ends with a reviewable app, including
docs-only turns:

- Ensure a process representing the current worktree is running. A healthy
  existing process may be reused when app source and embedded assets have not
  changed; otherwise build or run the current tree.
- Leave a browser open at the route and UI state most relevant to the completed
  work. Preserve the user's current route when that is the intended review
  state; do not hand off only a terminal, a blank tab, or an unrelated default
  page.
- Verify `/healthz` before handoff, then include the exact review URL and visible
  state in the final response. Leave both the app process and browser tab
  running after the response.
- Do not stop or replace a user-launched app session without explicit
  permission. If it does not represent the current worktree, start a parallel
  instance with `-addr 127.0.0.1:PORT -data-dir .\.scratch\review-data` on an
  unused port and open that instance instead.
- A review handoff never authorizes device discovery, connection, or motion.
  Keep hardware idle unless the user separately requested a live-device test.

## Validate a change

Before pushing:

```powershell
go fmt ./...
go vet ./...
go test ./...
go test -race ./...          # needs a C compiler; CI also runs it on Linux
$env:CGO_ENABLED = "0"; go build ./cmd/magichandy
npm --prefix web ci
npm --prefix web run typecheck
npm --prefix web run test
npm --prefix web run build
```

The shared standards for contributors — device safety, the pure-Go core,
import boundaries, secret/data hygiene — are in [AGENTS.md](../AGENTS.md).
