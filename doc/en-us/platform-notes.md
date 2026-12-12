# Platform notes

| Platform | Status |
|---|---|
| Windows 11 ARM64 | Product `0.2.4`. G0–G3 pass here for the declared Java/N0/C/JNI profiles, including the real hello-jni Activity matrix, Profile N2 Bionic/NDK engine runtime (`T16`, `EngineN2`), and a separate CFG-enabled regression. Native stays off by default (`--profile=N0|N1|N2` enforced). The bundled ARM64 Android 13 r84 ART runtime (`bin/art/`, `--vm=art`) runs out of the box without Java in panes, MyGo windows and runtime windows (software Views, N1 JNI and N2 + ANGLE D3D11; warm boot ~2.8 s via `fw-*.idx` disk cache and native ARM64 `ArtRasterCanvas`; runs AOSP C++ switch interpreter without `nterp`/JIT). T14 passes 20 cold/warm launches, 100 resize/minimize-restore cycles, a full 30-minute endurance run, and dual-backend (`d3d11` + `vulkan`) GPU resize/rotation/endurance checks (`T14.gpu.*`). P8 host services (`NativeOs`, clipboard, DirectWrite CJK fonts, `/proc`, dynamic DPI), WASAPI `NativeAudio`, and Skia Direct3D 12 AGSL/RenderEffect + DXGI NT shared-handle `WinApkCompositor` interop (`T15`) pass. Full Java GLES 1.0–3.2 / EGL 1.4–1.5 (`T10`), multi-threaded guest EGL 1.5 / GLES 1.1–3.2 (`T11`), guest Vulkan 1.0–1.3 (`T13`), and real Flutter Impeller GPU APK rendering in both panes and standalone windows pass on Adreno 8cx Gen 3 + Dozen within their documented limits; vendor Vulkan ICD is `BLOCKED` (Gate G4) and `VK_LAYER_KHRONOS_validation`, G5 second-device replication and macOS regression remain `NOT_RUN`. The MyGo 1.0 front end is complete per `design/` with its own Fluent brand logo, debounced live resizing with a translucent loading overlay, 6-card Diagnostics + VC++ check, wired to `winapk.Runtime`, with unified ARM64 bundle + NSIS + Ed25519-signed GitHub Actions `windows-11-arm` CI/Release workflows. |
| Windows 11 x64 | Experimental X0 JVM/ART host and standalone X2 probe (ADR-0007). Native AMD64 acceptance skipped this round (`NOT_RUN`). X1/X3 `NOT_RUN`; no native guest execution in x64 APKs. |
| macOS (Apple Silicon) | Upstream Mac.apk's platform; imported as `macapk/`, now at `86d4005`; build and smoke tests skipped this round (`NOT_RUN`). |

## X0 and X2 cross-build evidence

For 0.2.4 the AMD64 ART probe under Windows ARM64 emulation passed 23 host CTests
(including mixed/critical JNI, CFG dispatch, SEH and stack walking), E0 moving GC and
all three paired DEX comparisons against AMD64 HotSpot. The native ARM64 CLI converted
the same DEX files for the JVM. The x86_64 SDK 33 r02 image yielded the same 13 locked
boot file hashes. APK Framework, Skia raster and Canvas probes passed. The first
embedded View test caught a missing guest JNI entry despite a successful process exit;
`Boot` now installs the ART guest class loader only in restricted mode.
With the fix, the AMD64 Release bridge presented `hello-art-view.apk` under emulation:
the embedded center pixel changed to RGBA `119933ff` on input and survived resizing
from 400×800 to 480×620. The standalone client pixel changed to RGB `119933`.
Both probes exited normally. This exercises the VM probe and bridge, not native
AMD64 CLI or frontend acceptance. ARM64 passed 304 host, runtime and service checks
and five portable package checks on the development machine.

Vulkan acceptance is skipped this round (`NOT_RUN`); earlier results below are historical.

2026-12-11, Windows 11 ARM64 build 26300, Windows Dev Kit 2023: clang-cl 22.1.3
produced AMD64 Debug and Release hosts, Skiko 0.150.2 was staged, and the X2 executable
and JNI DLL cross-built. The extracted CLI ZIP passed 113 payload hashes and the source
archive hash, six AMD64 PE checks and `inspect` on Hello Java from a Unicode path.
`doctor` refused JVM startup (`x64/x64/arm64`) and `run` exited 69.
The first MyGo x64 portable bundle without ANGLE passed `Package -InventoryOnly`
(114 payload hashes, seven AMD64 PEs and source ZIP hash). Under emulation its GUI
showed the architecture mismatch; inspection returned `can-run` for Hello Java and
`not-yet` for Hello JNI. AMD64 Go tests covered JVM selection, foreign JDK rejection,
pane arguments and unavailable ART/native controls. The ARM64 bundle passed five T14
checks including ART and JVM/JNI frames; the embedded D3D11 resize test also passed.
Under Windows x64 emulation only, `test-x2.ps1 -EmulatedSmoke` passed four T05 variants
(scalar, FP/stack, relocation, five HLE levels, checked text fault and cache invalidation)
and 20 T06 refusals. The separate fixture returned 56 for NEON and 3000 for two simulated
CPUs plus host increments (LL/SC and assisted 64-bit LDADDAL). The PE has CFG and NX flags.
The TLS fixture was refused by default and read two isolated virtual thread words with
`--virtual-tls`. `VirtualQuery` observed ten RW and ten RX checks in that run.
Native Windows AMD64 T01–T04, graphics/audio, JNI reentry, TLS, full atomics, JIT page
transitions and exception coexistence remain unverified.

The subsequent x64 bundle with source-built ANGLE passed inventory (119 files, ten
AMD64 PEs and source hash). Under Windows x64 emulation on the same ARM64 device,
`angle-probe.exe d3d11` passed T10.host on Adreno 8cx Gen 3 (driver 30.0.4122.4000):
four RGBA `64,128,191,255` samples before and after resize. ARM64 DLLs were refused
with exit 2. This is neither native AMD64 nor APK rendering evidence.

## Windows

Verified on Windows 11 ARM64 (baseline 2026-11-18, updated through 2026-12-11 for `0.2.4`): build 26300.9974, Snapdragon Compute Platform (8cx Gen 3), 32 GB, Qualcomm Adreno 8cx Gen 3 (driver 30.0.4122.4000, D3D12 SM 6.2), Vulkan loader 1.3.301 with Mesa Dozen devices only; Go 1.27.5, MyGo v1.0.0-beta.11, Mac.apk `86d4005`, Microsoft OpenJDK 21.0.13 ARM64, clang-cl 22.1.3.

