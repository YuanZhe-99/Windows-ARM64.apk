# Development

## Experimental Windows x64 matrices

X0 ART uses the r84 switch interpreter, a Win64 CFG/SEH switch frame (DEX PC in RBX),
four positional JNI register slots and 32 bytes of shadow space. Windows owns GS;
ART uses its existing Windows TLS implementation. Test x64 host CTests and E0 separately
from native hardware acceptance when running under Windows ARM64 emulation.

For a local X0 portable bundle, build the Release host and Java resources as below,
then run `go tool mygo build -platform windows/amd64 -skip-installer` and
`./scripts/windows/package.ps1 -Arch x64 -Target Bundle` from a clean or staged tree.
ANGLE is optional on x64. ART uses the x86_64 SDK 33 image (all 13 hashes match ARM64). Guest helpers and the translator are excluded.
For cross-build inventory only, use `./scripts/windows/test.ps1 -Arch x64 -Suite Package -PackageZip <zip> -InventoryOnly`. This does not execute the payload.

Use native x64 PowerShell, the x64 Visual Studio tools and the AMD64 JDK 21 in
`WINAPK_JAVA_HOME` for X0. Outputs go to `build/windows-x64`; the default remains ARM64.
The generated fixtures are shared; build them serially. X2 requires only VS, Git and the NDK
from the SDK. It downloads hash-checked sources independently of the JVM host.

```powershell
foreach ($part in 'Java','FrameworkRes','Skia','Fixtures','Art','Host') {
    ./scripts/windows/build.ps1 -Arch x64 -Component $part
}
./scripts/windows/test.ps1 -Arch x64 -Suite Host
./scripts/windows/test.ps1 -Arch x64 -Suite Java
./scripts/windows/test-art-x64.ps1

./scripts/windows/build.ps1 -Arch x64 -Component ElfFixtures
./scripts/windows/build-x2.ps1
./scripts/windows/test-x2.ps1
```

Add `-WithJvm` to both X2 scripts for the separate HotSpot five-level reentry and
stale-context check. For a local X0 CLI archive, build `Host` again with
`-Arch x64 -Configuration Release`, then run `package.ps1 -Arch x64 -Target Cli`
from a clean or staged tree and `test.ps1 -Arch x64 -Suite Package -PackageZip <zip>`.
`Angle` and `AngleProbe` builds and `GraphicsHost`, `GraphicsJava`, `HostServices`,
`Audio` and `Agsl` suites take the same `-Arch x64` switch.

On ARM64 use `test-art-x64.ps1 -EmulatedSmoke -Arm64Jdk <ARM64-JDK-21>` after building
the ARM64 CLI as well. The ARM64 CLI translates DEX; the AMD64 JVM and ART execute the
comparisons. Keep the ART build directory for the VM probe. These tests and
`test-x2.ps1 -EmulatedSmoke` are diagnostic only. X2 checks a T05 subset and
T06 refusals. The APK CLI accepts `--guest-abi=x86_64|arm64-v8a` and
`--guest-execution=native|translated`; unavailable combinations fail before launch.
The x64 host supports the JVM and interpreter-only ART. `doctor --json` reports the preferred ABI separately
from active execution (`off`); inactive JIT and fault fields are null.

## Requirements

- The latest Go release, named in `go.mod` (an older Go downloads it automatically). MyGo is a Go
  tool dependency (`go tool mygo …`) at its latest tag.
- A Windows 11 ARM64 machine for every run of the runtime; graphics work needs a desktop session
  and a GPU with an ARM64 Vulkan driver.
- For the runtime: what `build-lock.json` locks. Visual Studio 2026 with the ARM64 C++ tools,
  Clang, CMake and vcpkg components provides clang-cl, MSVC, the Windows SDK, CMake, Ninja and
  vcpkg (none of them on PATH). The JDK is Microsoft OpenJDK 21 for ARM64, installed with
  `winget install --id Microsoft.OpenJDK.21 -e --architecture arm64` (its MSI sets the system
  `JAVA_HOME` and PATH; `WINAPK_JAVA_HOME` overrides it for the build). The Android SDK
  (build-tools 36.0.0, android-36, cmdline-tools) and NDK r30 build the platform resources and
  the fixtures, and the Kotlin fixture uses the kotlinc 2.4.0 that Android Studio bundles (or
  `KOTLIN_HOME`); Android Studio's default location `%LOCALAPPDATA%\Android\Sdk` is found without
  `ANDROID_HOME` (installed with Android Studio or `android sdk install`).
  `scripts/windows/check-requirements.ps1` (run in PowerShell 7, `pwsh`, like all scripts under
  `scripts/windows/`) checks all of it and installs nothing.

