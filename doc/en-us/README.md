# Windows-ARM64.apk documentation

**These docs are the authoritative description of the code.** `doc/en-us/` is the source;
`doc/zh-cn/` mirrors it file for file. Plans and open work are not documented here; while the plan
is active it lives only in the repository's `PLAN.md`.

Windows-ARM64.apk runs selected Android APKs as native Windows 11 ARM64 processes. It is a port of
Mac.apk: the DEX → JVM translation and Android Framework run on a native ARM64 OpenJDK 21 JVM
(with a bundled experimental Windows ARM64 Android 13 r84 ART runtime available per app without
Java), and an opt-in restricted ELF loader with Bionic, JNI and graphics bridges runs the app's
`arm64-v8a` libraries. A MyGo front end opens each app in a phone-style pane, a MyGo standalone
window or a runtime standalone window, one runtime process per APK.

| Document | Covers |
|---|---|
| [gui.md](gui.md) | The interface: windows, panes and groups, live resize overlay, sheets, Diagnostics, its files, the runtime ↔ front-end contract, sample data |
| [abi-compatibility.md](abi-compatibility.md) | Which calls between host and guest code go directly, which need a thunk, which are unsupported, with evidence |
| [native-profiles.md](native-profiles.md) | N0, N1 (T07/T08/T09) and N2 (T16) native profiles, admission, ABI limits and refusals |
| [graphics-capabilities.md](graphics-capabilities.md) | ANGLE D3D11/Vulkan, Java/guest GLES 1.1–3.2, guest Vulkan 1.0–1.3, D3D11 multi-layer compositing and Skia Direct3D 12 AGSL/RenderEffect (`T15`) |
| [port-audit.md](port-audit.md) | P0: what in Mac.apk is tied to macOS and how each part is handled on Windows |
| [decisions.md](decisions.md) | Architecture decisions (ADRs) |
| [upstream.md](upstream.md) | Upstream contracts and quirks: Mac.apk, Windows ARM64 ABI, Android NDK, MyGo |
| [third-party.md](third-party.md) | Reused code and dependencies, licenses and obligations |
| [platform-notes.md](platform-notes.md) | What is implemented and verified on each platform, gate status |
| [development.md](development.md) | Environment, commands, the dev loop |
| [ci.md](ci.md) | GitHub Actions ARM64 CI, release packaging and Ed25519 update signing |
| [translation-guide.md](translation-guide.md) | Mirror rules and the glossary |
| [version-history.md](version-history.md) | Releases and the upstream versions they used |
| [functions/INDEX.md](functions/INDEX.md) | Per-package and per-module roles and key declarations |

## Project status

Version `0.2.4` is the current experimental Windows 11 ARM64 release. On the Windows 11 ARM64
machine recorded in [platform-notes.md](platform-notes.md), G0–G3 pass for Java/Kotlin APKs, N0
ELF/ABI, the declared C/Bionic subset, the `hello-jni` Activity matrix (including an independent
CFG-enabled build) and Profile N2 Bionic/NDK engine runtime (`T16`). T14 passes 20 cold/warm
launches, 100 resize/minimize-restore cycles and a full 30-minute continuous endurance run; the
MyGo 1.0 front end implements all 17 `design/` screens wired to `winapk.Runtime` (`--embed`
shared-memory frames and duplex IPC, zero-restart `Reattach`, 150 ms debounced live resize with a
translucent "Resizing…" loading overlay, 6-card Diagnostics with ARM64 VC++ detection and
Ed25519-signed updates); and P8 host services (`NativeOs`, clipboard, DirectWrite CJK fonts,
`/proc`, dynamic DPI), WASAPI `NativeAudio`, and Skia Direct3D 12 AGSL/RenderEffect (`T15`) pass
their contract suites. The bundled ARM64 Android 13 r84 ART runtime (`bin/art/`, `--vm=art`) runs
out of the box without Java in panes, MyGo windows and runtime windows — covering software Views,
N1 JNI and N2 + ANGLE D3D11 (`ArtGuest` 12/12, `TestRealARTRuntimeEmbed`,
`TestRealARTGuestGLESEmbed`) — with ~2.8 s warm startup via the `fw-*.idx` disk cache and native
ARM64 `ArtRasterCanvas` pixel sync (ART still runs AOSP's C++ switch interpreter without
`nterp`/JIT). Bounded GLES (`T10`, `T11`) and Vulkan (`T13` WSI, SPIR-V graphics pipeline,
offscreen `VkImage` readback, guest callbacks and device-loss recovery) pass on Adreno 8cx Gen 3 +
Mesa Dozen (`translated=yes`, ADR-0004/ADR-0005); vendor native ARM64 Vulkan ICDs remain `BLOCKED`
on 8cx Gen 3 (Gate G4), while `VK_LAYER_KHRONOS_validation`, G5 second-device replication and
macOS regression remain `NOT_RUN`. Mac.apk `86d4005`, Go `1.27.5` and MyGo `v1.0.0-beta.11` are
current.

## Upstream versions

Go, MyGo and Mac.apk are not pinned: they always follow their latest version. The table shows the
latest version at the last check (2026-12-11); everything else is locked in `build-lock.json`,
which also records what the last build used of the three.

| Component | Policy | Latest at last check |
|---|---|---|
| Go | latest release | 1.27.5 |
| MyGo | latest tag | v1.0.0-beta.11 (no v1.0.0 release yet) |
| Mac.apk | latest `main`, as the `macapk/` subtree | `86d4005`, merged |
| OpenJDK (ARM64), clang-cl, MSVC, Windows SDK, CMake, Ninja, vcpkg, Vulkan headers | locked in `build-lock.json` | Microsoft OpenJDK 21.0.13; clang-cl 22.1.3; MSVC 14.51; SDK 10.0.26100; CMake 4.3.1; Ninja 1.13.2; vcpkg baseline `afa249f`; Vulkan headers 1.4.363; liblzma 5.8.4; Capstone 5.0.9 |
| Android SDK/NDK, kotlinc, AOSP framework resources | locked in `build-lock.json` | build-tools 36.0.0, android-36; NDK r30 (30.0.16248370); kotlinc 2.4.0; `android-16.0.0_r2` |
| ART (experimental ARM64/x64 runtime) | locked in `build-lock.json` | AOSP `android-13.0.0_r84`, `art-darwin` `763fab2`, SDK 33 `arm64-v8a-33_r02` / `x86_64-33_r02` APEX inputs (fetched/built on demand by `tools/artprep` + `build.ps1 -Component Art`, bundled in `bin/art/`) |
| ANGLE | locked in P5a | `801a1a5`, ARM64 source build and host/guest D3D11 + Vulkan-on-Dozen bounded profiles verified |
| Skia | locked in P8 | JetBrains Skiko `0.150.2` (`skiko-windows-arm64.dll`, ARM64 Ganesh Direct3D 12, `T15` 11/11 PASS, shared by ART `ArtRasterCanvas`); Vulkan loader is Windows' own |