| Check | Result |
|---|---|
| Go module | `go vet ./...`, `go test ./...` and `CGO_ENABLED=0 go test ./...` pass |
| Documentation mirror | `go run ./tools/checkdocs` passes |
| Requirements | `scripts/windows/check-requirements.ps1`: every locked tool OK, including the Android SDK (build-tools 36.0.0, android-36), NDK r30 and kotlinc 2.4.0 (Android Studio's) |
| Platform resources | `build.ps1 -Component FrameworkRes`: `framework-res.apk` from AOSP `android-16.0.0_r2` (API 36), 66.4 MB, sha256 `62eb212e…6d90`; its 14,530 public resource IDs equal android.jar's (android-36), one resource (`string/user_switched`) dropped by aapt2 for lacking a default |
| Fixtures | `build.ps1 -Component Fixtures`: `hello-java.apk`, `hello-jni.apk` and `hello-kotlin.apk` (with kotlin-stdlib 2.4.0 dexed in) signed and verified by apksigner; `libhello.so` ELF64 AArch64 (NDK r30); hashes in `tests/fixtures/*.json` |
| G1 Java path | `test.ps1 -Suite Java`: 43 checks PASS at 100% scale (density 160, 2026-11-16, including the `ReleaseCapture` fix on deactivation mid-press) and 43 PASS at 200% (density 320, 3840×2160 display, 2026-11-04); `winapk.exe`, `winapk-bridge.dll`, `sqlite3.dll` and `zd.dll` ARM64 |
| Java side (Mac.apk `86d4005`) | `build.ps1 -Component Java`: compiles unchanged, no error, Android's `org.apache.http.legacy` unpacked into the framework jar as upstream does ([port-audit.md](port-audit.md)) |
| Guest ELF fixtures | `build.ps1 -Component NativeProbe`: the 24 fixtures of T05 and T06 with NDK r30's clang 21, hashes in `tests/fixtures/elf/fixtures.json` ([native-profiles.md](native-profiles.md)) |
| G2 native path | `test.ps1 -Suite Native`: 58 checks PASS (below); `native-probe.exe` and `capstone.dll` ARM64 |
| T01 host and JVM | `test.ps1 -Suite Host`: 37 checks PASS (2026-12-11, `0.2.4`) — all 18 ARM64 PEs (`winapk.exe`, `winapk-bridge.dll`, `native-probe.exe`, `jni-probe.exe`, `angle-probe.exe`, `libEGL.dll`, `libGLESv2.dll`, `d3dcompiler_47.dll`, `skiko-windows-arm64.dll`, 5 bundled ART DLLs, zlib, liblzma, SQLite, Capstone); JVM `jvm.dll` ARM64 created in-process with upstream's module options; JNI host → Java → host; Java2D; 259 font families; patch modules; ANGLE/ART inventory (`artBase=android-13.0.0_r84`, `missing=0`); and the negative cases (no JVM found, an invalid `--java-home`) |
| Vulkan | loader ARM64 available; two Mesa Dozen devices (Vulkan 1.2 on Direct3D 12); `doctor --present`: Win32 surface test passed. No vendor Vulkan driver |
| Interface | `go tool mygo vet .`, `go tool mygo i18n check -generated` (471 messages) and `go tool mygo build` (`Windows-ARM64.apk.exe` ARM64 PE) pass; all 17 screens of `design/` render in `ui.Tester` in both languages and appearances; `TestLiveResizeDebounceAndOverlay`, `TestARTOutOfBoxPaneDiagnosticsSettingsAndRecovery`, `TestRealRuntimeEmbed`, `TestRealARTRuntimeEmbed` and `TestRealARTGuestGLESEmbed` verify live `--embed` RGBA8 frame delivery, pointer/burst-resize/Back/Stop IPC, debounced resizing with loading overlay, and zero-restart `Reattach` across JVM (Java2D, GLES `d3d11`/`vulkan`, Vulkan WSI) and ART (software View and N2 + ANGLE D3D11) |

## Gates

| Gate | Status |
|---|---|
| G0 host ready | PASS (2026-11-03, re-verified through 2026-12-11 on this machine: T01 37/37, toolchain locked) |
| G1 Java MVP | PASS on this PC (2026-11-04 at 200% scale, re-verified 2026-11-16 at 100% scale), G1.6 included; a scale change while an app runs NOT_RUN (below) |
| G2 native minimal execution | PASS on this PC (2026-11-04, re-verified through 2026-12-11): profile N0 in `native-probe.exe`; guest native stays off in `winapk run` |
| G3 native integration | PASS (2026-11-17, re-verified through 2026-12-11): declared C/Bionic/JNI subset, real T09 APK matrix, default and CFG-enabled builds, plus Profile N2 (`T16`) and bundled ART N1/N2; not arbitrary NDK compatibility |
| G4 graphics | BLOCKED (bounded ANGLE D3D11/Dozen GLES, Dozen Vulkan 1.0–1.3 `T13`, embedded/standalone ART N2 D3D11, and D3D12 Skia `T15` pass per ADR-0004/ADR-0005; vendor native ARM64 Vulkan ICD absent on Adreno 8cx Gen 3; `VK_LAYER_KHRONOS_validation` NOT_RUN) |
| G5 experimental release | NOT_RUN (single-machine `0.2.4` bundle/NSIS/CI verified; second Windows 11 ARM64 device replication still open) |

## G1 checks

`test.ps1 -Suite Java`, 2026-11-04 (200% scale) and 2026-11-16 (100% scale), on the machine above.

| Item (`PLAN.md` §8) | Result | Evidence |
|---|---|---|
| G1.1 a real APK's DEX starts an Activity | PASS | cold run: `stage dex-converted (… ms)` by com.macapk.dex, `stage jvm-created`, `T03: lifecycle=onCreate`, `onResume`; the same from an APK and a data folder whose paths hold spaces, Hungarian, Korean and Chinese characters |
| G1.2 text, button and field; taps, typing, scrolling, Back | PASS | two clicks give `taps=2`; keys H, I give `text=hi`, then WM_CHAR é, 中文 and a surrogate pair (an emoji) append to it; a drag moves the list's first row to 12; Escape gives `back=pressed`, `onPause`, `onDestroy` |
| G1.3 size and coordinates; no process left | PASS at 100% and 200% scale | widened to 600×800 px the layout follows and a click at the new bounds gives `taps=3`; deactivating the window mid-press cancels the touch (no click); Back at the task root minimises the window and restoring it relaunches the activity; a minimised window logs the 2 Hz throttle and full rate on restore; with the UI thread suspended, a window call from the app's loop logs `UI_THREAD_BLOCKED: moveTaskToBack` and is abandoned with `UI_CALL_TIMEOUT`, and the app runs on; closing the window ends the process with 0 and it is gone. At 200% (4K): `scale 2.000000, density 320 dpi`, 400×800 points are an 800×1600 px client the Android view fills, and the 48 dp button is 96 px tall; a screenshot shows the layout at that scale. The scale is read from the display, not from `GetDpiForSystem`, which keeps the sign-in scale until the person signs out |
| G1.4 saved state across restarts, cold and hot cache | PASS | second run: `stage dex-converted (cached)`, `restored.prefs=3`, `restored.file=3`, and `databases/t03.db` holds the rows of all three launches |
| G1.5 an APK `.so` with guest native off | PASS | `hello-jni`: `native.error=GUEST_NATIVE_DISABLED: libhello.so …`, and the app runs on |
| G1.6 Kotlin fixture | PASS | T04 (`hello-kotlin`, kotlin-stdlib 2.4.0): `result=top=the:3,brown:1,dog:1 squares=140 copy=Count(word=fox, n=2)`, `onResume`, exit 0. This fixture only: no claim for other Kotlin or Compose apps |
| SQLite (T03) | PASS | `upper('café 中文')` is `CAFÉ 中文`, `LIKE 'CAFÉ%'` matches, `COLLATE LOCALIZED` orders `apple|Banana|café 中文`; a query of a missing table throws `SQLiteException` |
| T02 presenter | PASS | the Android view is the client area (400×800 px); the client pixel equals the theme's `windowBackground` #EFEDF1 |
| Negative cases | PASS | a file that is not an APK: exit 65, `INSTALL_FAILED_INVALID_APK`; an unknown native mode: exit 64, `GUEST_ABI_UNSUPPORTED`; a normal run logs no `UI_THREAD_BLOCKED` |

## G2 checks

`test.ps1 -Suite Native`, 2026-11-16, on the machine above.

| Item (`PLAN.md` §9) | Result | Evidence |
|---|---|---|
| N0 positive cases return exact values, callbacks both ways and floating point and structures included | PASS | T05: 27 cases on each of four builds (`libn0abi.so` with RELR, `-rela`, `-sysv`, `-4k`): integers, guest `long`, narrow arguments with dirty upper bits, pointers, floating point, 20 arguments over the stack, HFAs, structures in registers, by reference and through `x8`, a variadic guest function, RELATIVE/RELR, ABS64, GLOB_DAT and JUMP_SLOT data, BSS, host imports, a host function pointer called by the guest, five levels of guest → host → guest reentry, callee-saved registers (and the harness catching a broken one), sp alignment; x18 is the TEB in every callback |
| Negative cases refused before any entry or constructor, with module, offset and reason | PASS | T06: 20 files (13 built, 7 derived by patching one field), each `reject CATEGORY file where: reason` with its expected category and reason, exit 2, nothing run ([native-profiles.md](native-profiles.md)) |
| Repeated load/execute without crash or growing resources; repeatable under address randomization | PASS | 2000 load/run/unload cycles, each with a refused load: heap allocations +0 bytes in both halves, private regions +0, handles +0; 32 copies at once at 32 distinct bases, all passing; two processes at two bases, all passing |
| On real ARM64 | PASS | the machine above; `native-probe.exe` and `capstone.dll` ARM64 |
| `abi-compatibility.md` | PASS | [abi-compatibility.md](abi-compatibility.md): direct, thunk and unsupported signatures with their cases |

## P3 Bionic and module checks

`test.ps1 -Suite Bionic`, 2026-11-17: 104/104 checks PASS on the Windows ARM64 machine above (T08: 75, T07: 29), not G3;
the thread fixture is built with NDK r30, API 30, `-O2 -nostdlib -femulated-tls -fno-stack-protector`;
the separate sync fixture uses `-O2 -nostdlib -fno-stack-protector` and no TLS.
Its hash and exact flags are in `tests/fixtures/elf/fixtures.json`
(generated, not committed); output is in `build/windows-arm64/test-data/logs/T08-*`.
The thread probe has nine cases, the sync probe eight; their refusal/fatal files are not evidence
that APK native or JNI integration works. The T07 graph uses six `-O2 -nostdlib` libraries;
`-Suite Modules` independently passes its ten semantic cases, six hashes and summary check.
Its output is in `build/windows-arm64/test-data/logs/T07-modules.*`.
T08 memory adds 11 checks from three `-O2 -nostdlib -fno-builtin` builds of one source;
the positive process has four semantic cases and a host-state check, without another stress loop.
T08 io adds eight checks from one `-O2 -nostdlib -fno-builtin` build, with four semantic cases,
host-state, hash/summary and a host-side mapping/sentinel check.
T08 faults adds eight checks from three builds of one source: the host SEH chain survives,
while guest access violation and trap processes terminate with their module/virtual address.
T08 format adds nine checks: helper/fixture hashes, four semantic cases and host-state, summary
and exact log bytes. The product helper is an NDK-built, screened AArch64 ELF, not a PE DLL.
T07 N1 adds twelve checks: four fixture hashes, helper hash, six semantics and summary/log bytes.
Its positive source uses the NDK driver's normal API-30 shared-library link with CRT start files
and libc/libdl/liblog, not `-nostdlib` or special TLS/stack-protector flags.

| Item (`PLAN.md` §10) | Result | Evidence |
|---|---|---|
| Guest pthread/errno/key isolation | PASS | 8 and 32 simultaneous workers; distinct tokens, errno/TLS addresses and values; exact pointer return on join; main context unchanged |
| TLS initialization, alignment and destruction | PASS | initialized value 41, zero-filled values, 64-byte alignment; cleared keys before destructor callbacks; re-armed keys called twice or limited to four rounds; emutls still usable in every callback |
| Explicit errors and byte shim | PASS | deleted/invalid keys → `EINVAL`, 129th live key → `EAGAIN`, non-null thread attributes → `ENOTSUP`, self join → `EDEADLK`, unknown/already-joined thread → `ESRCH`; guest errno unchanged; `memset` return/bounds/zero length/byte conversion |
| Thread resource cleanup | PASS | 200 cycles / 1600 workers after warm-up: handle delta +0; thread/context/key/emutls registries empty after every call; 5413 host-state callbacks, no x18/sp/errno violation |
| Mutex kinds, layout and lifecycle | PASS | 40-byte, four-byte-aligned storage with sentinels; normal, recursive (2048 limit), error-checking; eight workers × 256 increments = 2048; copied/stale/destroyed objects and wrong owner diagnosed; explicit reinit; errno unchanged |
| Condition wait/signal/broadcast | PASS | 48-byte storage with sentinels; 256 request/ack signal handshakes; eight waiters broadcast; mutex owned on every return; busy condition/mutex destruction refused, including an unlocked mutex pinned by condition waits; a second mutex binding and recursive depth >1 refused |
| Sync resource cleanup and refusals | PASS | 200 cycles / 1600 workers, handle delta +0, sync registries empty; 1916 host-state callbacks without violations; timed-wait import refused before entry, owned-mutex runtime teardown exits 3 with a diagnostic |
| Out-of-scope native behavior | PASS | missing `pthread_detach` import refused before entry; ELF PT_TLS, raw `svc`, TPIDR_EL0 and x18 still refused with the P3 import table; malformed emutls descriptor and unjoined-worker teardown both terminate with a diagnostic and exit 3 |
| Module transactions and lookup (T07) | PASS | dependency-first trace `12`, root result `49`, own definitions, unresolved weak import, breadth-first dependency export lookup, repeat opens/refcounts and close/reopen without reinitialization |
| Transaction refusal and callbacks (T07) | PASS | missing import and invalid initializer roll back all new mappings before any constructor; cycle, basename, SONAME and missing-file refusals; existing graph unchanged; same-thread constructor reentry and competing-thread refusal without holding the registry lock across callbacks |
| Guest dl API (T07) | PASS | `dlopen` NOW/LOCAL, `dlsym`, `dlclose`, `dlerror` consumption; invalid flags, missing export and already-closed handle fail; runtime context cleanup |
| Memory/byte/string subset (T08) | PASS | zero-size allocations, 16-byte alignment, calloc zeroing/overflow, grow/shrink/failed realloc and preserved contents/errno; overlap/bounds/unsigned-byte operations, UTF-8/termination/padding/search; eight-thread ownership transfer; invalid and double free exit 3 before the host allocator; empty allocation table; 12 host-state callbacks without violations |
| Files and errno (T08 io) | PASS | Unicode/space root and filename; bytes `410042FF5A`, EOF and zero-length I/O; seek above 8 GiB and back without file growth; 128-byte stat with sentinels; create/exclusive/append/read-only/write-only/fortified-open behavior; converted ENOENT/EEXIST/EINVAL/EBADF; unsupported flags/modes and invalid UTF-8/device/traversal/stream/junction paths refused; outside sentinel unchanged, fd table empty |
| Time (T08 io) | PASS | realtime Unix epoch within two seconds of the host, 100-ns to normalized nanosecond units; monotonic interval at least the requested 2 ms; zero sleep, untouched successful remainder, invalid times and unsupported clocks/durations; four host-state callbacks without violations. Suspend and guest signals NOT_RUN/not supported |
| Guest-PC fault boundary (T08 faults) | PASS | host-raised access violation reaches its host SEH handler, guest errno/x18/sp unchanged; guest access violation at `neg-guest-fault.so` vaddr `0x42d0` (Windows `0xc0000005`) and trap at `neg-guest-trap.so` vaddr `0x42b4` (`0xc000001d`) each produce `GUEST_EXECUTION_FAULT` then exit 3; no resume/unwind; N0's 2000 cycles still have +0 heap allocations/private regions/handles |
| Restricted formatting/logging (T08 format) | PASS | LP64 minima/maxima and integer arguments spilling to the stack; flags/width/precision, guest va_copy and V variants; would-have-written counts, sentinel-preserving truncation and embedded NUL; `%n`, float/wide/positional formats and limits refused with errno; exact literal-percent/UTF-8 records through fixed host log entry; four host-state callbacks without violations. Floating-point varargs and general stdio are not supported |
| NDK system-library admission (T07 N1) | PASS | normal NDK link runs its constructor and exact `N1:4294967297` result; `LIBC` requirements bind only to named logical providers; libc/log lookup isolation; fork, unknown version and malformed chain fail with no constructor or retained image; original N0 refusals unchanged |
| Guest CRT lifetime (T07 N1) | PASS | reverse/DSO-selected/reentrant order `3412`, no duplicate callback; 128 atfork records, overflow and DSO removal without invoking hooks; null exit callback and 256-entry capacity errors, exactly 255 selected callbacks while one remains pending; close keeps code mapped; final callback runs with fresh errno, allocates/frees guest heap bytes, refuses new workers, preserves x18/sp and produces constructor/shutdown trace `19` |
| APK native and JNI integration | PASS | supplied by the combined standalone/real-APK G3 matrix below, not inferred from P3 probes alone; explicit restricted mode only |

The same change set ran `check-requirements.ps1`, `build.ps1 -Component All` and
`test.ps1 -Suite Host` (22 PASS), `-Suite Java` (43 PASS), `-Suite Native` (58 PASS).
Go vet/tests (including `CGO_ENABLED=0`), MyGo vet/i18n and the documentation mirror check pass.
The formatter increment's complete output is saved under `build/windows-arm64/test-data/logs/P3-format-*.log`.
The 2026-11-17 N1 increment ran requirements/build All and Host 22, Native 58, Bionic 104, Java 43;
logs are `P3-n1-*.log` in the same directory. A final Bionic 104 rerun covers the strengthened exit
quota/heap assertions. JNI/Java native calls are not part of these N1 C-library results.
All built host PE/DLL files are ARM64; positive AArch64 guest fixture architecture is checked
by the build script. No new gate is claimed, no version bump, and no plan deviation.

## P4 JNI foundation checks

2026-11-17 on the ARM64 machine above, Microsoft JVM `21.0.13.0.2+1-LTS`:
`build.ps1 -Component All`, then `test.ps1 -Suite Jni`: 24/24 PASS, with `-Xcheck:jni` and no
warnings; a final rerun uses `-Xbatch` and verifies the installed Java implicit-fault method
in `T09-compilation.xml`. Seven NDK-built fixtures, two product guest helpers, nine semantic groups and five short
fatal processes; no additional pressure loop. The 24-check suite took 1.53 seconds on this
machine (one run, not a performance guarantee). This is not G3.

| Item | Result | Evidence |
|---|---|---|
| Guest → Java arguments/results | PASS | .../V/A constructor, static, instance and nonvirtual calls; mixed 25-argument signature spills integer/FP registers; narrow values, 64-bit long, promoted float/double, object and primitive-array descriptors; repeated V with the same va_list; virtual override differs by 100; all scalar result categories and object/void calls |
| References and exceptions | PASS | UTF-16 embedded NUL roundtrips as modified UTF-8; array element commit/release and region values; local frame promotion, global/weak/local ref kinds; real pending IllegalArgumentException, missing methods, invalid descriptor/ID/category and missing-class NoClassDefFoundError; configured isolated loader and FindClass initialization |
| JVM worker lifecycle | PASS | detached GetEnv and refused version; normal/daemon Attach, repeated Attach identity, explicit Detach or automatic host-thread-exit Detach after a Bionic key destructor that still calls JNI; borrowed main thread is not detached; exactly one main proxy after joins |
| Persistent host-thread binding | PASS | guest pthread identity, key value and emutls address/value survive returning to the host; nested host-controlled guest entry changes the same errno/TLS; the last binding's key destructor still calls JNI and reenters that binding, then TLS is freed and the runtime is idle; this does not prove Java native entry thunks |
| JVM → guest native registration | PASS | six fixed-signature methods entered through actual JVM RegisterNatives PE entries: mixed 25 arguments, long/float/double/object/void results, instance/static calls, object/array mutation and Java exception propagation; depth-five Java↔guest callbacks and normal/daemon worker native calls; data target, non-native Java method, slot quota and foreign loader refused; native reentry during key cleanup and UnsatisfiedLinkError after real unregistration |
| Explicit JNI library lifecycle | PASS | normal NDK CRT/libc/libdl links; dependency/root/hook trace `2 1 3`, repeated root load unchanged, root without a hook appends only constructor `1` and never calls dependency hook `9`; bad version and pending IllegalStateException return failure once, retries do not rerun; data-valued JNI_OnLoad refused; a method registered during the bad-version hook works inside that hook but terminates explicitly if invoked after its failure |
| JNI export lookup | PASS | short name wins over a conflicting long name; int/long overloads, array/object descriptors, underscore/Chinese UTF-16 escaping and a DT_NEEDED dependency export return exact values through the JVM; explicit registration wins; repeated binding allocates no duplicate entries; JVM-only `1bad` throws UnsatisfiedLinkError despite a matching export |
| Fault and misuse boundary | PASS | unsupported slot 217 and cross-thread JNIEnv: exit 3 with explicit category; guest trap/access violation: registered module/offset and exit 3; hot Java null-pointer/division exceptions remain JVM-owned and complete normally; x18/sp checked read-only on main/workers |
| Initial APK call-site integration | PASS | `ApkJni` six checks: off/restricted launches with CheckJNI, real Activity value 43, explicit registration and once-only hook across System/Runtime loads, late-defined class export, missing/outside-directory refusal and pre-DEX ZIP traversal refusal; both launches exit 0. Full Activity/G3 matrix remains unfinished |

The regression also passes requirements, Host 23, Native 58, Bionic 104 and Java 43;
Go formatting/vet/tests (including CGO-disabled), MyGo vet/i18n and docs mirror pass.
Logs are `build/windows-arm64/test-data/logs/P4-jni-*.log` and `T09-*`.
The subsequent binding increment's full regression is in `P4-context-*.log`; it adds only the
persistence and teardown semantic checks to the existing positive process, not another loop.
The static-native-entry increment's regression is in `P4-native-*.log`, adding one semantic group
to that same process. `llvm-readobj --unwind` also decodes both assembly functions' Windows
save/restore records; this is not a guest-unwinding or CFG-enabled test.
The explicit-load increment's complete requirements/build All and Host 23, Java 43, Native 58,
Bionic 104, Jni 24 regression is in `P4-load-*.log`. Its six library variants use normal NDK
shared-library links, not the core probe's `-nostdlib`/emulated-TLS flags; no arbitrary APK claim.
The initial APK increment's requirements/build All and full regression are in `P4-apk-*.log`:
Host 23, Java 43, Native 58, Bionic 104, Jni 24 and ApkJni 6 PASS. ApkJni took 4.77 s and Jni
0.96 s (single measurements). The APK fixture uses ordinary NDK API 30; the earlier API-24
compact RX metadata layout was refused rather than exempted from executable-byte scanning.
At that initial increment no gate/layer completion or release followed; G3 and layer B were still NOT_RUN.
The first mixed trap experiment failed: the JVM exited 1 before the tail guest handler ran.
The repair installs a strictly guest-PC-scoped first handler, never replaces HotSpot's handlers
and leaves every non-guest PC in its original chain. The retained T09 cases guard that boundary.
That earlier repair completed no gate or release; CFG was not run then. Current G3/CFG evidence follows.

## G3 native integration checks

2026-11-17, on the Windows ARM64 machine described above; version 0.1.0, no release.
Go 1.27.4, MyGo v0.9.2 and merged Mac.apk `3f3561131af0f8d2db26fb181c32d76b830386dc`
were checked, unchanged. Fixture: `tests/windows-arm64/apk-fixtures/hello-jni`, manifest/native
API 30, ordinary NDK shared links with CRT/libc and explicit SONAME/dependency recipes.
Final APK SHA-256: `62e44daf81f3f7e095c54f90cd18ad59ec61cae3de5aa1870c04b61c91026ef3`.
Exact DEX/library hashes, source paths, links and parameters are in generated `tests/fixtures/hello-jni.json`.

| Contract | Result | Evidence |
|---|---|---|
| Real APK values and presentation | PASS | Activity displays `native.value=43 checks=PASS matrix=PASS`; actual bitmap inspected in `T09-apk-activity.png`; input waits for surface readiness |
| Both directions and typed values | PASS | explicit registration and exports, late-defined class, array changed to 99, long 4294967297/4294967298, float/double 1.5/-2.25/9.75, instance receiver; nested callback returns `JNI:nested`; no CheckJNI warning |
| Exceptions and library lifecycle | PASS | callback IllegalStateException identified/cleared; guest IllegalArgumentException propagated; dependency-only export 3141 before explicit dependency hook, 3142 after; root hook stays 1 across System/Runtime loads; bad-version hook runs once across two failures |
| Worker and unsupported JNI | PASS | guest pthread attaches, loads callback class, reenters native, returns 45, detaches and joins; a separate window click invokes MonitorEnter and exits 3 with `GUEST_ABI_UNSUPPORTED JNI: unsupported entry (slot 217)` |
| Admission and normal close | PASS | off still refuses; missing/outside-directory loads fail; ZIP traversal stops before DEX/boot; off/restricted positive windows close normally; process-lifetime mappings, no dynamic unload claim |
| CFG-enabled regression | PASS | Debug `/guard:cf`: Host 23, Java 43, Native 58, Bionic 104, Jni 24, ApkJni 8; live JNI/APK CFG=1; all 64 aligned PE entries found in live GFIDs; ARM64 PE headers show Guard, CF Instrumented and FID table present |
| Restored ordinary regression | PASS | clean-first Debug: live JNI/APK CFG=0; Host 23, Java 43, Native 58, Bionic 104, Jni 24, ApkJni 8; final APK rerun after recording dependency arrays also passes |

Commands: requirements, build All, the six suites above, the documented separate CMake CFG
configuration, `llvm-readobj --file-headers --coff-load-config`, then ordinary native
`--clean-first` and the same suites. Logs: `build/windows-arm64/test-data/logs/G3-*`.
The intermediate shared-bin run had mixed CFG policies and is not ordinary-build evidence.
Final ordinary Jni: 1.96 s; final APK rerun: 16.51 s; CFG Jni/ApkJni: 1.57/16.88 s
(single measurements). Eight APK checks use three Activity processes and one ZIP refusal,
not an extra pressure loop. Go formatting/vet/tests, CGO-disabled tests, MyGo vet/i18n and
documentation mirror checks pass.

G0–G3 / layers A and B: PASS for the stated profiles. G4 / layer C: NOT_RUN, with the
vendor-Vulkan path BLOCKED by this PC's Dozen-only driver; G5 / layer D: NOT_RUN.
macOS, suspend/second-device and cross-display DPI remain NOT_RUN. No design deviation,
version bump, tag or push. After this G3 report the user approved explicitly labelled Dozen
experiments (ADR-0004); vendor-driver verification still requires different hardware.
D3D11 never stands in for Vulkan.

## P5a host graphics

The user approved the existing ARM64 Dozen path (ADR-0004). The source build of ANGLE
`801a1a5` with depot_tools `ec77017` and ARM64 DLL staging pass. `GraphicsHost` passes
6 checks in 2.38 s: Adreno 8cx Gen 3 D3D11 and Vulkan/Dozen draw, readback, resize and
teardown, plus explicit Vulkan unavailability without fallback. See
[graphics capabilities](graphics-capabilities.md) for the drivers and pixel evidence.
Vendor Vulkan remains BLOCKED. The Java-only increment below does not pass G4/G5 or
layers C/D; guest GLES/Vulkan remain NOT_RUN.

The preparation regression passes requirements/build All and AngleProbe compilation, Host 24
(the extra PE is angle-probe), Java 43, Native 58, Bionic 104, Jni 24 and ApkJni 8.
Logs: `P5-baseline-*.log`; final APK run: `P5-baseline-ApkJni-final.log`, 23.11 s.
An intermediate APK readiness check failed despite correct JNI values: focus notification
was not a reliable first-frame signal, and CheckJNI/font rendering could reach the 15-second
deadline. The test now waits for the real first bitmap frame with the existing 30-second
deadline, without sleeps/retries or additional processes.

The initial Go vet was cancelled while traversing the newly downloaded non-product build tree,
not reported as PASS. After `ignore ./build` in go.mod, package discovery takes 2.51 s and
covers the same six product packages; Go vet/tests, CGO-disabled tests, MyGo vet/i18n and
documentation mirror checks pass. Version remains 0.1.0, unreleased; followed upstreams were
checked unchanged, merged Mac.apk `3f35611`; only origin → `<local_gitea_address>` is configured.

## P5b Java-only GLES

`GraphicsJava` passes four checks on the same Adreno 8cx Gen 3: explicit Vulkan using Dozen
and `auto` selecting D3D11 when the child has no Vulkan ICD, plus a hash check and explicit
unavailable Vulkan refusal with exit 1. The regular APK uses CheckJNI and verifies two pixel
colors, one context across resize, refusal without a current context and for read-only buffers,
restore on D3D11 and normal EGL teardown. The bitmap path remains independent.
Backend inventory in `doctor` is not a rendering test. One intermediate combined regression
found PowerShell restoring absent loader variables as empty; the test now removes variables
that were originally absent rather than leaving empty strings.

Final Windows ARM64 regression after that fix: requirements and `build.ps1 -Component All`
plus the final incremental `Host` build passed. GraphicsJava 4 (7.63 s), Host 27, Java 43,
Native 58, Bionic 104, Jni 24, ApkJni 8 and GraphicsHost 6 passed. Logs: `P5b-*.log`.
T10 Java APK SHA-256: `61e2cda0de295ea98f02d144abe3fbf81b1d9b64acbd84e3a8e10804f1d3c291`.
macOS build and smoke for the shared SurfaceView/GLSurfaceView edits remain NOT_RUN.

## P5b native window references

`Surface`: 4 PASS in 3.48 s on the same Windows ARM64 machine. `hello-surface.apk` uses
the five admitted `libandroid.so` functions under CheckJNI. It verifies reference ownership
across resize and replacement, Java release, rejection of unrelated/unknown objects and tokens,
and normal close. This is not a drawing test; neither guest EGL nor guest Vulkan is enabled.
The fixture APK SHA-256 was `f727d1c50d3cf7b0845816dd80f08a2b9c27254e6e5921ca6cda53bda6f433d6`.
Requirements and Build All passed, as did Host 27, Java 43, Native 58, Bionic 104, Jni 24,
ApkJni 8, GraphicsHost 6 and GraphicsJava 4. Logs: `P5-surface-*.log`.
The shared `Surface` and `SurfaceView` edits have no macOS build or smoke evidence (`NOT_RUN`).

## P5b guest EGL/GLES

The T11 APK is a normal NDK r30 API-30 ARM64 shared object linked against `libandroid.so`,
`libEGL.so` and `libGLESv2.so`. Its APK SHA-256 is
`56079dace1f38642913f6cef69be9e69370a30d26c63007885880cb3fcc58924`.
On the same Adreno 8cx Gen 3, `GraphicsGuest` passed all four checks in 7.15 s,
including explicit ANGLE D3D11 and Vulkan via Dozen, and a Vulkan refusal with no fallback.
The APK verifies texture/FBO data, blended shader pixels and logical handle/proc behavior.
This does not run Android Vulkan dispatch or WSI. G4/layer C and G5/layer D remain NOT_RUN;
vendor Vulkan remains BLOCKED on this device.

Requirements and Build All passed, as did Host 27, Java 43, Native 58, Bionic 104, Jni 24,
ApkJni 8, GraphicsHost 6, GraphicsJava 4 and Surface 4. Logs: `P5-T11-*.log`.

## P6 guest Vulkan instance and WSI

T13.wsi uses a normal ARM64 NDK API-30 APK with `DT_NEEDED libvulkan.so`. The directed run
passed three checks in 4.74 s: artifact identity, actual Win32 surface support/capabilities
on the attached Activity through the system loader and Dozen, and explicit refusal when
the child cannot discover the ICD. The live case also checks resize from `360x720` to
`424x752`, surface loss after content replacement, and separate instance/surface teardown.
This test does not create a logical device or acquire or present an image. G4 and layer C
remain NOT_RUN for full guest graphics; G5 and layer D are also NOT_RUN. Vendor Vulkan is
BLOCKED; this test did not run with validation layers.
The verified APK SHA-256 is `8c5dbddc771f8c56f0e0a810f2e5691aea55624a07b7fb557432f1c7f50dfcd1`.
Requirements and Build All passed, as did Host 27, Java 43, Native 58, Bionic 104, Jni 24,
ApkJni 8, GraphicsHost 6, GraphicsJava 4, Surface 4 and GraphicsGuest 4. Logs: `P6-WSI-*.log`.

## P6 guest Vulkan transfer-clear

The next T13 increment adds two real FIFO swapchain presents at launch and one after
`360x720` → `424x752` resize in the same positive APK process. The guest records two image
barriers and a clear, waits on a real acquire fence, submits and waits for the queue, and
checks both present results. An acquire on the old extent returns `VK_ERROR_OUT_OF_DATE_KHR`;
the replacement still tests surface loss and ordered teardown. The negative child cannot
discover the ICD. There is no swapchain pixel readback, shader/buffer test, or driver-loss
injection. The System32 loader did not enumerate `VK_LAYER_KHRONOS_validation`, so validation
is `NOT_RUN`. This is Dozen evidence, not vendor Vulkan or G4 acceptance.

Final Windows ARM64 run: `VulkanWsi` 3 PASS in 5.34 s, with APK SHA-256
`bc72336205b84b76d17c3e1e6229e2d5db5a99bc270a951b92bd7845e0d61b29`.
Requirements and Build All passed. Host 27, Java 43, Native 58, Bionic 104, Jni 24,
ApkJni 8, GraphicsHost 6, GraphicsJava 4, Surface 4 and GraphicsGuest 4 also passed.
Logs: `P6-clear-*.log`.

The follow-up `VulkanWsi` run passed three checks with APK SHA-256
`b20a19e2e30df83a6163c2610ff5f07a085d2fd7b79fab15c2a5544b38798c23`.
It moved the second present to after a real minimize/restore without adding a launch
or frame. The minimized surface reports zero extent, acquire refuses the stale swapchain,
and the fixture rebuilds and presents at the original extent and again after resize.
Log: `T13-restore-directed.log`.

The transfer-buffer increment passed all three `VulkanWsi` checks on ARM64 Dozen
(`T13-transfer-directed.log`, APK SHA-256
`9fbcdea8730a473a050c7e9b5dcbacad704ddaac1c5587e61d400a330bdb3a33`).
The same positive launch verifies an actual Vulkan fill and exact CPU readback of all
16 words after a transfer-to-host barrier and queue completion. It also checks a foreign
allocation, mapping before synchronization, and a destroyed buffer token. No extra frames
or launches were added; shaders, general images and allocation/debug callbacks remain `NOT_RUN`.

### Compute pipeline experiment (not shipped) and graphics pipeline verification

Both the ARM64 T13 APK prototype and a native Windows control on the same Adreno
8cx Gen 3 with Dozen returned `VK_ERROR_OUT_OF_HOST_MEMORY` (`-1`) from
`vkCreateComputePipelines`. Direct D3D12 feature queries on Adreno 8cx Gen 3
(`30.0.4122.4000`) confirmed `HighestShaderModel=0x62` with `WaveLaneMin=64, WaveLaneMax=128`,
causing Dozen's compute subgroup compilation to fail in `ID3D12Device4::CreatePipelineState`
(while Microsoft WARP at SM 6.6+ returned `VK_SUCCESS`). No compute entry ships.

By contrast, `vkCreateGraphicsPipelines` succeeds on Adreno 8cx Gen 3 + Dozen (`0`).
The updated single-launch `VulkanWsi` fixture (`hello-vulkan-wsi.apk` SHA-256
`34563c4f14606a641a29c05d9921ed73792f9a55d6a2b9365d44c768e2ad107b`) compiles SPIR-V 1.0
vertex and fragment shaders with NDK `glslc`, renders into an independent `4x4`
`VK_FORMAT_R8G8B8A8_UNORM` `VkImage` via `VkRenderPass`/`VkFramebuffer`, copies the image to
the coherent readback buffer and verifies all 16 pixels equal `0xFFCC8822`, while also
verifying guest `VkAllocationCallbacks` (`NULL` refusal + balanced free) and
`VK_EXT_debug_report` callbacks. `VK_LAYER_KHRONOS_validation` remains `NOT_RUN` (not
installed) and vendor ARM64 Vulkan ICD remains `BLOCKED`.

## P7 local CLI package

The Release CLI and its four DLLs are ARM64, with no Debug CRT imports. `Package` passed
four checks: payload and source inventory, JVM-free inspection and missing-JVM refusal,
doctor with the external ARM64 JVM, and a cold real JNI APK launch ending normally after a
bitmap frame. The package was unpacked to a fresh path with Chinese characters and spaces,
with a fresh profile root and Windows-only `PATH`. This verifies a local backend ZIP with
existing dependencies, not a clean machine or G5. No frontend, ANGLE DLLs, ICD or JVM is
bundled. The release, linked ANGLE license audit and independent ARM64 replication remain open.

The DEX converter is assigned atomically to a kill-on-close job at process creation.
`DexJob` pauses the real converter JVM at startup and kills only the launcher; the child exits
within the deadline and no converted JAR is published. Job setup, launch and wait failures
identify the failed Win32 operation and error code. This is not a security sandbox or the
deferred frontend process manager; long-running T14 remains `NOT_RUN`.

## Known limitations

- Shared Windows hooks are platform-gated CMake/SQLite changes and the Windows guest DEX,
  Boot and AppClassLoader routing; other host/guest implementations live under
  `runtime/platform/windows` and `runtime/guest`, with the host-defined GuestNativeLoader in
  Java. Implemented and unbound host natives are listed in [port-audit.md](port-audit.md).
- Guest native: G3 covers only the declared C/Bionic/JNI profile and ordinary API-30 fixture recipes. C++ unwinding, ELF TLS, dynamic unload, app-generated libraries, extra ClassLoaders and compact API-24 RX metadata remain unsupported. The guest-PC boundary covers recognized guest faults, not host/JVM faults or arbitrary branch targets. Ordinary CFG is off; the independent CFG-enabled regression passes ([abi-compatibility.md](abi-compatibility.md)).
- This PC has no vendor Vulkan driver: Vulkan is Mesa Dozen on Direct3D 12 ([decisions.md](decisions.md)).
- macOS build and smoke after the `CMakeLists.txt`, `AppClassLoader` and `native_sqlite.cpp` changes: NOT_RUN (no Mac here); the branch returns only under `WIN32`, the Java check is inert unless `winapk.guestNative` is set, and the CoreFoundation helpers are unchanged outside `_WIN32`.
- DPI: the app's density is fixed when it starts. Moving its window to a display of another scale, or changing the scale while it runs, resizes the window to keep its size in points (`WM_DPICHANGED`) but the app keeps its first density: NOT_RUN, and not yet handled as Android's configuration change.
- Input scope (`PLAN.md` §8.4): one pointer (the mouse; no multi-touch or pinch), the mapped keys plus any character through WM_CHAR / `--embed` text commits. An input method's composition is not shown in the field while it is built, only committed, as on macOS; its candidate window sits where Windows puts it. A real IME session was not run.
- Verification scope: single physical Windows 11 ARM64 machine (`t14-30min-baseline.json`: 20 launches — cold 2657.6 ms, DEX 281 ms, warm p50 1850 ms / p95 2065.2 ms; 100 resize/minimize-restore cycles; 1800 s continuous endurance with post-warmup commit 356,640 → 359,476 KB, handles 361 → 359, threads 19 → 15 and clean exit 0). P8 host services (`HostServices` 4/4 PASS), WASAPI audio + live endpoint rebind (`Audio` 3/3 PASS), hardware Direct3D 12 Skia AGSL/RenderEffect (`Agsl` `T15` 3/3 PASS, all 11 upstream pixel contracts), and bundled ARM64 ART (`ArtGuest` 12/12 PASS, `TestRealARTRuntimeEmbed`, `TestRealARTGuestGLESEmbed`) are verified on this machine; ART runs AOSP's C++ switch interpreter (`-Xint -Xusejit:false`; ARM64 `nterp`/JIT remains a separate future milestone). `VK_LAYER_KHRONOS_validation` (`NOT_RUN`), vendor native ARM64 Vulkan ICD (`BLOCKED` on 8cx Gen 3), macOS smoke (`NOT_RUN`) and second-machine replication remain open.

## Standalone ART regression

2026-12-03, Windows 11 ARM64 build 26300, Snapdragon Compute Platform, clang-cl 22.1.3 and ARM64 OpenJDK 21.0.13. The [ART fixture guide](../../tests/windows-arm64/art/README.md) records the pinned Android 13 r84 inputs and the build and comparison commands.

| Check | Status | Evidence |
|---|---|---|
| Public inputs and fresh Release build | PASS | Verified 28 source archives, 34 pre-Darwin files and 13 SDK runtime inputs. Applied the Windows patch in a new source tree. Built all 216 ART translation units from an empty build directory and linked with zero unresolved symbols. Resumed Ninja in that directory after the tool timeout. Verified all 32 resulting EXE and DLL files as ARM64 PE. |
| CTest and E0 | PASS | 23/23 host tests. E0 created and destroyed the VM and exited 0, with JNI callbacks and GC count 0 → 1. An object moved from `0x7004097f98` to `0x700c001190`. The run receipt matches the SHA-256 of the five loaded DLLs. |
| Paired DEX fixtures | PASS | `DexSemantics`, `DexRuntimeSemantics` and `DexJniSemantics` matched on the freshly built interpreter and DEX-to-JVM. ART confirmed an explicit SemiSpace collection and matched the loaded JNI fixture hash. |
| APK pilot and macOS regression | NOT_RUN | The fixture results provide no APK compatibility benefit or evidence of Framework reuse. The study exercised standalone Windows PE JNI. |

Local evidence under `build/art-study/rebuild-004/` includes `runtime/compile.json`, `host/Testing/Temporary/LastTest.log`, `link-replay/link.log`, `e0/run/receipt.json`, `arm64-sha256.json` and `comparison/`. Product `check-requirements.ps1`, `build.ps1 -Component All` and `test.ps1 -Suite Host` passed with the ARM64 JDK override. The G1–G5 product gates were not rerun for this study.

## ART APK Framework probe

The Windows launcher's boot clock measures the Java startup phases on both backends. The shared Framework resource view cache lives under `fwview` in the Windows runtime data root. ART selects matching Framework resource configurations before decoding their rows. It uses the complete platform reference index for resource IDs and enum names. The cache verification mode compares the selected view against the full parser.

ART implements `FileInputStream.available()` for the buffered cache reader and targets 16–32 MiB of post-collection heap headroom. An unclipped opaque or transparent-black Canvas clear updates the bitmap in place, so warm-up frames avoid uploading and reading back the entire Skia raster for a source replacement.

On Windows 11 ARM64 build 26300, the public MyAnime v1.9.9 APK ran in a 400×750 standalone window with N2 and ANGLE D3D11. An unused `--data-dir` gave 93.6 seconds to the first calendar frame with `fb7a172` and 20.5–21.2 seconds across two optimized builds. Peak working set fell from 835.6 MiB to 700.9 MiB. Reusing each data root gave 11.7–12.1 seconds to the calendar, and a click opened Settings with rendered text. All four optimized runs shut down with exit 0. The ART trace measured about 410 ms of preparation on each early warm-up frame before the Canvas change and about 19 ms on the first two frames afterward.

The uncached Framework resolution view fell from 38.2 to 8.8–9.2 seconds. Repeat launches replayed it in 680–708 ms. The full-parser verification and disk round-trip matched 1,343 styles and 10,869 values. The T11 resize across a resource threshold rebuilt the view in 7.9 seconds, down from about 38 seconds in the earlier T11 run, and passed its recreated-surface pixel assertion. ART logged 82 allocation collections totalling 20.9 seconds in the baseline run and five totalling 1.4–1.5 seconds in the optimized empty-cache runs. These elapsed times overlap the resource and rendering phases. The same JVM APK measured 11.2 seconds with an empty data root on the startup build before the ART-only Canvas change.

Windows ART supplies `remove`, 64-bit `lseek` and process-local `setenv` for Android libcore. The host creates the package's data directory before ART starts so the Framework can create its `files` and `cache` directories. An uncaught error from an ART Activity's `onCreate` ends the APK process with `APP_CRASHED` and exit 1. Existing ELF and guest admission failures retain their category. The launcher supplies the APK path to the Framework's presented-SDK selection on both backends. On the JVM path, shutdown waits up to 10 seconds after `Boot.run` returns. A stuck JVM exits with `APP_CRASHED` and exit 1.

The public MyAnime v1.9.9 Flutter APK was downloaded from GitHub and matched the published SHA-256 `aef366db96cc893a4628ce0aef7abc0696d0696ad1d15c4abf22d8365b0b8f7e`. With `--vm=jvm --native=restricted --profile=N2 --graphics=d3d11` on the Adreno 8cx Gen 3 and D3D11 driver `30.0.4122.4000`, the updated build presented API 36 and displayed the calendar home after 13.4 seconds. A click opened Settings, confirmed by Win32 client capture. The baseline stayed live 25 seconds after close. The updated process logged the JVM shutdown timeout and exited 1 in 10.2 seconds. [MyAnime v1.9.9](https://github.com/YuanZhe-99/MyAnime/releases/tag/v1.9.9)

In the initial ART retest, `--vm=art --native=restricted --profile=N2 --graphics=d3d11` presented API 36, initialized Impeller OpenGLES, loaded `libmpv.so`, read the APK signing block and completed Activity startup through `SurfaceView.surfaceCreated`. The 400×750 client stayed black during the 300-second observation and closed in 0.9 seconds with exit 0. The log reported the unavailable `java.nio.file` default provider during Framework settings persistence. T03 libcore and failure reporting, T09 restricted JNI, T11 standalone GLES and `TestRealARTRuntimeEmbed` passed on that build.

Win32 close now gives Android Activity teardown up to two seconds while continuing to dispatch graphics and window messages. On the same MyAnime APK, the JVM path ran Flutter's native surface and engine destruction, then exited zero in 1.7 seconds. A thread dump from the original close path showed the non-daemon guest attachment still alive after `Boot.run` returned. The shutdown timeout remains a backstop for apps whose threads outlive Activity destruction.

The ART libcore adapter implements same-volume file rename and replacement through `File.renameTo`. Framework `SharedPreferences` uses this operation to preserve the previous file before writing new values.

On ART, `android.os.Process.myPid()` obtains the Windows process ID through the Android boot library's `Os.getpid()`. The old call to `ProcessHandle` failed during the Flutter notification permission request and also prevented the Framework's uncaught-exception handler from logging the exception. After that fix, Skia still looked for fonts in the host ART boot directory. The guest now starts with `ANDROID_ROOT=/system`, which resolves fonts through the existing read-only mapping.

The final MyAnime run used fresh data on each backend on the same Windows ARM64 machine with N2 and ANGLE D3D11. Win32 client captures show the calendar home, system fonts and the Settings page after a click on both backends. ART first displayed the calendar at 122.9 seconds and exited zero 1.0 second after closing. JVM displayed the calendar at 12.4 seconds and exited zero in 0.8 seconds. This verifies standalone startup, drawing, input and shutdown. Video playback and embedded ART GLES remain outside this run. [MyAnime v1.9.9](https://github.com/YuanZhe-99/MyAnime/releases/tag/v1.9.9)

2026-12-03, same Windows ARM64 host. `test_apk_framework.ps1` passes with the product Framework and loader JARs converted to DEX and the source-owned `hello-java.apk`. ART registers `winapk-bridge.dll`, uses Mac.apk's binary Manifest and ARSC readers, and constructs the launch Activity through an ART `PathClassLoader` with the Framework as parent. It parses resources from a path containing spaces and Chinese characters and catches `FileNotFoundException` for a missing APK. E0 and all 23 ART host tests pass with the new r84 core library registrations.

The original `Boot.run` reached the manifest and stopped at the JVM-specific `PathClassLoader(URL[], ClassLoader)` constructor. The ART bootstrap uses the APK path directly and reached Framework resource initialization. The read-only Windows NIO mapping probe reads the APK signature at a nonaligned offset after the channel closes. ART still needs a supported `java.nio.file` provider for the Framework and application paths that use it. Android's boot libraries lack `java.awt.GraphicsEnvironment`; the existing Canvas uses Java2D. APK lifecycle, frames and embedding are still open. The probe and the bootstrap diagnostic are documented in the [ART fixture guide](../../tests/windows-arm64/art/README.md).

The Windows ARM64 `libjavacrypto.dll` builds from the pinned Conscrypt and BoringSSL sources. `test_apk_framework.ps1` loads the adjacent DLL through ART and verifies the exact SHA-256 digest of `abc` with the `AndroidOpenSSL` provider. The same build passes the E0 VM creation, moving GC and shutdown checks. This probe covers digest initialization and execution. TLS and Android Keystore behavior require separate tests.

The first APK run with Conscrypt installed reached `AndroidKeyStoreProvider.install()`. Using the shared numeric `java.security.Provider` constructor and retaining ART's own AndroidOpenSSL provider let the real `hello-java.apk` enter `MainActivity.onCreate`. Switching the Windows window callbacks to JNI 1.6 removed the observed null-`JNIEnv` crash and the probe reached `onResume`. The Framework continued after `onCreate` threw, so the T03 lifecycle and display gate is open. The logs show missing `java.awt.Font`, SQLite data-directory failure and a `java.nio.file` default-provider failure. An earlier startup failure also hit an ART thread shutdown assertion.

The source-owned `hello-art-lifecycle.apk` separately passed its resource and lifecycle assertions under the real `Boot.run` and Win32 bridge. The APK read its compiled string and logged `lifecycle=onCreate-return` followed by `lifecycle=onResume` on the same Activity. It leaves content creation to the Framework's default decor. The fixed-time diagnostic stopped the open process after 120 seconds, so that run supplies lifecycle evidence only.

`test_win32_frames.ps1` passes with the ART interpreter and existing Win32 presenter. The standalone window returned client RGB `2468ac` and closed. The embedded fixture returned RGBA `2468acff` and `ac6824ff`, resized from 160×120 to 240×180 over the command pipe and stopped through the same pipe. Both loops returned and their processes exited zero. T03's Canvas widgets, application input and front-end reattachment remain open.

`test_skia_raster.ps1` loads the product's ARM64 Skiko DLL in ART after enabling JNI 1.8 admission on Windows. The native Skia raster surface returns the expected ARGB value `ff2468ac` for all 16 pixels and the process exits zero. E0 passes with the same runtime DLL. The probe uses an explicit native load path. Framework Canvas, text, GLES and Vulkan are outside this raster result.

The expanded raster probe also uses the Windows Skiko font manager to resolve Segoe UI and draws `ART` at 20 pixels. Readback confirms visible white glyphs inside the expected region and preserves the blue background outside it. This verifies the native font and raster operations used by a future Canvas implementation.

The opt-in Framework `Canvas` now uses Skia for a solid filled rectangle on a mutable `ARGB_8888` bitmap. `test_framework_canvas.ps1` checks all 96 foreground and background pixels under native ART, detaches the raster and exits zero. The same linked ART build passes E0. The existing Win32 presenter probe is separate. View frames, `Canvas` text and transforms, and interactive APK acceptance remain open.

An expanded `test_framework_canvas.ps1` run checks native Skia translation, rectangular intersection, drawing into a disjoint clip, transform and clip restoration, and visible default-font `Canvas.drawText` glyphs with their bounds. It exits zero on ARM64 ART. Rotation, scale, text layout and general Paint modes remain outside this fixture. Vulkan validation is deferred for this ART backend increment.

The `hello-art-view.apk` fixture runs an application `View` through the existing Framework. The embedded probe read the expected center pixel `ac6824ff` at 400×800 and dispatched pointer down and up through the actual pipe to the Activity. Counting ART draws in the Framework's present-elision logic allowed the green `119933ff` redraw to reach shared memory. After resize to 480×620, the new frame retained the green pixel. The first stop exposed an FLS callback assertion during VM shutdown. Suppressing the key-release callback once ART begins Windows thread teardown let `Boot.run` return and the APK process exit zero. The product Java suite also passed all 43 checks. The separate E0 probe still requires and reports the return of `DestroyJavaVM`.

The embedded acceptance runner continued reading pipe events during stop. The complete run passed pointer, pixel, resize and process-exit checks in one process. The same APK also responds to Win32 pointer messages in a standalone window, changing its client pixel to RGB `119933` before exiting zero on close. Local evidence is in the `frame.json` and `run/receipt.json` files under `build/art-study/art-view-embed-010/` and `build/art-study/art-view-standalone-001/`.

The experimental product entry `winapk run --vm=art` also opens the View APK in a standalone window and publishes 200×280 pixels. `TestRealARTRuntimeEmbed` exercises the same product entry through Go `Runtime.Launch`. It checks the reattachment API, frame continuity after pointer input and resize, visible responses to committed `界` and Back, and exit code zero after stop. Windows retains the pipe's pinned `OVERLAPPED` buffer until connect completes or cancellation is observed. The launcher keeps reusable ART inputs under a content-keyed code directory because the VM can hold the APK and Framework files open until process exit.

`test_guest_jni_art.ps1` exercises the existing Windows N1 ELF/JNI bridge with ART and the source-owned T09 APK. The probe verifies one `JNI_OnLoad` after two requests, explicitly registered and export-bound results of 1 and 43, a nested Java callback and rejection of an unadmitted library. The product entry routes library requests from the main APK loader to the same bridge. The ART build uses a slash-prefixed path for `ApplicationInfo.nativeLibraryDir` so Android's absolute-path check accepts it. The native bridge resolves library names against its admitted list and checks absolute requests against the staged APK directory.

On Windows 11 ARM64 build 26300, the ordinary T09 APK reports `native.value=43 checks=PASS matrix=PASS` through the product ART entry. The matrix verifies `System` and `Runtime` library calls by name and by admitted absolute path, late export binding, explicit JNI registration, a Java exception round trip and a guest worker attached to ART. It detects `JNI_OnLoad` version refusal, a missing library and an unrelated absolute path. Starting T09 with native disabled returns exit 64 before ART startup.

T11 passes through the product ART entry with N2 and the bundled ARM64 ANGLE `libEGL.dll`, `libGLESv2.dll` and D3D compiler. The renderer reports Qualcomm Adreno 8cx Gen 3, D3D11 driver `30.0.4122.4000`, and maximum GLES 3.0. The fixture verifies the center pixel of a blended triangle at 360×720, `EGL_BAD_SURFACE` when minimized, a restored 360×720 readback and a 424×752 readback after EGL surface recreation. EGL tears down and the process exits zero. An explicit Vulkan selection exits 64 before ART starts. On this resize, crossing a Framework resource threshold synchronously rebuilt the resource index on the Activity thread in about 38 seconds. The test allows 90 seconds for that rebuild and keeps the exact pixel and extent assertions. Embedded ART GLES and arbitrary N2 engines remain outside this result.

The frontend handoff build uses product version `0.1.7`, Mac.apk `93c0351`, Go `1.27.4`, and MyGo `v0.10.0`. `check-requirements.ps1`, `build.ps1 -Component All`, `test.ps1 -Suite Host`, `test.ps1 -Suite ApkJni`, ART CTest (23/23), the E0 moving-GC probe and `TestRealARTRuntimeEmbed` pass on Windows ARM64. The ART link uses 216 runtime translation units with zero unresolved symbols. The host build checks ARM64 PE files and the fixture build checks AArch64 guest ELF files. The frontend receives `winapk.exe`, the adjacent bridge, resources and matching `bin/art` bundle from this build.

G0 through G3 retain their previously documented `PASS` status for the JVM-based product. The separate ART launch, embedded Java fixture and restricted N1 APK matrix pass. G4 remains `BLOCKED` by the missing vendor ARM64 Vulkan ICD. ART Vulkan runtime tests, G5, the release layer D and the macOS regression run are `NOT_RUN` for this handoff.

The workspace build is in `build/windows-arm64/bin/`. Keep `art/`, `angle/`, `guest/`, `skia/` and `tools/` beside `winapk.exe` and its DLLs. `stage_winapk_art.ps1` builds this layout from the matching runtime and Framework inputs. Local logs from the T09 and T11 acceptance suite are under `build/windows-arm64/test-data/logs/`. [Build and fixture commands](../../tests/windows-arm64/art/README.md)

## ART in the front end

2026-12-10, Windows 11 ARM64 build 26300, Snapdragon Compute Platform, own Java runtime 21.0.13.1. The front end built from this tree (Go 1.27.4, MyGo v0.10.0) ran against the handoff build of `f32b29f` in `build/windows-arm64/bin/` through `WINAPK_CLI`, with its own settings and App data folders. `hello-art-view.apk` was added with Add APK… and set to ART (experimental) in its details, which saved `"vm": "art"` in its library entry. Colors are screen pixels inside the pane or window.

| Check | Status | Evidence |
|---|---|---|
| ART launch | PASS | The pane started `winapk run … --native=off --graphics=off --size 412x915 --vm=art`, and its header read Running · ART |
| First frame | PASS | 53 seconds after start under the ART interpreter, which was created after 0.3 seconds. The pane showed `#ac6824` on `#2468ac` |
| Click | PASS | A tap in the pane turned the center `#119933` |
| Typing `界` | PASS | The committed text turned the center `#cc7711` |
| Back | PASS | The pane's Back button and Esc in the main window turned it `#9132b0`; the log shows `keyCode=4` |
| Resize | PASS | Phone to Tablet 1024×640: the previous frame stayed letterboxed until the 1024×640 frame came about 37 seconds later. The change to landscape rebuilt the Framework resource index in 36.5 seconds, as in T11 |
| Its own window and back | PASS | `Reattach` both ways kept the same process. In its own window a tap gave green and Esc purple; back in the pane a tap and `界` still changed the frame |
| Stop | PASS | The pane showed Stopped with Open again; both ART runs exited with code 0 |
| Back to Java | PASS | Choosing Java removed `vm` from the entry. The next launch sent `--graphics=auto` without `--vm`, created the JVM, showed its first frame after 3.3 seconds, turned green on a tap and exited with code 0 |

The run found one front-end defect. After the app moved from its own window back to a pane, the pane's first build had no measured room, and the frame showed at a stand-in scale until the app drew again. The pane now asks for one more build. `TestPaneFrameSizedOnFirstShow` fails without that build, and the rebuilt front end showed the frame at full size straight away on the same machine, in a second ART run started at Tablet size (first frame after 65 seconds). Frames are copied into buffers the interface owns before `Window.Update`; `TestFramesShowTheNewestCopy` fails when the runtime's reused buffer is shown directly. `TestRealARTRuntimeEmbed` passed again with this tree in 97 seconds.

At stop, ART logs shutdown warnings (a thread not detached, a daemon thread not suspended, a condition variable with one waiter), and the process still exits with code 0. Each line appears twice in the app's log on both backends, as before this change. Not covered: resizing an app's own window by its edge (a drag at its corner reached the surface as a tap), ART embedded GLES, ART with guest native code from the front end, a real ART refusal shown in the front end (covered by `TestFailedARTReopensOnJava` against a stand-in runtime), Vulkan and G5. G4 stays `BLOCKED`; ART Vulkan, G5, layer D and the macOS regression are `NOT_RUN`.

## MyGo 1.0 front end

2026-12-10, Windows 11 ARM64 build 26300, Snapdragon Compute Platform, Adreno 8cx Gen 3, own Java runtime 21.0.13.1. The front end moved to MyGo v1.0.0-beta.10 (Go 1.27.5, Mac.apk `86d4005`), was built with `go tool mygo build` as an ARM64 PE (`AA64`), and ran against `build/windows-arm64/bin/winapk.exe` through `WINAPK_CLI`, with its own settings and App data folders. The only app was `hello-art-view.apk`.

| Check | Status | Evidence |
|---|---|---|
| Home and Add an app | PASS | Home listed the app; an APK named on the command line opened Add an app, and Add to library added it |
| Java pane | PASS | Open showed the fixture's frame at the pane's scale at Tablet 1024 × 640; a tap turned it green; Rotate turned it |
| Its own window and back | PASS | Open in its own window, then Back to the main window, returned it to the pane at full scale |
| Split and details | PASS | Split right with Home kept the focus border; Advanced wrote the ART and Java choices through, with Graphics greyed out under ART |
| ART pane | PASS | Chosen in Advanced; the pane read Running · ART, the first frame came about 55 seconds after launch, and a tap turned it green |
| Settings | PASS | General, Runtime and About rendered (logo, the Java runtime found); the search filtered the pages and kept the focus; the dark theme repainted every view; Esc closed the sheet |
| Diagnostics | PASS | This PC laid out in three columns with Vulkan across two; App logs showed the run, and Errors and warnings only filtered it; moved into its own window and back, it kept its page and filter |
| Remove app | PASS | The confirmation switched between keeping and deleting app data; removing with Delete took the app and its data out of the test App data folder |

The run found one regression from the port. App logs opened with no app chosen showed the first app's run, but its toolbar (Copy log, Save for a bug report…) stayed disabled: the fallback was written into the model only while the log below it was being built, after the toolbar had read it, and MyGo 1.0 does not make a view again for writes made while building. The app and run shown are now worked out without writing the model (`diagShown`); `TestAppLogsToolbarFollowsShownRun` fails without that. Once, after choosing Change how … opens…, the main window showed no content; two retries of the same steps in new instances, one started the same way from the command line, showed the details, and nothing was logged. The menu of Open's ▾ is the system's, which shows the label alone, so the design's subtitles and Default mark do not show; MyGo v0.11.1 did the same. In Tablet portrait an app's own window opens at the app's screen size, taller than this screen, with its caption above the top edge; this move did not change window sizes. Not covered: Copy version and Copy log on the system clipboard, a real ART refusal, guest native code, Vulkan and G5. G4 stays `BLOCKED`; G5, layer D and the macOS regression are `NOT_RUN`.

## Runtime window hand-off and MyAnime acceptance

2026-12-10, Windows 11 ARM64 build 26300.9974, Snapdragon Compute Platform, Qualcomm Adreno 8cx Gen 3 (D3D11 driver `30.0.4122.4000`, Dozen Vulkan 1.2.359), own Java runtime 21.0.13.1. Product `0.1.7`, Mac.apk `86d4005`, Go `1.27.5`, MyGo `v1.0.0-beta.10`, built as ARM64 PE (`0xAA64`) and connected via `WINAPK_CLI` to the `982c629` build in `build/windows-arm64/bin/` with isolated test settings and App data folders. `LaunchSpec.RuntimeWindow` and the explicit Open in runtime window entry (`winapk run` without `--embed`, `CREATE_NO_WINDOW`, `WinApkAppWindow` visibility/`stderr` state tracking, `WM_CLOSE` stop and `Process.Focus`) were added so the front end can drive the verified ART + N2 + ANGLE D3D11 standalone path while keeping N2 restricted native code user-selected.

| Check | Status | Evidence |
|---|---|---|
| `hello-art-view.apk` ART pane, input, rotate and resize | PASS | `--embed … --native=off --graphics=off --size 412x915 --vm=art`; first frame `#AC6824` on `#2468AC` at 18.4 s (Running · ART); tap `#119933`; committed `界` `#CC7711`; Back `#9132B0`; rotate to landscape in 12.4 s (`298×666` → `912×410`); Tablet `1024 × 640` resize in 13.6 s (`416×666`) |
| `hello-art-view.apk` bidirectional Reattach, Stop and Java switch | PASS | Pane ↔ MyGo standalone window kept the same `winapk.exe` PID (`16416`) both ways; tap turned green in its own window and `界` turned `#CC7711` back in the pane; Stop exited 0 in 2.4 s (Stopped / Open again); switching back to Java cleared `vm`, ran `--graphics=auto` (first frame 4.1 s, tap green, exit 0) |
| Real ART launch refusal and manual switch to Java | PASS | `hello-jni.apk` on ART embedded (`--graphics=off --profile=N2`) refused in 0.4 s (exit 64, `APK_UNSUPPORTED`); the pane showed plain words with Use Java & reopen and no raw category; Diagnostics showed `APK_UNSUPPORTED`, `exit 64 · ART` and the refusal log; clicking Use Java & reopen cleared `vm`, ran JVM `matrix=PASS` and exited 0 |
| MyAnime v1.9.9 CLI baseline (`982c629`) | PASS | Original GitHub Release APK (SHA-256 `aef366db…b8f7e`), `--vm=art --native=restricted --profile=N2 --graphics=d3d11` (`400×750`): cold first frame 21.8 s (peak 700.8 MiB), warm 11.7 s (peak 703.9 MiB); JVM cold 10.3 s; all rendered calendar home, system fonts and Settings after tap, exiting 0 in 0.7–1.1 s |
| MyAnime v1.9.9 ART runtime window via front end | PASS | Added with user-selected Restricted N2, set ART + Direct3D 11, launched via Open in runtime window (`--native=restricted --graphics=d3d11 --size 412x915 --vm=art --profile=N2`, no `--embed`); cold calendar first frame 20.7 s, fonts and Settings click verified, Win32 close exited 0 in 1.0 s, Diagnostics captured full logs; warm run 11.5 s, stopped from front end (`WM_CLOSE`) exiting 0 in 1.5 s with UI returning to Stopped |
| MyAnime v1.9.9 JVM runtime window regression | PASS | Switched back to Java in Details, launched via Open in runtime window (`--native=restricted --graphics=d3d11 --size 412x915 --profile=N2`, no `--vm=art`, no `--embed`); calendar first frame 9.0 s, fonts and Settings click verified, Win32 close exited 0 in 0.6 s |
| Go, MyGo and embed suites | PASS | `gofmt`, `go vet`, `go test` (including `CGO_ENABLED=0`), `mygo vet`, `mygo i18n check` (429 messages), `checkdocs`, `TestRealARTRuntimeEmbed` (30.9 s) and `TestRealRuntimeEmbed` (19.7 s) passed |

Spawning `winapk.exe` previously used `HideWindow: true` (`STARTF_USESHOWWINDOW` / `SW_HIDE`), which caused Windows to suppress the runtime's first `ShowWindow` in standalone mode; switching `hideConsole` to `CREATE_NO_WINDOW` fixed it while keeping the console hidden. During the pre-change `hello-jni.apk` refusal check, the known intermittent MyGo `v1.0.0-beta.10` partial-repaint glitch after a native popup menu occurred once (only dirty regions painted while controls remained active via UIA); it did not recur in the post-change rerun or the MyAnime runs. Out of scope for this round: ART embedded GLES, MyAnime video/WebView, guest Vulkan/G4 (`BLOCKED`), G5 (`NOT_RUN`), layer D (`NOT_RUN`) and macOS regression (`NOT_RUN`).

## Integrated ART runtime packaging

2026-12-11, Windows 11 ARM64 build 26300, Snapdragon Compute Platform, Adreno 8cx Gen 3, JDK 21.0.13.0.2 (`WINAPK_JAVA_HOME`), clang-cl 22.1.3, MSVC 14.51.36231, Go `1.27.5`, MyGo `v1.0.0-beta.11`, Mac.apk `86d4005`. The ARM64 Android 13 r84 ART runtime moved from standalone manual staging into the product build (`build.ps1 -Component Art` / `-Component All`), `stage-app-resources.ps1`, `package.ps1` and GitHub Actions CI, using pure-Go `tools/artprep` to fetch and verify AOSP r84 (`tests/windows-arm64/art/aosp-tree-sha256.json`), `art-darwin` (`763fab2`) and Android 33 SDK ext4/APEX boot inputs on demand without WSL, Python or `debugfs`.

| Check | Status | Evidence |
|---|---|---|
| `tools/artprep` pure-Go extraction and source prep | PASS | Extracted all 13 locked SDK 33 APEX files directly from `system.img` (`ext4`) with matching SHA-256; fetched and verified all 18 required AOSP r84 projects + 34 pre-Darwin hashes and applied `r84-windows.patch` cleanly on native NTFS; `go test ./tools/artprep` passed (CGO and `CGO_ENABLED=0`) |
| `build.ps1 -Component Art` and `-Component All` | PASS | Built 5 Release ARM64 ART DLLs (`libart-link-probe.dll`, `libicu_jni.dll`, `libjavacore.dll`, `libjavacrypto.dll`, `libopenjdk.dll`), passed 23/23 host CTests and E0 moving-GC probe, converted `framework.jar` via D8, shared `bin/skia/skiko-windows-arm64.dll` (saving 22.2 MB) and mirrored into Debug and Release host outputs |
| `test.ps1 -Suite Host`, `Native`, `Bionic`, `Jni`, `DexJob`, `ArtGuest` | PASS | `T01.art.inventory` (`files=True`, 18 ARM64 PEs), all `T03.art.*` / `T09.art.*` / `T11.art-d3d11` checks, and `TestRealARTRuntimeEmbed` (32.5 s) passed |
| NSIS installer and Bundle ZIP (`T14.package.*`) | PASS | `mygo build -platform windows/arm64` produced `windows-arm64-apk-setup-*.exe` (73.3 MB); `package.ps1 -Target Bundle` produced 113.4 MB ZIP with 143 payload files and 16 ARM64 PEs; `T14.package.art` launched `hello-art-view.apk` from an unpacked Chinese Unicode directory with no Java installed, rendered a 100% nonzero bitmap frame and exited 0 |

The first `T14.package.art` run caught a Release-only UCRT defect: Release `winapk.exe` and `libicu_jni.dll`/`libjavacore.dll` share `ucrtbase.dll`, whose cached `_wdupenv_s` environment did not reflect `SetEnvironmentVariableW(L"ANDROID_I18N_ROOT", ...)`. Updating `run.cpp` (`SetProcessEnv` calls both `SetEnvironmentVariableW` and `_wputenv_s`) and switching `icu_jni_entry_windows.cpp` and `javacore_entry_windows.cpp` to `GetEnvironmentVariableW` resolved it, verified by `T14.package.art`, `ArtGuest` and `TestRealARTRuntimeEmbed`. The first GitHub Actions CI run of headless `TestRealARTRuntimeEmbed` (workspace on `D:`, `t.TempDir()` on `C:`) caught a cross-drive defect: Android's `AndroidDataFiles.generateIcuDataPath()` joins `ANDROID_DATA`, `ANDROID_TZDATA_ROOT` and `ANDROID_I18N_ROOT` with `:`, causing `ICUBinary` to split drive letters (`D:`) when the runtime and app data live on different drives. Adding `StageArtInputs` in `run.cpp` (colon-free relative paths on the same drive, content-hashed `.art-inputs-<hash>` staging of the 6 ICU/tzdata data files under the app data root across drives, and `ANDROID_DATA=../../android`) resolved it, verified on both `W:` → `C:` and real `C:` → `D:` cross-drive runs (`TestRealARTRuntimeEmbed`, 37.4 s). Guest Vulkan / G4 stays `BLOCKED` on this GPU's translated Dozen Vulkan driver; macOS regression is `NOT_RUN`.

## Out-of-the-box ART in panes, diagnostics and dependency guidance

2026-12-11, Windows 11 ARM64 build 26300.9974, Snapdragon Compute Platform, Qualcomm Adreno 8cx Gen 3 (D3D11 driver `30.0.4122.4000`, Dozen Vulkan 1.2.359), Go `1.27.5`, MyGo `v1.0.0-beta.11`, Mac.apk `86d4005`.

| Check | Status | Evidence |
|---|---|---|
| Embedded ART + N2 + ANGLE D3D11 (`TestRealARTGuestGLESEmbed`) | PASS | `hello-guest-gles.apk` launched with `--embed --vm=art --native=restricted --profile=N2 --graphics=d3d11` (`22.2 s`): `backend=gles-d3d11`, 360×720 shared-memory RGBA8 blended pixel matched, `Reattach` succeeded both ways, clean `Stop` exited 0 |
| `winapk doctor` ART inventory and `run --vm=art --graphics=auto` | PASS | `test.ps1 -Suite Host` (37/37 PASS, `T01.art.inventory files=True base=android-13.0.0_r84 missing=0`) and `-Suite ArtGuest` (12/12 PASS, including `T09.art.opt-in` and `T11.art.backend-refusal` for explicit Vulkan) |
| Front-end Diagnostics, Settings, VC++ check and ART recovery | PASS | `go test ./...` and `CGO_ENABLED=0 go test ./...`, `TestARTOutOfBoxPaneDiagnosticsSettingsAndRecovery` (plus screenshot inspection of the 6-card Diagnostics grid, Settings › Runtime ART section, ART refusal recovery card and VC++ ARM64 banner), `mygo vet`, `mygo i18n check -generated` (469 messages) and `checkdocs` |

Visual inspection of the rendered ART Vulkan refusal card caught button overflow at 420 pt width; widening the recovery card to 480 pt with row wrapping resolved it (re-verified by screenshot). Guest Vulkan / G4 stays `BLOCKED` on this GPU's translated Dozen driver; G5 second-device replication and macOS regression remain `NOT_RUN`.

## ART startup, raster canvas and live resize optimization

2026-12-11, Windows 11 ARM64 build 26300.9974, Snapdragon Compute Platform, Qualcomm Adreno 8cx Gen 3 (D3D11 driver `30.0.4122.4000`, Dozen Vulkan 1.2.359), Go `1.27.5`, MyGo `v1.0.0-beta.11`, Mac.apk `86d4005`.

| Check | Status | Evidence |
|---|---|---|
| Framework reference index disk cache (`fw-*.idx`), `ArscReader` hot-path & ART GC tuning | PASS | Warm ART boot dropped from `9.89 s` to `2.82 s` (`hello-guest-gles.apk`, `T11: PASS`) and `2.88 s` (`hello-art-view.apk`), with `framework resource table` replayed from disk cache in `355 ms` (was `~7.5 s`); cold boot dropped from `21.54 s` to `15.13 s`; uncached bucket-crossing `fwview` rebuild dropped from `11.7–12.6 s` to `5.05 s` (and `0.87–0.90 s` cached); `test.ps1 -Suite Host` (37/37 PASS) and `-Suite ArtGuest` (12/12 PASS, including `T03.art.framework-cache`) |
| Native ARM64 `ArtRasterCanvas` clipped-rect sync & font cache | PASS | `hello-art-view.apk` first 400×800 frame dropped from `3.06 s` to `~230 ms` (`< 5 ms` steady-state); `TestRealARTRuntimeEmbed` (cold boot + draw + pointer + burst resize `(440,660)→(460,640)→(480,620)` + IME + Back + Stop) dropped from `40.76 s` to `22.77 s` |
| Debounced live resize, `embed.cpp` coalescing, `WM_ENTERSIZEMOVE`/`WM_EXITSIZEMOVE` & Resizing overlay | PASS | `TestLiveResizeDebounceAndOverlay` (plus visual inspection of `resizing-overlay.png` confirming translucent scrim and centered spinner card without unmounting `ui.Image`), `TestRealARTGuestGLESEmbed` (`17.19 s`), `TestRealRuntimeEmbed` (`24.00 s`), `go test ./...`, `CGO_ENABLED=0 go test ./...`, `mygo vet`, `mygo i18n check -generated` (471 messages) and `checkdocs` |

ART continues to run AOSP's C++ switch interpreter (`-Xint -Xusejit:false`); porting ARM64 `nterp` / JIT remains a separate future runtime milestone because it requires the quick-code ABI, Windows SEH unwind metadata and W^X/CFG code-cache integration while keeping `x18` and `TPIDR_EL0` untouched. Guest Vulkan / G4 stays `BLOCKED` on this GPU's translated Dozen driver; G5 second-device replication and macOS regression remain `NOT_RUN`.