## Commands

```bash
gofmt -l cmd internal tools
go vet ./...
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
go tool mygo i18n check
go run ./tools/checkdocs           # doc/en-us and doc/zh-cn mirror each other
```

The runtime's commands are in the next section.

### Integrated ART runtime build and regression

The ARM64 Android 13 r84 ART runtime is integrated directly into `scripts/windows/build.ps1`
(`-Component Art`, included in `-Component All`) and bundled into every NSIS installer, portable
ZIP and signed update archive under `bin/art/` (sharing `bin/skia/skiko-windows-arm64.dll`).
`tools/artprep` fetches and SHA-256-verifies the locked public AOSP r84 archives, `art-darwin`
(`763fab2`) and Android 33 SDK system image boot inputs on demand into git-ignored
`build/windows-arm64/deps/art/` natively on Windows (no WSL, Python or `debugfs` needed, and no
large AOSP/SDK files are ever committed to the repository). The ART build runs all 23 CTest host
checks and the E0 moving-GC probe before staging the 5 Release ARM64 DLLs, 13 verified SDK 33
APEX inputs and D8-converted `framework.jar`. Detailed fixture probes and manual commands remain
in the [ART fixture guide](../../tests/windows-arm64/art/README.md).

`test_apk_framework.ps1` also checks the generated `hello-java.apk` against the actual
Mac.apk framework and loader JARs converted to DEX. It uses the existing Win32 bridge and
checks binary manifest discovery, Activity class construction and resource package parsing.
`test_win32_frames.ps1` uses the same bridge to verify known pixels in a standalone window and
the RGBA8 embed mapping, including the pipe resize and stop commands.

### Local backend package

```powershell
.\scripts\windows\build.ps1 -Component All
.\scripts\windows\build.ps1 -Configuration Release -Component Host
$zip = .\scripts\windows\package.ps1
.\scripts\windows\test.ps1 -Suite Package -PackageZip $zip
```

