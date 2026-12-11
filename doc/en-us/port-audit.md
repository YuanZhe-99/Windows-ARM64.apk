# Port audit

What in Mac.apk is tied to macOS, how each part is handled on Windows ARM64, and in which phase.
Audited at Mac.apk `ff2afbf` (2026-11-03), re-checked at `3f35611` (2026-11-16), `154f64e` (2026-11-19), `93c0351` (2026-11-27) and `86d4005` (2026-12-10; only `signatures/cla.json` changed, so the searches find what they found at `93c0351`), merged as the `macapk/` subtree, on Windows 11 ARM64
(build 26300). Re-run the searches below after every Mac.apk merge and update the tables.

## Method

- Read: `BUILDING.md`, `runtime/CMakeLists.txt`, `runtime/translator/CMakeLists.txt`,
  `runtime/scripts/build.sh`, `scripts/build_framework_res.sh`, `debug/build_java_only.sh`, the JVM options of `runtime/src/jvm_loader.cpp`, the native method
  declarations of `runtime/java`, and the file list and includes of `runtime/src` and
  `runtime/translator/src`.
- Searched `macapk/` for the couplings `PLAN.md` §7 names (counts below).
- Built: the whole Java side with the Windows ARM64 JDK (`scripts/windows/build.ps1 -Component
  Java`); a Windows host with an embedded JVM (`-Component Host`, fixture T01).
