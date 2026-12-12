# Windows ARM64 and x64 ART runtime

For x64, use `scripts/windows/build.ps1 -Arch x64 -Component Art` after Java,
then `scripts/windows/test-art-x64.ps1` after Host, FrameworkRes, Fixtures and Skia.
See the [x64 matrix](../../../doc/en-us/development.md) for diagnostic runs on ARM64.
The x64 target uses native Win64 JNI and CPU drawing without guest execution.
The ARM64 guest integration and manual development recipes follow below.

The bundled experimental Android 13 (`r84`) ART interpreter runs one VM per Windows ARM64 process,
with SemiSpace moving GC (`-Xgc:SS`), no boot image, no JIT and no read barrier, keeping Windows
`x18` and `TPIDR_EL0` untouched. It is integrated into the product build (`build.ps1 -Component
Art`), bundled under `bin/art/` in releases, and runnable via `winapk run --vm=art` or the MyGo
front end (in panes, MyGo windows and standalone runtime windows, including N1 JNI and N2 + ANGLE
D3D11) without Java installed. Standalone semantic and probe workflows remain available below for
focused ART development. [Project plan](../../../PLAN.md) · [ADR-0006](../../../doc/en-us/decisions.md#adr-0006-bundled-arm64-android-13-r84-art-runtime---vmart-alongside-jvm)

## Build inputs

- Use art-darwin at `763fab2`. Its `sources.lock.json` identifies the public AOSP Gitiles projects and revisions. Fetch each revision from `<remote>/+archive/<revision>.tar.gz` and name the file after the project with `/` replaced by `-`. The archive hashes are in `aosp-archive-sha256.json`. [art-darwin](https://github.com/tiann/art-darwin/tree/763fab2)
- Use the public Android ARM64 API 33 SDK image `system-images;android-33;default;arm64-v8a`, revision 2, build `TE1A.220922.034/10940250`. Its ZIP SHA-256 is `55ba9a20d473dd5351c77342016956342c40375f3e073b65a43dc9db13ccc5c6`. The extraction scripts and `sdk33-runtime.sha256.json` describe the seven boot JARs and six data files used here. [SDK image ZIP](https://dl.google.com/android/repository/sys-img/android/arm64-v8a-33_r02.zip)
- Use ARM64 Visual Studio clang-cl and LLVM tools, CMake, Ninja, ARM64 OpenJDK 21 and D8 from Android SDK Build Tools 36.0.0. Use a case-sensitive filesystem for source extraction. For example, a Linux filesystem exposed to Windows through WSL works for the build inputs. The ART process itself runs on Windows.

The upstream source files retain their original notices. The AOSP ART files are Apache-2.0 and libcore includes GPL with the Classpath Exception. Refer to each public source archive for its license and notices. Generated text headers and the two ARM64 assembly leaves derive from the locked public sources. The APK, JAR, DEX and PE outputs live in the build directory. [Upstream provenance](https://github.com/tiann/art-darwin/blob/763fab2/docs/SOURCES.md)

## Integrated product build (default)

ART is built and bundled automatically as part of the standard product build and release packages
(sharing `bin/skia/skiko-windows-arm64.dll` with the product runtime). No WSL, Python, `debugfs`,
or manual `bin/art/` staging is required. `tools/artprep` fetches and SHA-256-verifies the locked
public AOSP r84 archives (`aosp-tree-sha256.json`), `art-darwin` (`763fab2`), and Android 33 SDK
ext4/APEX boot inputs (`sdk33-runtime.sha256.json`) on demand into git-ignored
`build/windows-arm64/deps/art/`:

```powershell
.\scripts\windows\build.ps1 -Component All            # includes Java, Skia, Art, Host, ...
.\scripts\windows\build.ps1 -Component Art            # rebuild/verify bin/art only
.\scripts\windows\build.ps1 -Configuration Release -Component Host
```

The manual WSL/Python commands below remain available for standalone fixture experiments.

## Rebuild (standalone fixture workflow)

Run source preparation on a case-sensitive filesystem and use an unused destination path. `materialize_public_r84.py` checks all the archive hashes, applies the two high-heap patches and checks the 34 pre-Darwin file hashes. Then apply the Windows patch.

```sh
python3 -B "$recipe/materialize_public_r84.py" "$upstream" "$archives" \
  "$recipe/aosp-archive-sha256.json" "$aosp"
git -C "$aosp" apply "$recipe/r84-windows.patch"
```

Verify the SDK archive SHA-256, then unpack it. Pass its raw `system.img` to the partition extractor. The next two steps require `debugfs` from e2fsprogs and `unzip`.

```sh
python3 "$recipe/extract_sdk33_system.py" "$sdkImage/arm64-v8a/system.img" "$work/system.ext4"
sh "$recipe/extract_sdk33_apex.sh" "$work/system.ext4" "$work/apex"
python3 "$recipe/extract_sdk33_runtime.py" "$work/apex" "$runtimeInputs"
```

From a Windows ARM64 developer PowerShell, with CMake and Ninja on `PATH`, pass the patched source root, the pinned art-darwin checkout, the extracted boot input directory with its `receipt.json`, the JDK root and D8 JAR. The script rebuilds the public E0 DEX, tests its hash, compiles and tests the native host, links the ART DLL and runs E0. Keep the new output directory under `build/`.

```powershell
& "$recipe/build_release.ps1" -AospRoot $aosp -UpstreamRoot $upstream `
    -RuntimeInputs $runtimeInputs -JdkRoot $jdk -D8 $d8 -Output $build
```

## Compare backends

Pass a Windows ARM64 `winapk.exe` with its usual runtime files and the matching Android SDK `android.jar`. The runner compiles each fixture once and feeds that DEX to both VMs. Each fixture gets the DEX hash, backend output and pass result, plus the PE fixture hash where applicable.

```powershell
& "$recipe/test_backends.ps1" -Winapk $winapk -JdkRoot $jdk -D8 $d8 -AndroidJar $androidJar `
    -Probe "$build/host/art_vm_probe.exe" -ArtDll "$build/bin/libart-link-probe.dll" `
    -RuntimeInputs $runtimeInputs -JniDll "$build/host/dex_jni_semantics.dll" -Output $comparison
```

`DexRuntimeSemantics` covers failed class initialization, inherited default dispatch, reflection, reentrant monitoring, wait/notify and worker exit. `DexJniSemantics` checks a promoted local reference, global and weak global references, and byte-array data across an explicit GC request. E0 independently asserts moving GC by comparing its object addresses and collection count. The JNI comparison uses a shared Windows PE fixture. The APK pilot requires a repeatable compatibility benefit and evidence that it can reuse the existing Framework.

The JNI fixture calls `Runtime.getRuntime().gc()` and checks ART's explicit SemiSpace collection log. An earlier run using `System.gc()` returned without an explicit collection. Android 13 libcore schedules the request when finalization has not just run. All three fixture outputs matched after calling `Runtime.gc()` directly. [Android 13 libcore System.java](https://android.googlesource.com/platform/libcore/+/df86e79006af58910105b1ce8b07de65a7eaf931/ojluni/src/main/java/java/lang/System.java)

## Real APK Framework probe

Build the existing product `Java`, `Host`, `FrameworkRes` and `Fixtures` components. Use the actual framework and loader JARs and the generated `hello-java.apk` from that build. The probe DEX-converts those JARs, registers the existing Windows host bridge, reads the APK's binary manifest and resources, and instantiates the manifest's Activity through ART's own `PathClassLoader`. It checks `FileNotFoundException` on a missing APK path containing spaces and Chinese characters, and verifies a known SHA-256 value through AndroidOpenSSL and the native ARM64 Conscrypt DLL.

```powershell
& "$recipe/test_apk_framework.ps1" -JdkRoot $jdk -D8 $d8 -RuntimeInputs $runtimeInputs `
    -FrameworkJar "$product/lib/android-framework.jar" -LoaderJar "$product/lib/macapk-loader.jar" `
    -Probe "$build/host/art_vm_probe.exe" -ArtDll "$build/bin/libart-link-probe.dll" `
    -Apk $helloJavaApk -HostBridge "$product/bin/winapk-bridge.dll" `
    -FrameworkResourceApk "$product/bin/tools/framework-res.apk" -Output $apkProbe
```

`-ProbeBoot` additionally calls `Boot.run` for startup diagnostics. The Activity construction and resource regression has distinct expected output and does not assert Activity lifecycle or frames.

## Win32 frame probe

Use the same ART probe, Framework DEX archive and product bridge as above. `test_win32_frames.ps1` runs an application-owned pixel pattern through the product presenter. It checks both RGBA8 samples in the shared mapping, sends `resize 240 180`, checks the new frame and sends `stop`. With `-Standalone`, it checks a visible HWND's client pixel using `PrintWindow` before closing the window. Both modes require the Java window loop to return and the process to exit with code zero. This fixture exercises the presenter directly. The APK View drawing, input controls and window reattachment are separate acceptance checks.

`test_skia_raster.ps1` uses the Framework DEX archive and the product's ARM64 Skiko DLL. Skiko's `JNI_OnLoad` requests JNI 1.8, which the Windows ART patch admits. The probe invokes ART's native loader with the explicit absolute PE path, checks the background of a real Skia raster surface, then draws Segoe UI glyphs and checks the foreground pixels and their bounds. Framework Canvas and text layout still require their own Skia integration.

`test_framework_canvas.ps1` uses a Framework JAR and its DEX archive built with the ART raster changes. Place the product's `bin/skia` directory beside the ART runtime DLL. The probe enables `winapk.art.raster` in its own process and checks a solid rectangle, translated intersection clips, save and restore, and default-font text on mutable Android `Bitmap` objects. It detaches the raster before recycling the bitmaps. Text shaping and the remaining Canvas operations require separate coverage.

`test_win32_frames.ps1 -ViewApk` uses the generated `hello-art-view.apk`, the `ApkFrameworkProbe` DEX from `test_apk_framework.ps1` as `-ApkBootDex`, and the staged system resources as `-FrameworkResourceApk`. It waits for the APK's own center pixel, sends a pointer gesture and verifies the changed pixel before and after resize. It then sends `stop` and records the bootstrap return and process exit. With `-Standalone`, it reads the client pixel from the APK's window, clicks via Win32 messages and waits for the changed pixel and clean window close. In-app text input and frontend reattachment need separate checks.

## Experimental product launch

Build the product with `scripts/windows/build.ps1 -Component All`. Convert the resulting Framework and loader JARs with D8 using the locked SDK inputs. Stage the resulting archive with the ART Release build and the product's Skiko files beside `winapk.exe`. The staging command verifies the boot inputs before making the bundle visible.

```powershell
$libraries = @(Get-ChildItem "$runtimeInputs/apex" -Filter '*.jar' -File -Recurse |
    Sort-Object FullName | ForEach-Object { '--lib'; $_.FullName })
$frameworkDex = "$build/framework.dex.zip"
& "$jdk/bin/java.exe" -Xmx2048m -cp $d8 com.android.tools.r8.D8 --release --min-api 33 `
    @libraries --output $frameworkDex "$product/lib/android-framework.jar" "$product/lib/macapk-loader.jar"
& "$recipe/stage_winapk_art.ps1" -ArtBin "$build/bin" -FrameworkDex $frameworkDex `
    -RuntimeInputs $runtimeInputs -SkiaDir "$product/bin/skia" -WinapkBin "$product/bin"
& "$product/bin/winapk.exe" run $helloArtViewApk --vm=art --graphics=off --native=off
```

`winapk run` inspects the APK, caches a verified copy of the APK and Framework DEX under the package's code directory, caches both the config-independent Framework reference index (`fw-<idHash>.idx`) and configuration-sliced views (`fw-*.fv`) under `<data-dir>/fwview/`, and starts ART in-process. The Go client selects this path through `LaunchSpec.VM = VMART`. Both software-rendered APKs (backed by native ARM64 `ArtRasterCanvas` pixel sync) and restricted guest GLES APKs (`--native=restricted --profile=N2 --graphics=d3d11`) share the `--embed` shared-memory frame and duplex pipe transport (with `Resize` coalescing) in panes and MyGo windows as well as standalone runtime windows. The default backend is `jvm`. To run guest libraries, explicitly pass `--native=restricted` and the matching profile; explicit Vulkan under ART fails fast before startup.

Run the Go integration tests on Windows ARM64 after building (`build.ps1 -Component All`). `TestRealARTRuntimeEmbed` uses pixel changes to verify the reattachment API, pointer input, burst resize, Unicode text and Back, then checks that `Stop` exits zero; `TestRealARTGuestGLESEmbed` verifies embedded ART + N2 + ANGLE D3D11 shared-memory RGBA8 rendering and bidirectional `Reattach`.

```powershell
$env:WINAPK_CLI = (Resolve-Path 'build\windows-arm64\bin\winapk.exe').Path
$env:WINAPK_ART_TEST_APK = (Resolve-Path $helloArtViewApk).Path
go test ./internal/winapk -run '^(TestRealARTRuntimeEmbed|TestRealARTGuestGLESEmbed)$' -v -count=1
```

`test_guest_jni_art.ps1` uses the product's `hello-jni.apk`, the product bridge and its adjacent `guest` helpers. It extracts the three T09 ARM64 libraries, records their hashes and calls the existing N1 bridge with the ART app class loader. It checks one-time `JNI_OnLoad`, JNI registration, export binding, nested callbacks and unadmitted-library refusal. With the current product and ART bundle built and staged, `scripts/windows/test.ps1 -Suite ArtGuest` tests T03 libcore operations, Activity startup failure and the JVM shutdown timeout, T09 APK library loading and the T11 standalone ANGLE D3D11 path in a Windows desktop session.

For startup comparisons, run the same APK, backend, data-root configuration and window size. Start with an unused `--data-dir` and repeat with that directory for cache replay. Measure to the first app frame and use `[boot-clock]` lines to time Framework resources and Activity startup. `MACAPK_FWVIEW_DISK_CACHE_VERIFY=1` builds both the ART slice and the complete Framework view and verifies disk replay. It adds work, so run it separately from timings.
