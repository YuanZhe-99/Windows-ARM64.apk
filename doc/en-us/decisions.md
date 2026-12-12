# Decisions

Architecture decisions the plan asks to record (`PLAN.md` §1.9, §4.1, §11.1), newest last. Each
says what was decided, why, and what would reopen it.

## ADR-0001: host toolchain, JDK, process structure and JNI direction

2026-11-03, P0. Status: accepted.

**Toolchain.** The Windows host builds natively on ARM64 with Visual Studio 2026's own tools:
clang-cl 22.1.3 targeting `aarch64-pc-windows-msvc`, MSVC 14.51's linker and libraries, the
Windows SDK 10.0.26100, CMake 4.3.1 and Ninja 1.13.2. Third-party C/C++ code comes from Visual
Studio's built-in vcpkg in manifest mode at a locked baseline
(`macapk/runtime/platform/windows/vcpkg.json`). Output is ARM64 PE only; `windows.cmake` refuses
other targets and the build checks every PE it makes. Upstream's `runtime/CMakeLists.txt` gains one
`if(WIN32)` branch that includes `platform/windows/windows.cmake` and returns before the macOS
project, so the macOS build reads exactly what it read before. Why: everything is already on the
build machine and native; clang-cl matches the plan (§4.1) and the upstream tree's clang dialect.