- P1: the AOSP framework resources (built with the SDK's `aapt2`) and the Java path of a pure-Java
  APK (below).
- P2: `runtime/translator/include/macapk/elf64_reader.h`, `elf_reader.h`, `elf64_reader.cpp` and the
  new `guest_rwx.h` and `guest_jit_pages.h` read for the guest loader (below).

## Areas

| Area | Upstream paths | Size | macOS coupling | Windows handling | Phase |
|---|---|---|---|---|---|
| Android framework | `runtime/java/android`, `androidx`, `dalvik`, `javax`, `libcore`, `org` | 3,017 Java files, 593k lines (with the rest of `runtime/java`) | 26 files call `NativeCocoa`; font and storage code names macOS paths | reused as is; calls move to platform-neutral host interfaces | P1 |
| DEX converter | `runtime/java/com/macapk/dex` | in the above | `AndroidSdk.java` looks for the SDK in macOS and Linux places | reused; the SDK lookup gains Windows places | P1 |
| Boot and loader | `runtime/java/com/macapk/loader` (`Boot.java`, `NativeCocoa.java`, …) | 57 natives in `NativeCocoa` | windows, surfaces, input, host services through Cocoa JNI; macOS paths | a host start-up service and `HostWindow`/`HostEventLoop`/`HostFramePresenter` (`PLAN.md` §4.3) | P1 |
| JNI host | `runtime/src/*.cpp` | 19 files, 22k lines | `dlfcn`, `mach`, `sys/*` (see below) | per file: POSIX calls get Windows equivalents behind platform interfaces | P1–P4 |
| macOS host services | `runtime/src/*.mm` | 26 files, 32k lines (`cocoa_bridge.mm` 14k) | Objective-C++, AppKit, AVFoundation, Metal, VideoToolbox | never built on Windows; replaced only where a phase needs the service | P1, P8 |
| Guest native | `runtime/translator` | 34 files, 152k lines (`bionic_shim.cpp` 69k, `arm64_native.cpp` 16k) | Mach memory, `x18`/`TPIDR_EL0` patching, Mach-O wrapping, Darwin signals | the ELF record layouts are reused; the N0–N2 loader maps from program headers; memory, execution, TLS, Bionic, JNI and NDK platform libraries are rebuilt per profile (`PLAN.md` §5) | done (P2–P4, N2) |
| Graphics | `runtime/src/angle_glue.cpp`, `gles_bridge.cpp`, `egl14/gles*_bridges.inc`, `translator/src/bionic_shim_vulkan.cpp` | 6k lines | ANGLE on Metal, MoltenVK | private ARM64 ANGLE (D3D11 and Vulkan), D3D11 multi-layer `WinApkCompositor`, and guest Vulkan 1.0–1.3 to the Windows loader | P5, P6 (bounded PASS on D3D11 + Dozen; vendor Vulkan ICD `BLOCKED`) |
| Skia | `thirdparty/skia-prebuilt`, `skia_metal_bridge.mm` | prebuilt `.dylib` | Metal | done: Windows ARM64 JetBrains Skiko `0.150.2` Direct3D 12 Ganesh bridge (`NativeSkiaD3D12`, `T15`) and shared ART `ArtRasterCanvas` backing | done (P8) |
| Build | `runtime/CMakeLists.txt`, `runtime/scripts/build.sh`, `scripts/*.sh` | 835-line build script | OBJCXX, Homebrew, `codesign`, entitlements, `.dylib` staging, `python3` | `scripts/windows/*.ps1` (all components including `Art` via `tools/artprep`); `CMakeLists.txt` branches to `platform/windows/windows.cmake` | done |
| Translator build | `runtime/translator/CMakeLists.txt` | 2 targets | `macapk-translator` turns an ELF `.so` into a Mach-O `.dylib`; `libmacapk-bionic-shim.dylib` links capstone, zlib, libpng, ANGLE and the Security and CoreFoundation frameworks | not built on Windows: the guest loader of P2 maps ELF itself (no Mach-O or PE wrapping); the loader's screen uses Capstone 5.0.9 from vcpkg | P2 |
| Framework resources | `scripts/build_framework_res.sh` | one-time | needs `aapt2` (SDK build-tools or apktool's macOS binary) and a ~20 MB AOSP source tarball; makes a ~48 MB `framework-res-api36.apk`, never committed | done: the same recipe in `build.ps1 -Component FrameworkRes` with the SDK's `aapt2` (build-tools 36.0.0); `resources.arsc` stays stored rather than re-deflated, so the package is 66 MB | P1 |
| Launcher | `launcher/*.swift` | 8 files | SwiftUI app bundle | replaced by the MyGo front end | done (front end) |
| Prebuilts | `thirdparty/angle-prebuilt`, `skia-prebuilt`, MoltenVK | macOS binaries | macOS only | never shipped on Windows | — |

## Coupling counts

Lines matching each pattern (`grep -c`, summed), at `3f35611`.

| Pattern | `runtime/src` | `runtime/translator` | `runtime/java` | `launcher` | `scripts` |
|---|---|---|---|---|---|
| `Cocoa` | 581 | 33 | 275 | 4 | 0 |
| `AppKit` | 161 | 7 | 141 | 14 | 3 |
| `Metal` | 264 | 77 | 124 | 1 | 38 |
| Mach (`mach_`, `<mach/`, Mach-O) | 132 | 234 | 18 | 3 | 21 |
| `dyld` | 34 | 133 | 4 | 4 | 5 |
| `.dylib` | 22 | 140 | 63 | 21 | 158 |
| `/opt/homebrew` | 2 | 16 | 3 | 1 | 32 |
| `/Library` | 22 | 11 | 35 | 37 | 16 |
| `mmap` | 9 | 226 | 29 | 0 | 1 |
| `pthread_` | 42 | 963 | 2 | 0 | 0 |
| `sigaction` | 1 | 218 | 0 | 0 | 0 |
| `x18` | 6 | 643 | 25 | 9 | 22 |
| `TPIDR_EL0` | 0 | 83 | 0 | 1 | 1 |
| `svc` | 0 | 149 | 128 | 1 | 0 |

The guest-native code carries almost all register, signal, thread and memory coupling; the Java
side's coupling is mostly `NativeCocoa` calls and host paths.

## JNI surface

| What | Count | Handling |
|---|---|---|
| `native` declarations in `runtime/java` | 1,073 in 54 files; GLES/EGL 667, `NativeCocoa` 57, `NativeAudio` 43, `NativeMedia` 38, `CameraBridge` 30, `NativeSqlite` 26 | registered per phase; a native without a Windows implementation fails with a stable error, never returns a stand-in |
| `Java_*` exports in `runtime/src` | 155 | registered explicitly on Windows (`RegisterNatives`): the JVM finds `Java_*` names only in libraries loaded with `System.loadLibrary` |
| `RegisterNatives` calls in `runtime/src` | 66 | kept |
| `System.loadLibrary`/`System.load` in `runtime/java` | 42 | each reviewed in P1; guest `.so` loading goes to the guest loader, never `LoadLibrary` |

## Java side on Windows

`build.ps1 -Component Java` repeats the Java steps of `runtime/scripts/build.sh`: one `javac
--release 21` pass, `android-framework.jar` (everything but `com/macapk`) with the bundled fonts,
`macapk-loader.jar` (`com/macapk` with the resolver's `META-INF/services`), the `java_base_patch`
and `jdk_unsupported_patch` modules, `net_spi` and `bcprov`; since `8b45e48`, Android's `org.apache.http.legacy`
(upstream's converted jar) on the classpath and unpacked into `android-framework.jar`, never over a
compiled class.

| Check | Result |
|---|---|
| The Java side compiles unchanged with Microsoft OpenJDK 21.0.13 ARM64 | PASS at `3f35611`: javac's limit of 100 warnings (internal `Unsafe` API and deprecations), no error |
| `android-framework.jar` | 14,979 KB, 6,415 entries |
| `macapk-loader.jar` | 1,556 KB, 530 entries |
| Patch modules load on the JVM (`--patch-module java.base=… --patch-module jdk.unsupported=…`) | PASS (T01) |
| `build-id.txt` (upstream's DEX-cache identity, `build_ids.py`) | NOT_RUN: needs Python; re-expressed in P1 with the runtime that reads it |
| `pairip-refs` | absent in the public repository (as upstream says); not staged |

## JVM options

Upstream's `jvm_loader.cpp` options, and their state on the Windows JVM.

| Option | Windows |
|---|---|
| `--enable-native-access=ALL-UNNAMED`, the `--add-opens` of `java.io`, `java.util`, `java.lang`, `jdk.internal.loader`, the `--add-exports` of `sun.net.www.protocol.http(s)` | accepted by `JNI_CreateJavaVM` with unknown options refused (T01) |
| `-Xrs`, `-Xss16m` | accepted (T01) |
| `-XX:+UseSerialGC`, heap sizing, `-Djava.net.preferIPv4Stack`, verification flags, AOT cache | standard HotSpot options; checked when P1 starts an app with them |
| `--patch-module` for `java.base` and `jdk.unsupported` | accepted (T01, with `java.exe`) |

## Host sources

`runtime/src/*.cpp` by platform dependency.

| File | Lines | POSIX/Apple includes | Windows handling |
|---|---|---|---|
| `main.cpp` | 3,938 | `dlfcn`, `mach`, `sys/sysctl`, `sys/wait`, `unistd` | replaced by the Windows host entry (`winapk run`, P1); its steps re-expressed |
| `native_methods.cpp` | 4,525 | `dlfcn`, `mach_time`, `sys/proc`, `sys/sysctl` | ported per method behind `HostClock`, `HostFilesystem` |
| `apk_unpacker.cpp` | 4,520 | `dlfcn`, `sys/attr`, `sys/qos`, `sys/wait` | APK parsing reused; file and process calls replaced (P1) |
| `window_policy.cpp`, `window_traits.cpp` | 3,017 | `sys/stat` | reused for window rules; presentation goes to `HostWindow` |
| `jvm_loader.cpp` | 818 | `dlfcn`, `mach`, `sys/mman` | the Windows loader already exists in `platform/windows` (`LoadLibraryEx` of `jvm.dll`) |
| `native_sqlite.cpp` | 783 | CoreFoundation | built into `winapk-bridge.dll` against vcpkg's SQLite (P1); a `_WIN32` branch replaces its CoreFoundation case mapping and collation with Win32 NLS |
| `native_os.cpp`, `icu_host_bridge.cpp`, `native_linker.cpp`, `jit_wx_guard.cpp` | 1,291 | `dlfcn`, `pthread`, `sys/statvfs` | per capability; `jit_wx_guard` follows the W^X rule (`AGENTS.md`) |
| `angle_glue.cpp`, `gles_bridge.cpp` and the `.inc` bridges | 5,963 | `pthread` | P5 |
| `apk_native_exec.cpp`, `app_process_group.cpp`, `app_native_stub.cpp`, `host_fonts.cpp` | 650 | `signal` | P1/P2 |

## Java path on Windows (P1)

What a pure-Java APK needs from the host, as `winapk run` provides it (G1, [platform-notes.md](platform-notes.md)).

| Upstream piece | Windows |
|---|---|
| `main.cpp`'s start-up (install, unpack, DEX conversion, JVM options, natives, `Boot.run`) | re-expressed in `run.cpp`: the APK is read natively (`apk.cpp`: ZIP, ZIP64, inflate, binary manifest, entry-name screening), DEX is converted by com.macapk.dex in a child process as upstream does, but a `winapk dex` whose JVM gets its arguments as UTF-16 strings rather than a `java.exe` (ADR-0003), cached by the APK, converter and framework hashes, then the JVM is created in-process with upstream's options minus the macOS-only ones (hosts-file path, AOT cache); `winapk.exe` has the UTF-8 active code page, so option strings carry Unicode paths |
| `build-id.txt` and `MACAPK_BUILD_JAVA_ID` (`build_ids.py`, read by `main.cpp`) | `winapk run` exports `MACAPK_BUILD_JAVA_ID` from both jars' whole digests, so the app's own dynamic-DEX cache persists and is invalidated by any converter or framework change (ADR-0003); `MACAPK_BUILD_NATIVE_ID` waits for the guest loader (P2–P4) |
| `NativeLog` (4 of 5 natives) | `print`, `nativeBoostCurrentThreadQos` (thread priority above normal), `nativeBootTimeNanos` (the performance counter, HotSpot's `nanoTime` source) bound; `nativeInstallJniTrace` and `nativeRegisterPairipGate` unbound |
| `NativeCocoa` window, presentation, input and host services (42 of 57 natives) | bound in `window.cpp` (ADR-0002 / ADR-0005 / P8): `init`, `runLoop`, sizes and scale, windows and views, the renderer, `presentBitmap`, dirty-rect `presentFrame`, `presentSurfaceBitmap`, `presentOverlayBitmap`/`clearOverlayBitmap`, `setTopActivityConfigChanges`, `finishWindowsClose`, touch registration, orientation (`applyRequestedOrientation`, `applyWindowOrientation`, `restoreUserOrientation`) and aspect cap, `getPlaceholderWindow`, `setSecureContent` (`WDA_EXCLUDEFROMCAPTURE`), task to back/front, data/library/shared-storage dirs, `hostFontFile` (DirectWrite CJK lookup), `setSystemFontsDir`, `setSystemProperty`, `remapProcPath`, `openHostUrl`, `exitProcess`. Window state as upstream: a minimised window draws at 2 Hz, restoring calls `ActivityHost.macapkTaskToFront`, focus/capture loss sends `ACTION_CANCEL`, and standalone `WM_ENTERSIZEMOVE`/`WM_EXITSIZEMOVE` defers relayout until resize drag ends. Text: committed characters go to `dispatchKey` as `KEYCODE_UNKNOWN` with one UTF-16 unit per DOWN/UP pair. Still unbound, failing with `UnsatisfiedLinkError` where called: AOSP window-policy session (`activityWindowTransition`, `windowOverrideOrientation`, `applyWindowOrientationFor`), translation overlay, trackpad and quit-gesture debugging |
| `NativeSqlite` (26 natives) | bound: upstream's `native_sqlite.cpp` itself, built into `winapk-bridge.dll` against SQLite 3.54.1, with the Unicode `upper`/`lower`/`LIKE` and the LOCALIZED, UNICODE and PHONEBOOK collations every Android connection carries. Upstream quirk kept: it converts strings as modified UTF-8, so a character outside the BMP in SQL text or a column differs from a device (macOS alike) |
| Other host natives Boot reaches (`NativeOs`, `MacApkHostPasteboard`, `NativeAudio`, `GamepadBridge`, Monet wallpaper) | `NativeOs` (including `liblzma` `.xz` decoding), `MacApkHostPasteboard` (Win32 / isolated clipboard) and 43-method WASAPI `NativeAudio` are bound in P8 (`host_services.cpp`, `audio.cpp`); `GamepadBridge` and Monet wallpaper remain unbound and Boot logs and skips them |
| `AppClassLoader.findLibrary`'s stub fallback | off gives `GUEST_NATIVE_DISABLED`; restricted rejects unredirected JVM loading. Only guest DEX calls redirect to `GuestNativeLoader`; host/JDK calls and macOS's original redirect targets are unchanged |
| `ClassFileRewriter`'s `/proc/meminfo` alias `/tmp/mcmeminf` | handled in P8 by `NativeCocoa.remapProcPath` (`RemapProcPath` in `host_services.cpp`), which synthesizes `/proc` views into app-local temporary files on Windows |
| An app's own `System.load(absolutePath)` | Windows DEX redirects it (and Runtime.load, System/Runtime.loadLibrary and mapLibraryName) to the process-private guest namespace; absolute paths outside its admitted APK directory fail. AppClassLoader offers existing/later classes for JNI exports; Windows skips macOS facade creation |
| `dir_naming.h` (new at `8b45e48`: the version's dots folded out of an app's folder name) | not needed: `winapk run` names the folder after the package alone |

## Guest ELF loader (P2)

What the N0 loader (`runtime/guest/loader`, [native-profiles.md](native-profiles.md)) takes from upstream.

| Upstream piece | Windows |
|---|---|
| `elf64_reader.h`'s record layouts (`Elf64Ehdr`, `Elf64Phdr`, `Elf64Sym`, `Elf64Rela`) and `elf_reader.h`'s constants | used as they are |
| `elf64_reader.cpp`'s parser | not used: it finds symbols through section headers, reads with POSIX `open`/`pread` and copies segments for translation; the loader works from program headers (`PLAN.md` §9.2) |
| `arm64_native.cpp`'s memory and patching (rewriting `x18` and `TPIDR_EL0` uses, Mach VM) | not used: N0 refuses such code instead of patching it (`PLAN.md` §5.3) |
| `guest_rwx.h`, `guest_jit_pages.h` (new at `8b45e48`: executable pages for guest JITs) | not used: N0 allows no executable allocation |
| Capstone, which the translator links | the loader's screen uses Capstone 5.0.9 from vcpkg |

## Findings that change the plan's assumptions

- **Vulkan on this PC is translated.** The Adreno 8cx Gen 3 driver installs no Vulkan ICD; the
  loader lists two Mesa Dozen devices (Vulkan 1.2 on Direct3D 12: the Adreno and the software
  Basic Render Driver). The Win32 present test passes on them. Guest Vulkan (P6) and ANGLE's
  Vulkan backend (P5) would run on a translation layer here; `doctor` reports it
  (`VULKAN_DRIVER_TRANSLATED`). The user explicitly approved Dozen experiments in ADR-0004
  ([decisions.md](decisions.md)); this never proves the vendor-driver path.
- **No Vulkan headers ship with Windows or the SDK**: they come from vcpkg at a locked baseline
  (build time only).
- **The Java side needs no change to compile** on the Windows ARM64 JDK; its platform coupling is
  at run time.

## Current implementation summary

P2's profile N0 is done (G2). P3 (`runtime/guest/bionic`) implements managed pthreads, errno,
keys/destructors, C emulated TLS, untimed mutex/condition synchronization, private-heap
memory/strings, LP64 integer/env/process helpers, mapped files/time, guest-PC fault diagnostics, and
logical system libraries (`libc.so`, `libdl.so`, `liblog.so`) with an Android-ABI formatting helper.
P4 passes G3 for the declared subset ([native-profiles.md](native-profiles.md)), including APK
library redirects, DirectByteBuffer/Critical/reflected field-method JNI entries, the real Activity
matrix and a CFG-enabled build. P5/P6 bounded ANGLE GLES and Vulkan WSI/transfer/graphics-pipeline/callback
profiles pass on Adreno 8cx Gen 3 + Mesa Dozen (`translated=yes`, ADR-0004; vendor ICD `BLOCKED`).
P7 delivers the complete MyGo 1.0 front end wired to `winapk.Runtime` (`--embed` with 150 ms
debounced live resize, `embed.cpp` Resize coalescing and a translucent loading overlay, plus
standalone runtime-window hand-off), unified ARM64 bundle + NSIS + Ed25519-signed GitHub Actions
`windows-11-arm` CI/Release workflows ([ci.md](ci.md)), ANGLE linked-dependency notices, and the
verified 30-minute T14 stability baseline. P8 delivers `NativeOs` (including `liblzma` `.xz`
decoding), Win32/isolated clipboard, DirectWrite CJK host fonts, `/proc` synthesis, dynamic
`WM_DPICHANGED`, 43-method WASAPI `NativeAudio` with live endpoint rebind, and hardware Direct3D 12
Skia AGSL/RenderEffect (`T15`). On top of that, `v0.2.1`–`v0.2.3` integrate the bundled ARM64
Android 13 r84 ART runtime (`bin/art/`, `--vm=art`, fetched on demand via pure-Go `tools/artprep`),
out-of-the-box embedded ART + N2 ANGLE D3D11 in panes, `fw-*.idx` Framework reference index disk
caching, and native ARM64 `ArtRasterCanvas` clipped-rect pixel sync (ADR-0006).
