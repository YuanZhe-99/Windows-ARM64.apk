# 函数索引

每个 Go 包与运行时模块一行：其职责及应先阅读的声明。声明的文档注释中带有函数说明层（第一句：用途；非平凡时再写输入、
返回值、副作用和说明）。

| 包 / 模块 | 职责 | 从这里开始 |
|---|---|---|
| `cmd/windows-arm64-apk` | 界面的入口，默认连接 `winapk.Runtime`（`WINAPK_DEMO=1` 使用 `winapk.Mock`） | `main` |
| `internal/gui` | 界面（[gui.md](../gui.md)）：主窗口、窗格和组、应用窗口、运行时独立窗口衔接、面板、设置、诊断、每个应用的 Java 或 ART 运行时及其帧交接 | `App`、`New`、`view`、`launch`、`launchAs`、`group`、`showTab`、`frameSlot` |
| `internal/winapk` | ARM64/x64 运行时 ↔ 前端契约：`winapk.exe`、`--embed` 帧/IPC 和独立窗口、按宿主选择 OpenJDK 21、VC++ 和存储目录 | `HostArch`、`decodeReport`、`Client`、`Runtime`、`Process`、`LaunchSpec`、`buildRunArgs`、`Report`、`Report.ReadyFor`、`HasVCRedist`、`APK`、`State`、`InstallJava`、`CopyAPK`、`MoveDataDir`、`Mock` |
| `locales` | 界面的 ARB 目录（en、zh-Hans）及生成的访问函数 | `en.json` |
| `macapk/runtime/platform/windows` | Windows ARM64 和实验性 x64 JVM/ART 宿主：`winapk.exe`（`doctor`、`inspect`、`run`、`dex`）、APK/ARSC/ELF 静态读取器、JVM 和 Vulkan 探测、`windows.cmake`、`vcpkg.json`、`winapk.manifest` | `wmain`、`Run`、`ConvertDex`、`StageCode`、`BuildId`、`InspectApk`、`ResolveResources`、`InspectArm64Elf`、`FindJvm`、`CreateJvm`、`ProbeVulkan` |
| `macapk/runtime/platform/windows/src/bridge` | `winapk-bridge.dll`：Java 宿主 native、窗口/输入/呈现、关窗时销毁 Android Activity、`--embed` 共享内存/管道 IPC（含 Resize 合并）、ART Skia 光栅原生像素同步、SQLite 及进程私有受限客体命名空间 | `winapk_bridge_register`、`winapk_bridge_connect_embed`、`RegisterArtRaster`、`RegisterGuest`、`GuestRuntime`、`Open`、`BindExports`、`RunOnUi`、`RequestActivityClose`、`PresentBitmap` |
| `macapk/runtime/java/com/macapk/loader/GuestNativeLoader.java` | 仅 Windows 的客体调用点服务及应用类导出绑定 hook；宿主/JDK 加载不变 | `loadLibrary`、`load`、`defined`、`bind`、`openNative` |
| `macapk/runtime/guest/loader` | N0/P3 ELF 依赖图、逻辑提供方、导入版本及故障范围；JNI 命名空间执行准入与 X2 仅数据映射（[native-profiles.md](../native-profiles.md)） | `Load`、`LoadTranslated`、`Module::Accessible`、`ModuleSet::Open`、`ModuleSet::FindOwn`、`ModuleSet::Executable`、`BuiltinLibrary`、`GuestFault` |
| `macapk/runtime/guest/bionic` | 宿主线程/TLS、持久宿主线程绑定、同步、内存、文件/时间/dl/日志、客体 CRT 生命周期及 Profile N2 POSIX/数学/epoll/套接字/futex 运行时（`bionic_n2.cpp`、`libwinapk-bionic-n2.so`）（[native-profiles.md](../native-profiles.md)） | `ThreadRuntime`、`ThreadBinding`、`GuestThreadContext`、`N2BionicExtension::Install`、`BionicLibraries::Load`、`vsnprintf` |
| `macapk/runtime/guest/jni` | P4 私有表、含展开/GFID 元数据的静态 PE 入口、持久上下文、供探测及受限 APK 使用的 JNI 库生命周期和导出绑定（[native-profiles.md](../native-profiles.md)） | `JniBridge::OpenLibrary`、`InitializeLibrary`、`JniBridge::BindExports`、`Mangle`、`Register`、`winapk_jni_dispatch` |
| `macapk/runtime/platform/windows/src/native_probe` | `native-probe.exe`：`load`、`suite`（T05）、`stress`、`modules`/`libraries`（T07）、`threads`、`sync`、`memory`、`io`、`faults`、`format`（T08），ABI/生命周期断言 | `wmain`、`RunSuite`、`CallPreserved`、`Stress`、`ProbeBionic`、`ProbeModules`、`ProbeLibraries` |
| `macapk/runtime/platform/windows/src/jni_probe.cpp` | 独立真实 JVM 的 T09 基础及致命边界（单独不是 G3）；隔离 loader、CheckJNI、运行中 CFG/GFID 准入及代理清理 | `wmain`、`Run`、`HostState`、`NativeEntryTargets`、`GuestJniProbe` |
| `scripts/windows` | 宿主/Java/G2/P3/T09/APK/P8/ART/GPU/打包/稳定性构建与测试脚本、原生 APK 依赖配方及运行中进程 CFG 证据；提供 Bionic 定向子集 | `build.ps1`、`test.ps1`、`test-stability.ps1`、`Build-Fixtures`、`Build-Art`、`Build-GuestBionic`、`Build-GuestJni`、`Test-Jni`、`Test-ApkJni`、`Test-ArtGuest`、`Test-HostServices`、`Test-Audio`、`Test-Agsl`、`Test-EngineN2`、`check-requirements.ps1` |
| `tests/windows-arm64/apk-fixtures` | 自有源码的 T03 Java、T04 Kotlin 及 T09/G3 JNI Activity 矩阵、依赖/版本库、嵌套/worker 回调及不支持 JNI 的按钮 | `MainActivity`、`WorkerCallbacks`、`JNI_OnLoad`、`nativeMatrix`、`nativeWorker`、`jni/fixtures.psd1` |
| `tests/windows-arm64/guest-elf` | 客体 ELF 源码：`n0`（T05）、`negative`（T06）、`modules`（T07）、`threads`（T08）、`jni`（T09 基础）；构建参数、依赖及期望结果/拒绝 | `fixtures.psd1`、`root_value`、`t08_case`、`t09_case` |
| `internal/version` | 产品版本 | `Version`、`Older` |
| `tools/checkdocs` | 文档镜像检查 | `main` |
| `tests/windows-x64`、`scripts/windows/build-x2.ps1`、`scripts/windows/test-x2.ps1` | 独立受检内存 Dynarmic 实验、原子操作夹具及可选 HotSpot 重入 | `GuestExecutionBackend`、`MemoryReadCode`、`Call`、`TestAtomics`、`X2Reentry` |
| `tools/artprep` | 纯 Go 按需 ART 输入准备工具：原生 Windows 上完成经校验的 SDK 33 ext4/APEX 启动输入提取（`sdk33`）与 NTFS 安全的 AOSP r84 + `art-darwin` 源码装配（`aosp`），无需 WSL、Python 或 `debugfs` | `main`、`OpenExt4`、`runSDK33`、`runAOSP`、`findSystemExtent` |
| `tests/windows-arm64/art` | 集成 Android 13 r84 ARM64/x64 ART 构建（`build.ps1 -Component Art`）、Windows libcore 文件与环境操作、E0 移动 GC、双后端 DEX 夹具、APK Framework、Win32 呈现、Skia 光栅与客体 JNI 探针（[development.md](../development.md)） | `scripts/windows/test-art-x64.ps1`, `build_release.ps1`、`register_libcore_io_Linux`、`test_backends.ps1`、`test_apk_framework.ps1`、`test_win32_frames.ps1`、`test_skia_raster.ps1`、`test_guest_jni_art.ps1`、`stage_winapk_art.ps1` |
| `macapk/runtime/java/android/graphics/ArtRasterCanvas.java` | 用于可写 ARGB_8888 位图的 Windows ART 实验性 Skia 光栅后备，支持原生 ARM64 裁剪区像素同步与字体缓存 | `Canvas.setBitmap`、`ArtRasterCanvas.drawRect`、`nativeUploadRect`、`nativeReadBackRect`、`Bitmap.artRasterPixels` |
| `macapk/runtime/java/android/os/Process.java` | ART 和 JVM 权限检查及异常报告使用的 Android 进程标识 | `Process.myPid`、`Process.myUid` |
| `macapk/runtime/java/com/macapk/loader/ArscReader.java`、`ResourceIndex.java` | APK 资源解析、Framework 引用索引磁盘缓存（`fw-*.idx`）、按配置选择 Framework 资源视图（`fw-*.fv`）及磁盘缓存读回 | `parseFrameworkIndex`、`parseFrameworkSlice`、`writeFrameworkIndex`、`readFrameworkIndex`、`macapkBuildFwView`、`macapkLoadFwViewFromDisk` |
| `build-lock.json` | 跟随的上游记录及锁定的后端依赖；ANGLE P5a 宿主路径分别验证 | `followed`、`host.angle.hostVerification`、`deferred` |
| `go.mod` | 前端/工具依赖；从 Go 通配符包发现中排除生成的后端下载目录 | `ignore ./build`、`tool`、`require` |
| `scripts/windows/angle-args.gn` | P5a ARM64 ANGLE DLL 配方：Vulkan 与 D3D11、系统 loader，不启用可选软件/WebGPU/OpenCL 后端 | `Build-Angle`、`target_cpu`、`angle_enable_vulkan`、`angle_use_custom_libvulkan` |
| `macapk/runtime/platform/windows/src/angle_probe.cpp` | 可选 T10 宿主 ANGLE 硬件实验、类型化设备标识、shader 回读/resize 及显式后端拒绝；不是 Java/客体 GLES | `Probe`、`Device`、`Shader`、`Draw`、`Test-GraphicsHost` |
| `macapk/runtime/platform/windows/src/bridge/graphics.cpp`、`android/opengl/GLSurfaceView.java` | T10 Java GLES20：私有 ANGLE DLL、宿主管理窗口 context、受限于当前帧的 renderer 回调及有界回读 | `JavaGraphics::Open`、`Begin`、`End`、`RegisterJavaGraphics`、`macapkWindowsDrawFrame`、`Test-GraphicsJava` |
| `macapk/runtime/platform/windows/src/bridge/surface.cpp` | 受限 `libandroid.so` 的窗口身份、挂载寿命和客户区尺寸 | `PublishSurface`、`ResizeSurface`、`RetireSurface`、`NativeWindowLibrary` |
| `macapk/runtime/platform/windows/src/bridge/guest_graphics.cpp` | T11 固定 Android EGL/GLES 入口、客体句柄归属、最小化/恢复及消息线程驱动分发 | `AddGuestGraphicsLibraries`、`MakeCurrent`、`EnsureSurface`、`Swap`、`GetProc`、`Test-GraphicsGuest` |
| `macapk/runtime/platform/windows/src/bridge/guest_vulkan.cpp` | T13 WSI、受限呈现、一致内存传输缓冲区回读、离屏 `VkImage` + SPIR-V 图形管线回读、客体分配器/调试回调及桥入口 PFN 类型检查 | `CreateSwapchain`、`CreateGraphicsPipelines`、`CreateShaderModule`、`CreateDebugReportCallback`、`CopyImageToBuffer`、`MapMemory`、`Present`、`CheckedEntry`、`Test-VulkanWsi` |
| `scripts/windows/package.ps1` | 从已有 ARM64 Release 产物离线打包，生成运行时与源码 ZIP 及本地依赖清单 | `Copy-Payload`、`Test-Package` |
| `macapk/runtime/platform/windows/src/run.cpp` | APK 启动、JVM 关闭超时、按内容寻址的 DEX 缓存及用于回收转换器的 Job Object | `Spawn`、`StageCode`、`ConvertDex`、`DestroyProductJvm`、`Test-DexJob`、`Test-ArtLifecycle` |
| `macapk/runtime/platform/windows/src/bridge/host_services.cpp` | Windows ARM64 `NativeOs`（fd/memfd/flock/sysconf/statvfs/环境变量/liblzma `.xz`）、Win32/测试隔离剪贴板 `MacApkHostPasteboard`、DirectWrite 中日韩字体解析、`/proc` 合成及受控 URL 打开 | `RegisterHostServices`、`HostFontFile`、`RemapProcPath`、`OpenHostUrl`、`GuestEnvGet`、`Test-HostServices` |
| `macapk/runtime/platform/windows/src/bridge/audio.cpp` | Windows ARM64 原生 WASAPI 共享模式混音器、默认设备切换重绑、Media Foundation / WAV / Ogg Vorbis 片段解码与 43 个 `NativeAudio` JNI 方法桥 | `RegisterAudio`、`WasapiRenderLoop`、`MixOutput`、`DecodeClip`、`Test-Audio` |
| `macapk/runtime/platform/windows/src/bridge/skia_d3d12.cpp`、`com/macapk/graphics/MacApkSkia.java` | P8/GPU-P6 基于硬件 Direct3D 12 的 Skia Ganesh 桥（`NativeSkiaD3D12` + `skiko-windows-arm64.dll`），承载 AGSL `RuntimeShader`、`RenderEffect` 与 DXGI NT 共享句柄 `WinApkCompositor` 合成（`T15`） | `RegisterSkia`、`CreateAdapterDeviceQueue`、`PresentSharedLayer`、`_nMakeDirect3D`、`AgslSmokeWindows`、`Test-Agsl` |
| `macapk/runtime/platform/windows/src/bridge/angle_runtime.cpp`、`compositor.cpp` | 硬件感知 ANGLE 后端择优、原子落盘 `EGL_ANDROID_blob_cache`、无窗口 `1x1` Pbuffer `doctor` 探测、D3D11 多层 Z 序合成器（KMT 与 D3D12 NT 共享句柄）与 3 槽异步 Staging `--embed` 环形缓冲 | `SelectAngleBackends`、`InstallAngleBlobCache`、`ProbeAngleBackends`、`CompositorSubmitUiArgb`、`CompositorSubmitSurfaceSharedTexture`、`CompositorSubmitSurfaceSharedNtHandle` |
| `macapk/runtime/platform/windows/src/bridge/ndk_platform.cpp` | Profile N2 NDK 平台库（`libjnigraphics.so`、`ALooper`/`NativeLooper`、`AChoreographer`、`AAssetManager`、`libOpenSLES.so` WASAPI、`libaaudio.so` 拒绝）（`T16`） | `AddNdkPlatformLibraries`、`RegisterNativeLooper`、`DeliverNativeLooperVsync`、`Test-EngineN2` |
| `tools/genicon` | 确定性 4x4 超采样 Fluent 产品图标生成器（`resources/icon.png`、`internal/gui/logo.png`、`winapk.ico`） | `main`、`shadeSample`、`renderMaster`、`writeICO` |
| `.github/workflows/`、`scripts/windows/ci-bootstrap.ps1`、`scripts/windows/stage-app-resources.ps1` | 原生 `windows-11-arm` GitHub Actions 持续集成、工具链引导、NSIS 运行时资源打包与 Ed25519 签名发布流程（[ci.md](../ci.md)） | `ci.yml`、`build.yml`、`release.yml`、`Export-CiVar`、`Copy-Staged` |