**JDK.** Microsoft Build of OpenJDK 21 for ARM64 (21.0.13), installed with winget for development.
The Java side compiles with it unchanged, and T01 shows its `jvm.dll` (ARM64) embeds in a native
host with upstream's module options, JNI calls both ways, Java2D and fonts. JDK 21 is upstream's
default; the same distribution is the default of the private runtime the interface offers to
install (`PLAN.md` §2.4). Reopen if a later phase finds an incompatibility (the plan names JDK 25
as upstream's optional move).

**Process structure.** `winapk.exe` is one native ARM64 program: `doctor` and `inspect` are short
runs; `run` (P1) is one runtime process per APK, which the front end starts and talks to through
the contract of `internal/winapk`. The JVM is loaded from a folder chosen at run time
(`LoadLibraryEx` of `bin\server\jvm.dll`, never linked against `jvm.lib`), so Windows-ARM64.apk's
own runtime, a folder the person chooses or a development JDK serve alike; an emulated JVM is
refused.

**JNI direction.** Host natives are registered explicitly (`RegisterNatives`), as the T01 probe
does: on Windows the JVM looks up `Java_*` names only in libraries loaded through
`System.loadLibrary`, never in the program that embeds it. P1 puts the host natives in one host
bridge DLL with a registration table (the plan's default, §4.1), so an app's runtime and test JVMs
started by `java.exe` reach the same natives. Guest `.so` files never go through `LoadLibrary`:
they go to the guest loader and a per-ClassLoader guest library registry (§4.1, P2–P4).

**Consequences found in P0.** This PC's Vulkan is Mesa Dozen on Direct3D 12, not a vendor
driver. Nothing in P0–P4 depends on it. Before P5/P6 the project needs either a PC with a vendor
Vulkan driver for the graphics gates, or a recorded decision to measure guest Vulkan on Dozen and
report it as such (never as native Vulkan).

## ADR-0002: NativeCocoa as the transitional host window interface

2026-11-03, P1. Status: adopted.

**Decision.** On Windows the Java side keeps calling `com.macapk.loader.NativeCocoa`; the same
Java declarations are bound with `RegisterNatives` to Win32 code in `winapk-bridge.dll`
(`window.cpp`). `PLAN.md` §8.2 allows an equivalent adapter and asks that a kept `NativeCocoa`
name be called transitional: it is, and a platform-neutral `HostWindow` interface (§4.3) replaces
it when a second caller or a second window back end needs one. Natives without a Windows
implementation stay unbound and fail with `UnsatisfiedLinkError` where they are called.

**Why.** The Framework calls `NativeCocoa` from 26 files; renaming or wrapping those calls would
be a broad upstream change with no behaviour gained, against `AGENTS.md`'s rule to keep upstream
changes small. Binding at the JNI layer leaves upstream's Java untouched.

**Threads and frames.** The JVM's main thread calls `init` and `runLoop` and becomes the UI
thread that owns every window; calls from other threads that create or change windows are posted
to it and wait: every 2 s of waiting logs `UI_THREAD_BLOCKED`, and once `runLoop` runs, a call it
has not started within 10 s is abandoned with `UI_CALL_TIMEOUT`, so a JNI caller holding a lock
the UI thread waits for cannot hang the app (before `runLoop` starts the wait has no limit; after
it ends calls fail at once). A minimised window draws at 2 Hz, upstream's hidden-window
throttle, and restoring it calls `ActivityHost.macapkTaskToFront`, upstream's unhide hook. Each window has a 16 ms frame timer on the
UI thread that calls the renderer's `macapkSurfaceChanged` when the size changed and then
`macapkDrawFrame`, as the macOS display link does; `presentBitmap` copies the ARGB frame under a
lock and invalidates, and `WM_PAINT` draws it as a 32-bit top-down DIB (ARGB ints are BGRA bytes,
so there is no conversion; alpha is not composited). Input calls `TouchDispatcher` on the UI
thread.

**Units.** A point is a Windows DIP (1/96 inch) and a dp: `winapk run` starts the runtime with
density = 160 × the system DPI scale, so the app's pixels are the window's pixels.

**Revisit** when the pane hand-off (the interface showing the app inside its own window) or GLES
surfaces need more than one presentation target, or when frame pacing should follow the display
(DWM) rather than a timer.

## ADR-0003: build identity and the converter process on Windows

2026-11-04, P1. Status: adopted.

**Decision.** `winapk run` keys an app's converted code (`classes.jar` and its stamp) by the
APK's SHA-256 and the whole SHA-256 of the converter jar (`macapk-loader.jar`) and the framework
jar (`android-framework.jar`), and exports `MACAPK_BUILD_JAVA_ID`, 16 hex digits of a digest of
those two, as upstream's `main.cpp` exports it from `build-id.txt`: it keys the app's own
dynamic-DEX cache (`dalvik.system.MacApkDexConverter`). The DEX converter runs in a child
`winapk dex` process that creates its JVM with the Invocation API and passes the paths as UTF-16
strings, not in a child `java.exe`; `winapk.exe` declares the UTF-8 active code page in its
manifest.

**Why.** Upstream's `build_ids.py` narrows `JAVA_ID` to the converter's own bytecode and the
framework's class shapes, so a framework method-body change keeps every converted app; porting it
needs Python or a second implementation of its digest. The whole-jar basis (upstream's former
`JAVA_ID`, now its diagnostic `JARS_ID`) is never stale; it only re-converts more often. A
`java.exe` child gets its arguments in the ANSI code page, and HotSpot reads JVM option strings
in it too: a path with characters outside the PC's legacy code page (Korean on a Chinese system)
broke both. With the UTF-8 active code page the option strings carry any path.

**Revisit** when re-converting after framework-only changes costs enough to matter (then port the
narrowed digest), or when the private runtime of P7 changes how the converter is started.

## ADR-0004: explicitly labelled Dozen Vulkan experiments

2026-11-17, P5/P6. Status: accepted by the user after G3.

**Decision.** Use this machine's existing ARM64 Mesa Dozen Vulkan→Direct3D 12 implementation
for graphics experiments. Report it as a translated Vulkan path, never as validation on a
GPU-vendor Vulkan ICD. Do not install/copy a driver or change system ICD selection. Hardware
and software devices remain distinct; a software result does not prove the Adreno GPU path.

**Scope.** ANGLE/Vulkan, ANGLE/D3D11 and guest Vulkan results remain independent. An explicit
Vulkan choice cannot silently become D3D11. Every graphics gate still requires its actual
rendering/readback, lifetime and error contracts; approval of the driver path is not G4 passing,
Khronos conformance or permission to advertise an unimplemented extension. ANGLE and guest
Vulkan keep separate device/resource ownership.

**Revisit** when vendor ARM64 Vulkan hardware is available, a required Dozen capability is
missing, or an unexplained driver/bridge failure appears. Retain Java/G3 independently and
report the affected graphics path as blocked rather than substituting another backend.

## ADR-0005: hardware-aware `--graphics=auto` and D3D11/DXGI multi-layer GPU compositing

2026-11-18, GPU-P1..GPU-P6. Status: accepted by the user.

**Decision.**
1. **Shipping ANGLE:** Every Windows 11 ARM64 build, portable bundle and per-user NSIS installer
   ships private native ARM64 ANGLE (`bin\angle\libEGL.dll`, `libGLESv2.dll`, plus
   `d3dcompiler_47.dll` for runtime HLSL compilation) with both the Direct3D 11 and Vulkan backends
   compiled in, backed by an atomic on-disk `EGL_ANDROID_blob_cache`.
2. **Backend selection (`--graphics`):** Explicit `d3d11` and `vulkan` bind only that hardware
   backend and never switch silently on failure. `auto` is hardware-aware: when a native GPU-vendor
   ARM64 Vulkan ICD is present (`vulkanTranslated == false`), `auto` prefers `vulkan` and falls back
   to `d3d11`; when Vulkan is provided only through a translation layer (`vulkanTranslated == true`,
   such as Mesa Dozen on Direct3D 12), `auto` prefers native hardware `d3d11` (GLES 3.0 directly on
   the vendor driver, avoiding GLES→Vulkan→D3D12 double translation and SM 6.2 compute limits).
   Likewise, `libvulkan.so` under `auto` follows upstream's manifest requirement policy on
   translated-Vulkan hosts so dual-backend engines (such as Flutter and `libmpv`) select native
   D3D11 GLES 3.0 unless `--graphics=vulkan` or `android.hardware.vulkan.*` is requested.
3. **Multi-layer presentation and `--embed` transport:** Reopening ADR-0002's single-target revisit
   trigger, each Activity window composites multiple layers in SurfaceFlinger Z-order on a host
   Direct3D 11 / DXGI device (`[below-window SurfaceViews] → [ViewCanvasDriver UI with preserved
   premultiplied alpha cutouts and TextureView textures] → [zOrderOnTop SurfaceViews]`). Standalone
   windows present via a DXGI flip-model swapchain; `--embed` panes read back the composited frame
   through a 3-slot asynchronous `D3D11_USAGE_STAGING` ring into the existing
   `Local\winapk-frame-<token>` shared-memory protocol, eliminating hidden-HWND `PrintWindow`
   black frames and synchronous `glReadPixels` stalls while preserving zero-restart `Reattach`.

**Why.** Real Android GPU apps place `SurfaceView` and `TextureView` instances inside a `ViewGroup`
alongside Java UI, create shared `EGLContext`s across render and IO threads, and run inside
`--embed` panes where the runtime `HWND` is never shown. Synchronous UI-thread GL forwarding,
opaque `presentBitmap` overwrites, and `PrintWindow` on hidden swapchains broke real apps even when
isolated single-surface fixtures passed.

**Revisit** if MyGo exposes cross-process DXGI shared `HANDLE` composition directly in `ui`, in
which case `--embed` can hand over the composited `IDXGIResource1` handle with zero CPU staging
without changing any guest or Java rendering layer above `WinApkCompositor`.

## ADR-0006: bundled ARM64 Android 13 r84 ART runtime (`--vm=art`) alongside JVM

2026-12-11, `v0.2.1`–`v0.2.3`. Status: adopted.

**Decision.**
1. **Dual managed backends:** Keep the ARM64 OpenJDK 21 JVM (`--vm=jvm`) as the default backend
   so the Java MVP path always ships independently, and bundle a native Windows ARM64 Android 13
   (`r84`) ART runtime (`--vm=art`) under `bin/art/` (5 ARM64 DLLs, D8-converted `framework.jar`,
   and 13 verified SDK 33 APEX boot JARs and ICU/tzdata files, sharing `bin/skia/skiko-windows-arm64.dll`).
   ART runs out of the box without Java installed and is selectable per app (or as the default for
   new apps in Settings › Runtime).
2. **On-demand verified build without committing AOSP sources:** `tools/artprep` (pure Go, no WSL,
   Python or `debugfs`) downloads and SHA-256-verifies the locked public AOSP `r84` archives,
   `art-darwin` (`763fab2`) high-heap patches, and Google SDK 33 `arm64-v8a` ext4/APEX boot inputs
   into git-ignored `build/windows-arm64/deps/art/`. `build.ps1 -Component Art` (included in `-Component All`
   and `windows-11-arm` CI) runs all 23 host CTests and the E0 moving-GC probe before staging `bin/art/`.
3. **Interpreter-only execution preserving host ABI invariants:** ART runs AOSP's C++ switch
   interpreter (`-Xint -Xusejit:false`) with SemiSpace moving GC (`-Xgc:SS`, tuned heap headroom
   `-Xms192m -Xmx768m -XX:HeapMinFree=32m -XX:HeapMaxFree=128m`), no boot image, and no read barrier,
   keeping Windows `x18` (TEB) and `TPIDR_EL0` untouched and avoiding runtime RWX code generation.
4. **Shared host/guest integration and performance caching:** ART reuses the existing Win32 bridge,
   `--embed` shared-memory/pipe IPC (with `EmbedCmdKind::Resize` coalescing and 150 ms GUI drag
   debouncing + loading overlay), N1/N2 guest ELF/JNI loader and ANGLE D3D11 compositor (explicit
   Vulkan under ART fails fast before startup). Startup and View rendering are accelerated by an
   atomic disk cache for the config-independent Framework reference table (`fw-<idHash>.idx`)
   alongside configuration-sliced `fw-*.fv` views and native ARM64 C++ clipped-rect pixel sync in
   `ArtRasterCanvas` (`RegisterArtRaster`).

**Why.** Some Android APKs rely on Android-specific `libcore`, Conscrypt or DEX semantics that
differ from HotSpot on desktop OpenJDK, and users without Java installed benefit from a built-in
Android runtime. Building ART strictly from verified public sources via `tools/artprep` keeps the
Git repository clean and auditable while shipping a complete ARM64 release.

**Revisit** when heavy interpreted Java/Kotlin workloads justify porting ARM64 `nterp` or ART JIT —
a separate future runtime milestone that must provide the quick-code ABI, Windows `.pdata`/`.xdata`
SEH unwind metadata and W^X/CFG code-cache integration without ever touching `x18` or `TPIDR_EL0`.

## ADR-0007: native Windows x64 host and optional A64 user-mode translation

2026-12-11. Accepted architecture; implementation gates are independent (`PLAN.md` §22).

**Decision.** Extend ADR-0001 with a separate AMD64 package. Each package contains only its own
host ISA, including the JVM, interpreter-only ART, bridge, ANGLE, Skia and audio. One APK runs in
one process. No Android kernel, system image, VM, WSL, WSA or ARM64EC. Only Android A64 machine
code may be translated. The existing ARM64 package and its release gates remain independent.

| Host | Guest ABI | Execution | Boundary |
|---|---|---|---|
| arm64 | arm64-v8a | native | Only the proven ADR-0001 signatures |
| x64 | x86_64 | native | SysV AMD64 ↔ Microsoft x64 thunks |
| x64 | arm64-v8a | translated | Explicit opt-in only; AAPCS64 ↔ typed HLE |

Guest execution defaults off. With restricted execution, prefer the host ISA; never switch ISA
on failure or mix libraries within a namespace. N0/N1/N2 govern admission independently. The
shared loader owns screening, mapping and relocation. The execution backend mediates entries,
imports and callbacks; a `GuestAddress` is never a `HostFunction`. Shared data can stay in place
under explicit range, permission, layout and lifetime checks. Guest code is host NX in translation.
Bridges retain object ownership, permissions and error handling. No exceptions cross domains.

**Why.** An x64 JVM must work without guest execution or ART. A separate JIT probe can test
Dynarmic without making it a product dependency. Start with checked memory, no persistent code
or AOT. Stop the JIT before dispatching HLE, save each activation, and resume without recursive
`Run`. Threads own their stacks, simulated TLS and CPU state and share an exclusive monitor.
Never repurpose host TLS, intercept unrelated faults, relax CFG/DEP or keep RWX memory.

**Revisit** before enabling fastmem or shipping an engine, or if licensing, atomics, cache
invalidation, unwind or HotSpot coexistence cannot be demonstrated. Digitalis/Berberis is a
design reference. GPL-2.0-only engines and proprietary Android translators are excluded.
