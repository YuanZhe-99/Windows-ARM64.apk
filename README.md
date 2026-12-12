# Windows-ARM64.apk

**Android apps as native Windows 11 ARM64 processes**

[English documentation](doc/en-us/README.md) · [中文文档](doc/zh-cn/README.md)

Windows-ARM64.apk runs selected Android APKs natively on Windows 11 ARM64 — no Android emulator,
no virtual machine, no WSA or WSL. It is based on [Mac.apk](https://github.com/kksimp/Mac.apk):
by default, an app's Java/Kotlin code is translated from DEX and runs on a native ARM64 OpenJDK 21
JVM with Mac.apk's Android Framework; a bundled experimental Windows ARM64 Android 13 (`r84`) ART
runtime (`--vm=art`) is also included and runs out of the box without Java installed. App
`arm64-v8a` native libraries run under an opt-in restricted ELF loader with Bionic, JNI, ANGLE
GLES and Vulkan WSI bridges. Each APK opens in a phone-style pane inside the main window, in a
MyGo window of its own, or in a standalone runtime window — one native Windows ARM64 process per
APK.

> **Status:** experimental (`v0.2.4`; ARM64 verified on Snapdragon 8cx Gen 3 / Adreno 8cx Gen 3,
> Windows 11 ARM64 build 26300, and GitHub Actions `windows-11-arm`).
> Gates G0–G3 pass for Java/Kotlin APKs, N0/N1 restricted C/Bionic/JNI profiles (including a
> separate CFG-enabled build), Profile N2 Bionic/NDK engine runtime (`T16`), P8 host services,
> WASAPI audio and hardware Direct3D 12 Skia AGSL/RenderEffect (`T15`), plus a 30-minute T14
> stability run. The bundled ARM64 Android 13 r84 ART runtime works out of the box in panes and
> windows (including N1 JNI and N2 + ANGLE D3D11, with ~2.8 s warm startup and native ARM64
> `ArtRasterCanvas`), and live window/pane resizing is debounced and coalesced with a translucent
> loading overlay. Bounded GLES 1.1–3.2 (ANGLE D3D11 and Vulkan/Dozen) and guest Vulkan 1.0–1.3
> (`T13` WSI, SPIR-V graphics pipeline, `VkImage` readback and callbacks) pass on Adreno 8cx Gen 3
> + Mesa Dozen (`translated=yes`, ADR-0004); vendor native ARM64 Vulkan ICDs remain unavailable on
> 8cx Gen 3 (Gate G4 `BLOCKED`; `VK_LAYER_KHRONOS_validation`, Gate G5 second-device replication
> and macOS regression remain `NOT_RUN`). See
> [project status](doc/en-us/README.md#project-status), [PLAN.md](PLAN.md) (in Chinese) and
> [platform notes](doc/en-us/platform-notes.md).

The separate **Windows x64** target supports JVM and experimental interpreter-only ART
for apps without Android native libraries. It uses AMD64 host binaries throughout.
Native AMD64 hardware acceptance is pending. See the [x64 matrix](doc/en-us/development.md).

## Download & Installation

Prebuilt native Windows 11 ARM64 packages are published on
[GitHub Releases](https://github.com/YuanZhe-99/Windows-ARM64.apk/releases):

- **Per-user installer:** `windows-arm64-apk-setup-<version>-arm64.exe` (NSIS installer containing
  the MyGo desktop front end, Release `winapk` runtime, bundled ARM64 ART runtime, private ANGLE,
  Skia Direct3D 12, Android Framework JARs and AOSP platform resources).
- **Portable bundle:** `Windows-ARM64.apk-<version>-arm64.zip` (unzip and run
  `Windows-ARM64.apk.exe`).
- **PowerShell helper:** `install.ps1` and **SHA-256 checksums:** `SHA256SUMS`.
- **Complete corresponding source (AGPL-3.0):** `Windows-ARM64.apk-<version>-arm64-source.zip`.

**Prerequisites:**

- **Windows 11 ARM64** for the ARM64 packages and the
  **ARM64 Microsoft Visual C++ Redistributable** (Diagnostics and the home banner guide you if it
  is missing).
- **Java runtime (for the default JVM backend):** an ARM64 OpenJDK 21 with `java.desktop`. If none
  is found, Windows-ARM64.apk offers to download and verify its own private Microsoft Build of
  OpenJDK 21 inside `%LOCALAPPDATA%\Windows-ARM64.apk\Runtime` without touching system Java,
  `PATH` or environment variables. Switching an app to the bundled **ART (experimental)** runtime
  requires no Java installation.
- **Signing & updates:** binaries are not Authenticode code-signed, so Windows SmartScreen warns
  on first run; verify downloads against `SHA256SUMS`. Installed NSIS copies check for and apply
  Ed25519-signed updates only when you ask in **Settings → About → Updates** (never silently in
  the background).

## Compatibility & Default Switches

| Capability | Default | Status on Windows 11 ARM64 |
|---|---|---|
| Pure Java / Kotlin APKs on ARM64 JVM (Activities, resources, Canvas Views, input, SQLite, local storage) | Enabled (`--vm=jvm --native=off`) | `PASS` (G1 / Layer A) |
| Bundled Android 13 r84 ART runtime (`--vm=art`: software Views, N1 JNI, N2 + ANGLE D3D11 in panes and windows) | Off per app (choose in App Details › Advanced or Settings › Runtime; runs without Java) | `PASS` for verified fixtures (`ArtGuest` 12/12, `TestRealARTRuntimeEmbed`, `TestRealARTGuestGLESEmbed`); warm boot ~2.8 s via `fw-*.idx` disk cache & native ARM64 `ArtRasterCanvas`; runs AOSP C++ switch interpreter (`-Xint`, no JIT/`nterp`) |
| MyGo 1.0 desktop front end (phone-style pane, split groups, standalone & runtime windows, zero-restart `Reattach`, debounced live resize + loading overlay, 6-card Diagnostics, private OpenJDK 21 installer & VC++ check) | Enabled (`Windows-ARM64.apk.exe`) | `PASS` (all 17 `design/` screens, live `--embed` RGBA8 surface & duplex IPC, 471 bilingual strings) |
| `arm64-v8a` guest native libraries (`N0` leaf, `N1` restricted C/Bionic/JNI, `N2` Bionic/NDK engine runtime `T16`) | Off (`--native=restricted --profile=N0\|N1\|N2` required) | `PASS` for declared NDK API-30 profiles (G2 / G3 / Layer B, including CFG build and Flutter Impeller rendering); arbitrary C++ unwinding, ELF `PT_TLS` and inline syscalls refused |
| OpenGL ES 1.1–3.2 / EGL 1.5 via private ARM64 ANGLE (`--graphics=off\|auto\|vulkan\|d3d11`) | CLI `off`; GUI `auto` (hardware-aware per ADR-0005: native vendor Vulkan ICD first, hardware D3D11 GLES 3.0 on translated-Vulkan hosts like Dozen; explicit `vulkan`/`d3d11` never fall back) | Java `GLSurfaceView`/`EGL14` (`T10`) and guest GLES (`T11`, multi-threaded `share_context`, `EGLImageKHR`) `PASS` on hardware D3D11 and Vulkan/Dozen |
| Guest Android Vulkan 1.0–1.3 (`libvulkan.so`, `--graphics=vulkan`) | Off unless `--native=restricted --profile=N2 --graphics=vulkan` (or manifest-required under `auto`) | Bounded `T13` WSI, transfer buffer, SPIR-V graphics pipeline, `VkImage` readback & CFG-exempt callbacks `PASS` on Dozen (`translated=yes`); vendor native ARM64 Vulkan ICD `BLOCKED` on 8cx Gen 3 (Gate G4) |
| Host services, audio & Skia D3D12 (`NativeOs`, clipboard, DirectWrite CJK fonts, `/proc`, WASAPI `NativeAudio`, AGSL / `RenderEffect`) | Enabled on Windows host | `PASS` (`HostServices`, 43-method WASAPI `Audio`, `Agsl` `T15` hardware Direct3D 12 Skiko `0.150.2` + DXGI NT shared-handle compositing) |
| `winapk doctor --json` & `winapk inspect <apk> --json` | Static / non-executing | `PASS` (host/JVM/GPU/Vulkan/ANGLE/ART inventory, VC++ check, static ARSC label/icon, permissions, ELF `DT_NEEDED` profile & verdict) |

ARM32 and x86 app code, Google Play Services, DRM, WebView and arbitrary unscreened native binaries
are unsupported and fail with explicit error categories (`GUEST_NATIVE_DISABLED`,
`GUEST_ABI_UNSUPPORTED`, `GRAPHICS_CAPABILITY_MISSING`, `APK_UNSUPPORTED`, `DEPENDENCY_MISSING`).
Process isolation is for fault handling and is never presented as a security sandbox.

## Architecture

- **The runtime (`bin/winapk.exe`, `bin/winapk-bridge.dll`)** — one native Windows ARM64 process
  per APK: Mac.apk's DEX translator and Android Framework on an ARM64 OpenJDK 21 JVM (`--vm=jvm`)
  or the bundled Windows ARM64 Android 13 r84 ART runtime (`bin/art/`, `--vm=art`), a Win32 host
  backend with a Direct3D 11 multi-layer hardware compositor (`WinApkCompositor`), WASAPI audio,
  Direct3D 12 Skia (`bin/skia/`), private ARM64 ANGLE (`bin/angle/`), AOSP platform resources
  (`bin/tools/framework-res.apk`), Android-ABI guest helpers (`bin/guest/`), and restricted guest
  ELF, Bionic, JNI, EGL/GLES and Vulkan WSI bridges.
- **The front end (`Windows-ARM64.apk.exe`)** — a native ARM64 Go +
  [MyGo](https://github.com/egoist/mygo) 1.0 desktop application that inspects, launches and hosts
  apps in a phone-style pane, a MyGo window of its own (over `--embed` shared-memory RGBA8 frames
  and duplex pipe IPC, without cross-process `HWND` parenting), or a standalone runtime Win32
  window.

## Building & Packaging from Source

Requirements, build steps, test suites, ART on-demand build (`tools/artprep` +
`build.ps1 -Component Art`), NSIS staging (`stage-app-resources.ps1`) and local bundle packaging
(`scripts/windows/package.ps1`): [doc/en-us/development.md](doc/en-us/development.md) ·
[doc/zh-cn/development.md](doc/zh-cn/development.md).

## Documentation

- [English documentation](doc/en-us/README.md) · [中文文档](doc/zh-cn/README.md)

## Acknowledgements

- **[Mac.apk](https://github.com/kksimp/Mac.apk)** — for the DEX translation, the Android Framework
  and the native bridges this port builds on.
- **[MyGo](https://github.com/egoist/mygo)** — for its cross-platform desktop application framework.

## Open Source Licenses

Windows-ARM64.apk is licensed under [AGPL-3.0](LICENSE). Third-party components and their licenses
are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and
[doc/en-us/third-party.md](doc/en-us/third-party.md). "Mac.apk" and the Mac.apk logo identify the
official Mac.apk project; Windows-ARM64.apk is an independent port, not affiliated with or endorsed
by it. Android is a trademark of Google LLC.