Release host outputs are isolated from the Debug test binaries. The package consumes existing
artifacts and writes a local CLI ZIP with a SHA-256 inventory, notices and a separate source ZIP.
The source snapshot uses the Git index and omits upstream macOS `.dylib` prebuilts. Rebuild
after source edits before packaging: the inventory pairs a source snapshot with artifact
hashes, but does not prove a reproducible build.
It does not install or publish anything. Both runtimes require the ARM64 Microsoft Visual C++ v14
Redistributable; the default Java runtime (`--vm=jvm`) additionally requires an ARM64 OpenJDK 21
with `java.desktop` (installed privately on demand by the front end, or selected via `--java-home
<absolute-path>` or process-local `WINAPK_JAVA_HOME`), whereas the bundled ART runtime (`--vm=art`)
runs without Java installed.
`Bundle` packages (`-Target Bundle` and `stage-app-resources.ps1`) include private ARM64 ANGLE
(`bin\angle\`), shared Skia (`bin\skia\`), the bundled ARM64 ART runtime (`bin\art\`) and their
license notices (`licenses\ANGLE-LICENSE`, `licenses\ART-*.txt`); `-Target Cli` omits ANGLE unless
`-IncludeAngle` is passed. Every package omits GPU drivers, the Vulkan loader, probes other than
the doctor JAR, and fixture APKs.
Guest Vulkan transfer-clear uses the system loader and remains experimental.
The package test uses a fresh data/profile root, Chinese/space paths and a process-local
Windows-only `PATH`; it does not disable networking system-wide or stand in for a second PC.

## Building and testing the runtime

The Go module ignores `./build` when expanding package wildcards. This generated/download
tree can contain large third-party checkouts; it is not product Go source. Root `cmd`,
`internal`, `locales` and `tools` remain covered by the standard Go commands.

```powershell
.\scripts\windows\check-requirements.ps1
.\scripts\windows\build.ps1 -Component All          # or Java, FrameworkRes, Fixtures, Angle, Skia, Art, Host, NativeProbe, JniProbe
.\scripts\windows\build.ps1 -Component Angle        # builds/verifies private ARM64 ANGLE DLLs (included in All)
.\scripts\windows\build.ps1 -Component Art          # builds/verifies bundled ARM64 ART runtime into bin/art (included in All)
.\scripts\windows\build.ps1 -Component AngleProbe
.\scripts\windows\test.ps1 -Suite GraphicsHost      # host-only; not G4
.\scripts\windows\build.ps1 -Component Host         # after Angle, to enable the Java GLES bridge
.\scripts\windows\test.ps1 -Suite GraphicsJava      # real APK; not guest GLES or G4
.\scripts\windows\test.ps1 -Suite Surface           # one APK; native window lifetime only
.\scripts\windows\test.ps1 -Suite GraphicsGuest     # guest EGL/GLES T11; not guest Vulkan or G4
.\scripts\windows\test.ps1 -Suite VulkanWsi         # guest WSI and transfer-clear T13; not G4
.\scripts\windows\test.ps1 -Suite Host
.\scripts\windows\test.ps1 -Suite HostServices      # P8 NativeOs, clipboard, DirectWrite CJK fonts, /proc
.\scripts\windows\test.ps1 -Suite Audio             # P8 WASAPI NativeAudio & live endpoint rebind
.\scripts\windows\test.ps1 -Suite Agsl              # P8 Skia Direct3D 12 AGSL/RenderEffect (T15)
.\scripts\windows\test.ps1 -Suite EngineN2          # Profile N2 Bionic/NDK engine runtime (T16)
.\scripts\windows\test.ps1 -Suite Java
.\scripts\windows\test.ps1 -Suite Native
.\scripts\windows\test.ps1 -Suite Bionic
.\scripts\windows\test.ps1 -Suite Modules
.\scripts\windows\test.ps1 -Suite Memory
.\scripts\windows\test.ps1 -Suite Io
.\scripts\windows\test.ps1 -Suite Faults
.\scripts\windows\test.ps1 -Suite Format
.\scripts\windows\test.ps1 -Suite Libraries
.\scripts\windows\test.ps1 -Suite Jni
.\scripts\windows\test.ps1 -Suite ApkJni
.\scripts\windows\test.ps1 -Suite ArtGuest          # bundled ART T03/T09/T11 + framework cache & refusals
.\scripts\windows\test.ps1 -Suite DexJob            # active converter cancellation; one non-UI launch
.\build\windows-arm64\bin\native-probe.exe suite .\tests\fixtures\elf\libn0abi.so
.\build\windows-arm64\bin\native-probe.exe sync .\tests\fixtures\elf\libsync.so
.\build\windows-arm64\bin\winapk.exe doctor --json
.\build\windows-arm64\bin\winapk.exe inspect .\tests\fixtures\hello-java.apk --json
.\build\windows-arm64\bin\winapk.exe run .\tests\fixtures\hello-java.apk --native=off
.\build\windows-arm64\bin\winapk.exe run .\tests\fixtures\hello-jni.apk --native=restricted
.\build\windows-arm64\bin\winapk.exe run .\tests\fixtures\hello-art-view.apk --vm=art --native=off --graphics=off
.\build\windows-arm64\bin\winapk.exe run .\tests\fixtures\hello-guest-gles.apk --vm=art --native=restricted --profile=N2 --graphics=d3d11
.\build\windows-arm64\bin\winapk.exe dex .\tests\fixtures\hello-java.apk .\build\classes.jar
```

`-Component Java` builds Mac.apk's Java side into `build/windows-arm64/lib` (see
[port-audit.md](port-audit.md)). `-Component FrameworkRes` builds the platform resource package
`bin/tools/framework-res.apk` once from AOSP's `frameworks/base/core/res` at the tag
`build-lock.json` names, with the SDK's `aapt2` (the recipe of upstream's
`scripts/build_framework_res.sh`). `-Component Fixtures` builds the fixture APKs of
`tests/windows-arm64/apk-fixtures` into `tests/fixtures` (never committed) with the SDK's `aapt2`,
`d8`, `zipalign` and `apksigner`, for `src/**/*.kt` kotlinc (the Kotlin standard library is
dexed in) and, for `jni/*.c`, the NDK's clang; each gets a
`<name>.json` with its build parameters and hashes, and every library is checked to be ELF64
AArch64. `-Component Host` builds `winapk.exe`, `winapk-bridge.dll`, `native-probe.exe`, `jni-probe.exe` and
`winapk-probe.jar` into `build/windows-arm64/bin` with clang-cl in Visual Studio's ARM64 developer
environment, fetching the Vulkan headers, zlib, SQLite and Capstone through vcpkg the first time,
and fails if any PE it makes is not ARM64. `-Component NativeProbe` builds `native-probe.exe` alone
and the guest ELF fixtures of `tests/windows-arm64/guest-elf/fixtures.psd1` into `tests/fixtures/elf`
with the NDK's clang (never committed; hashes in `fixtures.json` there).

`test.ps1 -Suite Host` is fixture T01. `test.ps1 -Suite Java` is G1 (T02, T03, T04 and the `hello-jni`
negative case): it runs the fixtures with `winapk run`, posts clicks, keys, characters, a resize,
minimise, restore and deactivation to the app's window, suspends the UI thread once to check the
UI-call timeout (with upstream's `MACAPK_INJECT_FILE` input driver sending Back), runs a copy from
a Unicode path, and reads the runtime's log; it needs a desktop session and writes its data and logs
to `build/windows-arm64/test-data`. `doctor --present` also opens a small test window to check
Vulkan presentation; without it that check is `not-run`. `test.ps1 -Suite Native` is G2 (T05, T06):
no JVM and no window; it runs `native-probe.exe suite` on each T05 build, `load` on each T06 file
(checking the refusal against `fixtures.psd1`) and `stress`.

`test.ps1 -Suite Bionic` runs the P3 thread foundation (T08) through `native-probe.exe threads`,
not G3: 8/32 simultaneous workers, errno/key/emulated-TLS isolation and destructors, explicit
unsupported cases, then 200 cycles (1600 workers) with empty-registry and handle checks. Each
probe has a 60-second deadline. It also checks the unchanged refusals for ELF TLS, raw syscalls
and platform-reserved registers using the P3 import table. The fixture deliberately uses
`-nostdlib -femulated-tls`; dependencies, other Bionic groups and JNI are not proved
by it. Sources, expected results and binary hashes remain in the fixture recipe/manifest.

The same suite runs `native-probe.exe sync` on `libsync.so`: normal/recursive/error-checking
mutexes, eight-thread contention, signal and broadcast with predicate loops, wait/relock and
busy-destroy protection, stale/copied markers and unsupported attributes. It also runs 200
sync cycles (1600 workers) and checks that timed-wait imports are refused and owned-object
teardown terminates diagnostically. This no-dependency fixture does not enable N1 or JNI;
timed waits/locks and attribute APIs remain unsupported ([native-profiles.md](native-profiles.md)).

`-Suite Modules` runs only T07's compact graph matrix (`native-probe modules`), also included in
`-Suite Bionic`. It validates fixture hashes and ten semantic cases in a single process with a
30-second deadline: rollback, constructor order, weak imports, guest dl API/errors, lookup, reference/pinning and
initializer reentry/concurrency. Use this targeted suite while developing module loading; run
the full runtime regression once the capability is stable, not after every edit.

`-Suite Memory` selects only T08's `memory` command (also included in `Bionic`): four semantic
cases plus a host-state check, and two fatal ownership cases from the same source. It uses
`-fno-builtin` so the tests call the imported wrappers rather than compiler-folded operations;
there is no additional long stress loop.

`-Suite Io` selects only T08's `io` command (also in `Bionic`): four file/time semantic cases,
host-state and manifest checks, plus confirmation of the Unicode-mapped bytes and unchanged
out-of-root junction target. It prepares only ignored test directories below `build/windows-arm64/test-data`.
The probe accepts `io <elf> <android-root>`; no host working-directory or environment change is made.

`-Suite Faults` selects T08's `faults` command (also in `Bionic`): a host SEH-chain case and two
separately terminating guest processes (access violation and trap). It requires a module and
guest virtual address in each fatal diagnostic, exit 3, and no fabricated successful result.
The N0 `Native` regression also exercises the new executable-range registry over its existing
load/unload cycles; no duplicate fault stress suite is added.

`-Suite Format` selects the bounded T08 formatter/log matrix (also in `Bionic`).
`NativeProbe` and `All` build the Android-ABI helper into `bin/guest/libwinapk-bionic.so` and
record its source, exact NDK arguments and hash in `bin/guest/bionic.json`. The suite checks that
hash as well as the fixture's, five cases and exact UTF-8 log bytes. The helper is product code,
not a system libc or generated test fixture; no raw host variadic export is used.

`-Suite Libraries` selects T07's N1 system-library/version/CRT matrix (also in `Bionic`).
Its positive library uses the NDK driver's normal shared-library link, including CRT start files
and libc/libdl/liblog dependencies: no `-nostdlib`, `-nostartfiles`, `-femulated-tls` or disabled
stack protector. This verifies that recorded command and source, not all Android Studio/CMake
configurations or arbitrary NDK output. Three small refusal variants cover an unsupported fork
import, a valid but unknown version name/hash, and a malformed version chain, before constructors.
The single process also checks logical lookup scopes, real finalization and pinned callbacks at
shutdown. `fixtures.json` records the exact normal-link flags; copies staged under ignored
`test-data/n1-libraries` keep each variant's original SONAME without modifying source fixtures.

`-Component JniProbe` builds only `jni-probe.exe`, its Java probe jar, the Android-ABI
JNI/Bionic helpers and the ELF fixture recipes. `-Suite Jni` runs T09's foundation,
not G3: one real ARM64 JVM with `-Xcheck:jni` checks constructor/static/instance/nonvirtual
.../V/A calls, references/strings/arrays, pending exceptions, and normal/daemon worker attachment.
Nine semantic groups share one process, including actual JVM native registration/calls,
persistent/nested entry state and teardown;
five short fatal processes check unsupported JNI, cross-thread environment misuse, guest trap,
access violation and entry into a method registered by a failed JNI hook. Each has a 15-second deadline.
Seven fixture hashes, two helper hashes and the semantic/summary/fatal results make 24 checks.
Warnings from CheckJNI fail the positive run.
The positive run uses `-Xbatch` and checks `T09-compilation.xml` for an installed compilation
of the Java implicit-fault method, rather than assuming a hot loop necessarily ran JIT code.
The JNI helper and core fixture use `-O2 -nostdlib -fno-builtin -fno-stack-protector`;
the core fixture also uses `-femulated-tls` to test the declared TLS model. The separate
library family uses normal NDK API-30 shared-library links, CRT and libc/libdl dependencies
without those special flags. This proves those recipes, not arbitrary NDK APK loading.
The APK JNI fixture also links normally at its manifest's API 30 baseline. Native APK fixture
compilation now takes its API from the manifest rather than assuming API 24 for all fixtures.
The separate `native-probe` remains
JVM-free. Logs and JVM error files stay under ignored `test-data/logs/T09-*` and `hs_err_pid*.log`.
The native group registers six fixed-signature methods and rejects a data address, a non-native
Java method, an oversized slot reservation and a foreign class loader. The JVM then calls the
PE adapters directly, not a host-controlled guest test entry. Teardown verifies real unregistration.
Two additional semantic groups cover explicit JNI library lifecycle and export binding:
dependency-first constructors, root-only/once-only JNI_OnLoad, a root without a hook,
short-name precedence, overloaded-long/Unicode/array-object descriptor names, dependency exports
and explicit-registration precedence. A JVM-only `1bad` declaration remains unresolved despite
a matching export, as required by JNI's ambiguous-escape rule.
Wrong versions, pending exceptions, data-valued hooks and repeated failed loads are refused.
The separate fatal hook case proves that an invalid-version hook cannot leave a usable native binding.

`-Suite ApkJni` runs T09's G3 Activity matrix: off/restricted normal-close launches and one
necessary unsupported-JNI termination launch, plus a ZIP traversal refusal, eight checks total.
The Activity asserts the native result 43, explicit registration, once-only System/Runtime
loads, Android naming, late-class exports and missing/outside-directory refusal. It additionally
checks strings/arrays, long/float/double and instance results, exception propagation/clearing,
dependency-only exports, dependency hook separation, cached bad-version refusal and an attached
guest worker's nested callback. The positive matrix runs with CheckJNI; all launches wait for the
actual first bitmap frame, not a window-focus notification (which need not fire when unfocused).
Use the existing 30-second log deadline: CheckJNI/font drawing can put the first frame near
the old 15-second limit. There is no fixed startup sleep or automatic retry.
The refusal button calls MonitorEnter and must exit 3 with slot 217,
not return a stand-in result. The screenshot is `T09-apk-activity.png`, not a substitute for values.
ZIP traversal is refused before DEX conversion or boot. `hello-jni.json` records source/links,
SONAME arguments and hashes; no broad app sweep or duplicate pressure loop is added.

For the CFG experiment, repeat `Build-Host`'s CMake configure/build arguments in the separate
`build/windows-arm64/native/CFGDebug` directory, keeping Debug/ARM64 and the same output bin,
and add these CMake flags:

```powershell
'-DCMAKE_CXX_FLAGS=/DWIN32 /D_WINDOWS /EHsc /guard:cf'
'-DCMAKE_EXE_LINKER_FLAGS=/guard:cf'
'-DCMAKE_SHARED_LINKER_FLAGS=/guard:cf'
```

Run Host, Java, Native, Bionic, Jni and ApkJni before restoring the ordinary build with
`cmake --build build/windows-arm64/native/Debug --clean-first` in the same ARM64 developer shell.
Because the two build trees share bin, an incremental Host build alone can keep newer CFG
outputs; require CFG=0 in both running-process queries after restoration.
Jni and ApkJni query the running process's CFG policy; the native
registration group also verifies every static PE entry against its live GFID table when CFG is
enabled. Check PE load configuration, not merely the requested compiler flags. This is CFG
verification of the declared profile, not arbitrary guest control-flow safety or a security sandbox.

`winapk run` keeps each app's data under `%LOCALAPPDATA%\Windows-ARM64.apk\Apps` (`--data-dir`
moves it): `android\` is the Android root the app sees (`data\data\<package>`, `sdcard`),
`code\<package>\` its converted code with the cache stamp, `logs\` the JVM's crash logs. The
runtime's log goes to standard error. `winapk dex` is `run`'s conversion step on its own: it
converts an APK's DEX to a jar in a JVM of its own process.

## Running the interface and packaging

```powershell
go run ./cmd/windows-arm64-apk
$env:WINAPK_DEMO = '1'; go run ./cmd/windows-arm64-apk
$env:SCREENSHOT_DIR = 'C:\path\to\dir'; go test ./internal/gui -run TestScreensRender
.\scripts\windows\build.ps1 -Configuration Release -Component Host
.\scripts\windows\stage-app-resources.ps1 -Configuration Release
go tool mygo build -platform windows/arm64
.\scripts\windows\stage-app-resources.ps1 -Clean
$zip = .\scripts\windows\package.ps1
.\scripts\windows\test.ps1 -Suite Package -PackageZip $zip
.\scripts\windows\test.ps1 -Suite Stability
```

`go run ./cmd/windows-arm64-apk` connects to the real `winapk` runtime (`WINAPK_DEMO=1` uses sample
data; `WINAPK_FRESH=1` starts with an empty library and no Java runtime). `TestScreensRender`
renders all 17 `design/` screens in both languages and appearances as PNG. Strings live in
`locales/en.json` and `locales/zh-Hans.json`; after changing them run `go tool mygo generate`.
Running `stage-app-resources.ps1 -Configuration Release` before `go tool mygo build -platform
windows/arm64` (and `-Clean` afterward) embeds the Release `winapk` runtime, `bin/art/`,
`bin/angle/`, `bin/skia/`, `bin/guest/`, `bin/tools/`, Framework JARs and notices into the
per-user NSIS installer. `package.ps1` stages the unified native ARM64 portable bundle
(`Windows-ARM64.apk.exe` plus `bin/winapk.exe`, `bin/art/`, `bin/angle/`, `bin/skia/`,
`bin/guest/`, `bin/tools/`, Framework JARs, notices and source snapshot; `-Target Cli` omits the
front end). `test.ps1 -Suite HostServices`, `Audio`, `Agsl` (`T15`), `EngineN2` (`T16`) and
`ArtGuest` (12 checks covering ART `T03`/`T09`/`T11`, `fw-*.idx`/`fw-*.fv` caching and explicit
refusals) verify P8 services, Profile N2 and bundled ART on physical ARM64 hardware.
`test.ps1 -Suite Stability` (backed by `scripts/windows/test-stability.ps1`) executes T14's 20
cold/warm launches, 100 resize/minimize-restore cycles and endurance sampling (`-EnduranceSeconds
1800` for the 30-minute run), writing `stability-baseline.json`.

## Updating Mac.apk

Mac.apk is a git subtree under `macapk/` that follows the latest upstream `main`:

```bash
git ls-remote https://github.com/kksimp/Mac.apk main
git subtree pull --prefix=macapk https://github.com/kksimp/Mac.apk main --squash
```

The first import uses `git subtree add` with the same arguments. After each merge, re-check the
entry points listed in [upstream.md](upstream.md) and re-run the gates the merged files touch.

## Testing principles

Tests protect product contracts and error-prone logic, preferably table-driven; every fixed bug
gets a regression test. Fixtures are self-built and publishable, each with source, build
parameters, a hash and expected output, and each capability has a positive and a negative case.
Each test names the fixture ID (`T01`…) or gate it covers. Execution, JVM and GPU tests count only
on real ARM64 hardware; results are reported as `PASS`, `FAIL`, `BLOCKED` or `NOT_RUN`.
