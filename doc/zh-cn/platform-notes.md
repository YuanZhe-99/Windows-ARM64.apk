# 平台说明

| 平台 | 状态 |
|---|---|
| Windows 11 ARM64 | 产品 `0.2.4`。G0–G3 在本机为已声明的 Java/N0/C/JNI profile 通过，包含真实 hello-jni Activity 矩阵、Profile N2 Bionic/NDK 引擎运行时（`T16`，`EngineN2`）及独立启用 CFG 的回归。原生默认关闭（强制执行 `--profile=N0|N1|N2`）。随包捆绑的 ARM64 Android 13 r84 ART 运行时（`bin/art/`，`--vm=art`）无需安装 Java 即可在窗格、MyGo 独立窗口和运行时独立窗口中运行（软件绘制 View、N1 JNI 与 N2 + ANGLE D3D11；经 `fw-*.idx` 磁盘缓存与原生 ARM64 `ArtRasterCanvas` 优化后热启动约 2.8 秒；当前仍运行 AOSP C++ switch 解释器，不含 `nterp`/JIT）。T14 通过 20 次冷/热启动、100 次 resize/最小化恢复循环、完整 30 分钟连续稳定性运行及双后端（`d3d11` + `vulkan`）GPU 缩放/旋转/连续运行检查（`T14.gpu.*`）。P8 宿主服务（`NativeOs`、剪贴板、DirectWrite 中日韩字体、`/proc`、动态 DPI）、WASAPI `NativeAudio` 与 Skia Direct3D 12 AGSL/RenderEffect + DXGI NT 共享句柄 `WinApkCompositor` 协同（`T15`）通过。完整 Java GLES 1.0–3.2 / EGL 1.4–1.5（`T10`）、多线程客体 EGL 1.5 / GLES 1.1–3.2（`T11`）、客体 Vulkan 1.0–1.3（`T13`）及真实 Flutter Impeller GPU APK 在窗格与独立窗口中的交互渲染均在本机 Adreno 8cx Gen 3 + Dozen 的声明范围内通过；厂商原生 Vulkan ICD 为 `BLOCKED`（关卡 G4），`VK_LAYER_KHRONOS_validation`、G5 第二台设备复现与 macOS 回归仍为 `NOT_RUN`。MyGo 1.0 前端已按 `design/` 完成，配备专属 Fluent 品牌 Logo、带半透明加载遮罩的防抖实时缩放、6 卡诊断面板与 VC++ 检测，接入 `winapk.Runtime`，提供一体化 ARM64 实验包、NSIS 安装包及带 Ed25519 签名的 GitHub Actions `windows-11-arm` 持续集成/发布工作流。 |
| Windows 11 x64 | 实验性 X0 JVM/ART 宿主及独立 X2 探针（ADR-0007）。本轮跳过 AMD64 真机验收（`NOT_RUN`）。X1/X3 为 `NOT_RUN`；x64 暂不执行 APK 客体原生代码。 |
| macOS（Apple Silicon） | 上游 Mac.apk 的平台；已引入为 `macapk/`，当前在 `86d4005`；本轮跳过 macOS 构建和冒烟测试（`NOT_RUN`）。 |

## X0 和 X2 交叉构建证据

0.2.4 的 AMD64 ART 探针在 Windows ARM64 模拟层通过 23 项宿主 CTest（含混合及
Critical JNI、CFG 分派、SEH 和栈回溯）、E0 移动 GC 和与 AMD64 HotSpot 的三组
同 DEX 对照。由原生 ARM64 CLI 将同一批 DEX 转换给 JVM。x86_64 SDK 33 r02 镜像
提取的 13 个启动文件与已有锁定哈希一致。APK Framework、Skia 光栅及 Canvas 探针通过。
首次嵌入式 View 测试发现进程虽正常退出却缺少客体 JNI 入口；`Boot` 现仅在受限模式下
安装 ART 客体类加载器。
修复后，模拟层中的 AMD64 Release 桥成功呈现 `hello-art-view.apk`：输入后嵌入式窗格
中心像素变为 RGBA `119933ff`，从 400×800 调整至 480×620 后保持正确。独立窗口
客户区像素变为 RGB `119933`。两个探针均正常退出。以上验证覆盖 VM 探针和桥，
不代表原生 AMD64 CLI 或前端验收。开发机上 ARM64 通过 304 项宿主、运行时和服务检查
以及 5 项便携包检查。

本轮跳过 Vulkan 验收（`NOT_RUN`），下文既有结果为历史记录。

2026-12-11，Windows Dev Kit 2023、Windows 11 ARM64 26300：clang-cl 22.1.3
生成 AMD64 Debug 和 Release 宿主，已准备 Skiko 0.150.2，交叉构建了 X2 程序及 JNI DLL。
CLI ZIP 解压后通过 113 个文件和源码包哈希校验、6 个 AMD64 PE 检查及 Unicode 路径下
Hello Java 的 `inspect`。`doctor` 拒绝启动 JVM（`x64/x64/arm64`），`run` 退出码为 69。
首个不含 ANGLE 的 MyGo x64 便携包通过 `Package -InventoryOnly`（114 个文件哈希、
7 个 AMD64 PE 和源码 ZIP 哈希）。模拟执行时界面提示架构不匹配；检查 Hello Java 返回
`can-run`，Hello JNI 返回 `not-yet`。AMD64 Go 测试覆盖 JVM 选择、异架构 JDK 拒绝、
窗格启动参数和不可用的 ART/原生选项。ARM64 包通过五项 T14 检查，包括 ART 和 JVM/JNI
帧；嵌入式 D3D11 调整大小测试也已通过。
仅在 Windows x64 模拟层中，`test-x2.ps1 -EmulatedSmoke` 通过四个 T05 变体
（标量、浮点与栈、重定位、五层 HLE、受检代码段写故障和缓存失效）及 20 个 T06 拒绝用例。
独立夹具 NEON 返回 56，两个模拟 CPU 及宿主并发递增得到 3000（LL/SC 与宿主辅助的
64 位 LDADDAL）。PE 具备 CFG 和 NX 标志。
TLS 夹具默认被拒绝，显式使用 `--virtual-tls` 后读到两个隔离的虚拟线程数据字。
该次运行的 `VirtualQuery` 记录了 10 次 RW 和 10 次 RX 检查。
原生 Windows AMD64 T01–T04、图形与音频、
JNI 重入、TLS、完整原子操作、JIT 页权限切换及异常共存尚未验证。

随后包含源码构建 ANGLE 的 x64 便携包通过清单检查（119 个文件、10 个 AMD64 PE 和源码哈希）。
在同一台 ARM64 设备的 Windows x64 模拟层中，`angle-probe.exe d3d11` 在 Adreno 8cx Gen 3
（驱动 30.0.4122.4000）上通过 T10.host：调整大小前后共四次采样，RGBA 均为
`64,128,191,255`。加载 ARM64 DLL 被拒绝，退出码 2。该结果不代表原生 AMD64 或 APK 渲染验收。

## Windows

在 Windows 11 ARM64 上验证（基线 2026-11-18，更新至 2026-12-11 的 `0.2.4`）：build 26300.9974，Snapdragon Compute Platform（8cx Gen 3），32 GB，Qualcomm Adreno 8cx Gen 3（驱动 30.0.4122.4000，D3D12 SM 6.2），Vulkan loader 1.3.301，只有 Mesa Dozen 设备；Go 1.27.5、MyGo v1.0.0-beta.11、Mac.apk `86d4005`、Microsoft OpenJDK 21.0.13 ARM64、clang-cl 22.1.3。

| 检查 | 结果 |
|---|---|
| Go 模块 | `go vet ./...`、`go test ./...` 与 `CGO_ENABLED=0 go test ./...` 通过 |
| 文档镜像 | `go run ./tools/checkdocs` 通过 |
| 环境要求 | `scripts/windows/check-requirements.ps1`：每个锁定的工具均为 OK，包括 Android SDK（build-tools 36.0.0、android-36）、NDK r30 和 kotlinc 2.4.0（Android Studio 自带） |
| 平台资源 | `build.ps1 -Component FrameworkRes`：由 AOSP `android-16.0.0_r2`（API 36）构建的 `framework-res.apk`，66.4 MB，sha256 `62eb212e…6d90`；它的 14,530 个公开资源 ID 与 android.jar（android-36）一致，一个资源（`string/user_switched`）因没有默认值被 aapt2 去掉 |
| 夹具 | `build.ps1 -Component Fixtures`：`hello-java.apk`、`hello-jni.apk` 和 `hello-kotlin.apk`（内含转为 DEX 的 kotlin-stdlib 2.4.0）已签名，apksigner 校验通过；`libhello.so` 为 ELF64 AArch64（NDK r30）；哈希在 `tests/fixtures/*.json` |
| G1 Java 路径 | `test.ps1 -Suite Java`：100% 缩放（density 160，2026-11-16，含按下途中失去激活释放鼠标捕获的修复）下 43 项检查 PASS，3840×2160 显示器 200% 缩放（density 320，2026-11-04）下 43 项 PASS；`winapk.exe`、`winapk-bridge.dll`、`sqlite3.dll` 和 `zd.dll` 为 ARM64 |
| Java 侧（Mac.apk `86d4005`） | `build.ps1 -Component Java`：不经修改即可编译，没有错误，并像上游一样把 Android 的 `org.apache.http.legacy` 解包进框架 jar（[port-audit.md](port-audit.md)） |
| 客体 ELF 夹具 | `build.ps1 -Component NativeProbe`：用 NDK r30 的 clang 21 构建 T05 和 T06 的 24 个夹具，哈希在 `tests/fixtures/elf/fixtures.json`（[native-profiles.md](native-profiles.md)） |
| G2 原生路径 | `test.ps1 -Suite Native`：58 项检查 PASS（见下）；`native-probe.exe` 和 `capstone.dll` 为 ARM64 |
| T01 宿主和 JVM | `test.ps1 -Suite Host`：37 项检查 PASS（2026-12-11，`0.2.4`）——全部 18 个 ARM64 PE（`winapk.exe`、`winapk-bridge.dll`、`native-probe.exe`、`jni-probe.exe`、`angle-probe.exe`、`libEGL.dll`、`libGLESv2.dll`、`d3dcompiler_47.dll`、`skiko-windows-arm64.dll`、5 个随包 ART DLL、zlib、liblzma、SQLite 与 Capstone）；`jvm.dll` 为 ARM64，在进程内以上游的模块选项创建 JVM；JNI 宿主 → Java → 宿主；Java2D；259 个字体族；补丁模块；ANGLE/ART 清单（`artBase=android-13.0.0_r84`，`missing=0`）；以及负例（找不到 JVM、无效的 `--java-home`） |
| Vulkan | ARM64 loader 可用；两个 Mesa Dozen 设备（基于 Direct3D 12 的 Vulkan 1.2）；`doctor --present`：Win32 surface 测试通过。没有厂商 Vulkan 驱动 |
| 界面 | `go tool mygo vet .`、`go tool mygo i18n check -generated`（471 条消息）与 `go tool mygo build`（`Windows-ARM64.apk.exe` ARM64 PE）通过；`design/` 的全部 17 张界面在 `ui.Tester` 中以两种语言和两种外观渲染；`TestLiveResizeDebounceAndOverlay`、`TestARTOutOfBoxPaneDiagnosticsSettingsAndRecovery`、`TestRealRuntimeEmbed`、`TestRealARTRuntimeEmbed` 与 `TestRealARTGuestGLESEmbed` 跨 JVM（Java2D、GLES `d3d11`/`vulkan`、Vulkan WSI）与 ART（软件 View 与 N2 + ANGLE D3D11）验证 `--embed` 实时 RGBA8 帧传输、指针/突发缩放/Back/Stop IPC、防抖缩放加载遮罩与零重启 `Reattach` |

## 关卡

| 关卡 | 状态 |
|---|---|
| G0 宿主就绪 | PASS（2026-11-03，截至 2026-12-11 在本机持续复验：T01 37/37，工具链已锁定） |
| G1 Java MVP | 本机 PASS（2026-11-04 200% 缩放，2026-11-16 100% 缩放复验），含 G1.6；应用运行中改变缩放为 NOT_RUN（见下） |
| G2 Native 最小执行 | 本机 PASS（2026-11-04，截至 2026-12-11 持续复验）：`native-probe.exe` 中的 profile N0；`winapk run` 中客体原生仍关闭 |
| G3 Native 集成 | PASS（2026-11-17，截至 2026-12-11 持续复验）：已声明 C/Bionic/JNI 子集、真实 T09 APK 矩阵、默认及启用 CFG 的构建，以及 Profile N2（`T16`）与随包 ART N1/N2；不推定任意 NDK 兼容 |
| G4 图形 | BLOCKED（受限 ANGLE D3D11/Dozen GLES、Dozen Vulkan 1.0–1.3 `T13`、嵌入式与独立 ART N2 D3D11 及 D3D12 Skia `T15` 依 ADR-0004/ADR-0005 通过；Adreno 8cx Gen 3 缺少厂商原生 ARM64 Vulkan ICD；`VK_LAYER_KHRONOS_validation` 为 NOT_RUN） |
| G5 实验版 | NOT_RUN（单机 `0.2.4` 打包/NSIS/CI 已验证；第二台 Windows 11 ARM64 设备复现仍开放） |

## G1 检查

`test.ps1 -Suite Java`，2026-11-04（200% 缩放）与 2026-11-16（100% 缩放），在上述机器上。

| 项（`PLAN.md` §8） | 结果 | 证据 |
|---|---|---|
| G1.1 真实 APK 的 DEX 启动 Activity | PASS | 冷启动：com.macapk.dex 输出 `stage dex-converted (… ms)`，`stage jvm-created`，`T03: lifecycle=onCreate`、`onResume`；APK 与数据文件夹的路径含空格及匈牙利文、韩文和中文字符时同样通过 |
| G1.2 文字、按钮和输入框；点击、输入、滚动、返回 | PASS | 两次点击得到 `taps=2`；按 H、I 得到 `text=hi`，之后以 WM_CHAR 发送的 é、中文和一个代理对（emoji）接在后面；拖动把列表首行移到 12；Escape 得到 `back=pressed`、`onPause`、`onDestroy` |
| G1.3 尺寸与坐标；不残留进程 | 100% 与 200% 缩放下 PASS | 加宽到 600×800 px 后布局随之变化，点击新位置得到 `taps=3`；按下途中窗口失去激活会取消触摸（不产生点击）；在任务根部返回会最小化窗口，恢复窗口会重新启动 Activity；最小化的窗口记录 2 Hz 节流，恢复后回到全速；UI 线程被挂起时，应用循环发出的窗口调用记录 `UI_THREAD_BLOCKED: moveTaskToBack`，随后以 `UI_CALL_TIMEOUT` 放弃，应用继续运行；关闭窗口后进程以 0 退出且不再存在。200%（4K）下：`scale 2.000000, density 320 dpi`，400×800 点即 800×1600 px 的客户区，Android 视图将其填满，48 dp 的按钮高 96 px；截图显示了该缩放下的布局。缩放取自显示器，而不是 `GetDpiForSystem`——后者在用户注销之前一直保持登录时的缩放 |
| G1.4 重启后保留状态，冷缓存与热缓存 | PASS | 第二次运行：`stage dex-converted (cached)`、`restored.prefs=3`、`restored.file=3`，`databases/t03.db` 保留了三次启动的行 |
| G1.5 guest native 关闭时的 APK `.so` | PASS | `hello-jni`：`native.error=GUEST_NATIVE_DISABLED: libhello.so …`，应用继续运行 |
| G1.6 Kotlin 夹具 | PASS | T04（`hello-kotlin`，kotlin-stdlib 2.4.0）：`result=top=the:3,brown:1,dog:1 squares=140 copy=Count(word=fox, n=2)`、`onResume`、退出码 0。仅限此夹具：不推定其他 Kotlin 或 Compose 应用兼容 |
| SQLite（T03） | PASS | `upper('café 中文')` 为 `CAFÉ 中文`，`LIKE 'CAFÉ%'` 匹配，`COLLATE LOCALIZED` 排序为 `apple|Banana|café 中文`；查询不存在的表抛出 `SQLiteException` |
| T02 呈现器 | PASS | Android 视图就是客户区（400×800 px）；客户区像素等于主题的 `windowBackground` #EFEDF1 |
| 负例 | PASS | 不是 APK 的文件：退出码 65，`INSTALL_FAILED_INVALID_APK`；未知原生模式：退出码 64，`GUEST_ABI_UNSUPPORTED`；正常运行不记录 `UI_THREAD_BLOCKED` |

## G2 检查

`test.ps1 -Suite Native`，2026-11-16，在上述机器上。

| 条目（`PLAN.md` §9） | 结果 | 证据 |
|---|---|---|
| N0 正例返回精确值，包括双向回调、浮点和结构体 | PASS | T05：四个构建（带 RELR 的 `libn0abi.so`、`-rela`、`-sysv`、`-4k`）上各 27 个用例：整数、客体 `long`、高位带垃圾值的窄参数、指针、浮点、经栈传递的 20 个参数、HFA、经寄存器/引用/`x8` 传递的结构体、客体可变参数函数、RELATIVE/RELR、ABS64、GLOB_DAT 和 JUMP_SLOT 数据、BSS、宿主导入、客体调用的宿主函数指针、五层客体 → 宿主 → 客体重入、被调用方保存的寄存器（以及能发现被破坏寄存器的检查）、sp 对齐；每次回调中 x18 都是 TEB |
| 负例在任何入口或构造函数之前被拒绝，并给出模块、偏移和原因 | PASS | T06：20 个文件（13 个构建所得，7 个修补一个字段派生），每个都以预期的类别和原因输出 `reject CATEGORY file where: reason`，退出码 2，未运行任何代码（[native-profiles.md](native-profiles.md)） |
| 循环加载/执行无崩溃、无资源增长；地址随机化下可重复 | PASS | 2000 次加载/运行/卸载循环，每次都附带一次被拒绝的加载：两半中堆分配均 +0 字节，私有区域 +0，句柄 +0；同时加载 32 份副本，位于 32 个不同基址，全部通过；两个进程位于两个基址，全部通过 |
| 在真实 ARM64 上 | PASS | 上述机器；`native-probe.exe` 和 `capstone.dll` 为 ARM64 |
| `abi-compatibility.md` | PASS | [abi-compatibility.md](abi-compatibility.md)：直通、需 thunk 和不支持的签名及其用例 |

## P3 Bionic 与模块检查

`test.ps1 -Suite Bionic`，2026-11-17，在上述 Windows ARM64 机器上 104/104 项检查 PASS（T08：75，T07：29），不是 G3；
线程夹具用 NDK r30、API 30、`-O2 -nostdlib -femulated-tls -fno-stack-protector` 构建；
独立同步夹具使用 `-O2 -nostdlib -fno-stack-protector`，没有 TLS。
哈希与完整选项在 `tests/fixtures/elf/fixtures.json`（生成产物，不提交）；
输出在 `build/windows-arm64/test-data/logs/T08-*`。
线程探测包含九个用例，同步探测包含八个；拒绝/终止文件不证明 APK 原生库或 JNI 集成已可用。
T07 依赖图使用六个 `-O2 -nostdlib` 库；`-Suite Modules` 独立通过十项语义、六项哈希及汇总检查。
其输出在 `build/windows-arm64/test-data/logs/T07-modules.*`。
T08 内存用同一源码的三个 `-O2 -nostdlib -fno-builtin` 构建新增 11 项检查；
正例进程含四项语义及一次宿主状态检查，不另加压力循环。
T08 io 用一个 `-O2 -nostdlib -fno-builtin` 构建新增八项检查，含四项语义、
宿主状态、哈希/汇总及一次宿主侧映射/哨兵检查。
T08 faults 用同一源码的三个构建新增八项检查：宿主 SEH 链正常处理，
客体访问违规与 trap 进程带模块/虚拟地址诊断终止。
T08 format 新增九项检查：辅助库/夹具哈希、四项语义及宿主状态、汇总和精确日志字节。
产品辅助库是 NDK 构建、经过筛查的 AArch64 ELF，不是 PE DLL。
T07 N1 新增十二项检查：四项夹具哈希、辅助库哈希、六项语义及汇总/日志字节。
正例源码使用 NDK 驱动的普通 API-30 共享库链接及 CRT 启动文件、libc/libdl/liblog，
不使用 `-nostdlib` 或特殊 TLS/栈保护参数。

| 条目（`PLAN.md` §10） | 结果 | 证据 |
|---|---|---|
| 客体 pthread/errno/key 隔离 | PASS | 8 与 32 个同时存在的 worker；标识、errno/TLS 地址和值独立；join 返回精确指针；主上下文不变 |
| TLS 初始值、对齐与析构 | PASS | 初始值 41、零初始化、64 字节对齐；析构回调前 key 值已清空；重新设置 key 后回调两轮或受四轮上限约束；每次回调均可使用仿真 TLS |
| 明确错误与字节 shim | PASS | 已删除/无效 key → `EINVAL`，第 129 个存活 key → `EAGAIN`，非空线程属性 → `ENOTSUP`，自身 join → `EDEADLK`，未知/已 join 线程 → `ESRCH`；客体 errno 不变；`memset` 返回值/范围/零长度/字节转换 |
| 线程资源清理 | PASS | 预热后 200 轮 / 1600 个 worker：句柄增量 +0；每次调用后线程/上下文/key/仿真 TLS 注册表均清空；5413 次宿主状态回调，没有 x18/sp/errno 违规 |
| Mutex 类型、布局与生命周期 | PASS | 40 字节、四字节对齐存储带哨兵；normal、recursive（2048 上限）、error-checking；八 worker × 256 次递增 = 2048；诊断复制/过期/已销毁对象和非所有者；显式重新初始化；errno 不变 |
| 条件等待/signal/broadcast | PASS | 48 字节存储带哨兵；256 次请求/应答 signal 握手；八等待者 broadcast；每次返回均持有 mutex；拒绝销毁忙碌 condition/mutex，包括被条件等待引用的未锁定 mutex；拒绝第二个 mutex 绑定和递归深度 >1 |
| 同步资源清理与拒绝 | PASS | 200 轮 / 1600 个 worker，句柄增量 +0，同步注册表清空；1916 次宿主状态回调无违规；超时等待导入在入口前被拒绝，仍持有 mutex 时销毁运行时带诊断退出 3 |
| 范围外原生行为 | PASS | 缺失的 `pthread_detach` 导入在入口前拒绝；使用 P3 导入表时 ELF PT_TLS、裸 `svc`、TPIDR_EL0 和 x18 仍被拒绝；损坏的 emutls 描述符与仍有未 join worker 时销毁运行时均带诊断终止，退出码 3 |
| 模块事务与查询（T07） | PASS | 依赖优先 trace `12`、根库结果 `49`、自身定义、未解析弱导入、广度优先依赖导出查询、重复打开/引用计数及关闭后重新打开而不重复初始化 |
| 事务拒绝与回调（T07） | PASS | 缺失导入和无效初始化入口在任何构造执行前回滚全部新映射；拒绝依赖环、基名、SONAME 和缺失文件；既有依赖图不变；同线程构造重入及其他线程竞争时的拒绝，不跨回调持有注册表锁 |
| 客体 dl API（T07） | PASS | `dlopen` NOW/LOCAL、`dlsym`、`dlclose`、`dlerror` 读取清除；无效标志、缺失导出及已关闭句柄明确失败；运行时上下文清理 |
| 内存/字节/字符串子集（T08） | PASS | 零大小分配、16 字节对齐、calloc 清零/溢出、realloc 增长/缩小/失败及内容/errno 保留；重叠/范围/无符号字节操作、UTF-8/终止/填充/查询；八线程归属移交；无效和重复释放在调用宿主分配器前退出 3；分配表清空；12 次宿主状态回调无违规 |
| 文件与 errno（T08 io） | PASS | Unicode/空格根目录与文件名；字节 `410042FF5A`、EOF 及零长度 I/O；seek 超过 8 GiB 后返回而不增大文件；128 字节 stat 带哨兵；create/exclusive/append/只读/只写/fortified-open 行为；转换后的 ENOENT/EEXIST/EINVAL/EBADF；拒绝不支持的标志/模式及无效 UTF-8/设备/逃逸/数据流/junction 路径；外部哨兵未变，fd 表清空 |
| 时间（T08 io） | PASS | realtime Unix epoch 与宿主相差两秒以内，100 ns 转为规范纳秒单位；monotonic 间隔不少于请求的 2 ms；零时长 sleep、成功时 remainder 不变、无效时间和不支持的时钟/时长；四次宿主状态回调无违规。挂起与客体信号 NOT_RUN/不支持 |
| 客体 PC 故障边界（T08 faults） | PASS | 宿主发起的访问违规到达宿主 SEH 处理器，客体 errno/x18/sp 不变；`neg-guest-fault.so` 虚拟地址 `0x42d0` 的访问违规（Windows `0xc0000005`）与 `neg-guest-trap.so` 虚拟地址 `0x42b4` 的 trap（`0xc000001d`）均输出 `GUEST_EXECUTION_FAULT` 后退出 3；不恢复/展开；N0 的 2000 轮循环仍保持堆分配/私有区域/句柄增量 +0 |
| 受限格式化/日志（T08 format） | PASS | LP64 最小/最大值及溢出到栈的整数参数；标志/宽度/精度、客体 va_copy 与 V 变体；本应写入长度、保留哨兵的截断及内嵌 NUL；带 errno 拒绝 `%n`、浮点/宽文本/位置格式及超限；经固定宿主日志入口输出精确的字面百分号/UTF-8 记录；四次宿主状态回调无违规。不支持浮点变参和通用 stdio |
| NDK 系统库准入（T07 N1） | PASS | 普通 NDK 链接执行构造函数并返回精确 `N1:4294967297` 结果；`LIBC` 需求仅绑定具名逻辑提供方；libc/log 查询隔离；fork、未知版本和损坏链在构造前失败，不保留映像；原有 N0 拒绝不变 |
| 客体 CRT 生命周期（T07 N1） | PASS | 逆序/DSO 选择/重入顺序 `3412`，回调不重复；128 份 atfork 注册、溢出及 DSO 移除，不调用 hook；空退出回调与 256 项容量错误，保留一项时精确执行另外 255 个选定回调；关闭保持代码映射；最终回调具有新 errno、分配/释放客体堆、拒绝新 worker、保持 x18/sp，构造/退出 trace 为 `19` |
| APK 原生库与 JNI 集成 | PASS | 由下述独立/真实 APK 的组合 G3 矩阵提供证据，不从 P3 探测单独推定；仅显式 restricted 模式 |

同一变更集还运行了 `check-requirements.ps1`、`build.ps1 -Component All`、
`test.ps1 -Suite Host`（22 项 PASS）、`-Suite Java`（43 项 PASS）与 `-Suite Native`（58 项 PASS）。
Go vet/测试（含 `CGO_ENABLED=0`）、MyGo vet/i18n 与文档镜像检查均通过。
格式化增量的完整输出保存在 `build/windows-arm64/test-data/logs/P3-format-*.log`。
2026-11-17 的 N1 增量运行 requirements/build All 及 Host 22、Native 58、Bionic 104、Java 43；
日志在同目录的 `P3-n1-*.log`。最终另跑 Bionic 104，覆盖加强后的退出上限/堆断言。
这些 N1 C 库结果不包含 JNI/Java native 调用。
构建的宿主 PE/DLL 全为 ARM64；构建脚本检查正例 AArch64 客体夹具的架构。
不宣称完成新关卡，不升级版本，无计划偏离。

## P4 JNI 基础检查

2026-11-17，在上述 ARM64 机器及 Microsoft JVM `21.0.13.0.2+1-LTS` 上：
`build.ps1 -Component All`，然后 `test.ps1 -Suite Jni`：24/24 PASS，启用 `-Xcheck:jni`，没有警告；
最终另跑 `-Xbatch`，在 `T09-compilation.xml` 中验证已安装的 Java 隐式故障方法编译。
七个 NDK 构建的夹具、两个产品客体辅助库、九组语义及五个短终止进程；不另加压力循环。
24 项套件在本机耗时 1.53 秒（单次测量，不是性能保证）。这不是 G3。

| 条目 | 结果 | 证据 |
|---|---|---|
| 客体 → Java 参数/结果 | PASS | .../V/A 构造、静态、实例及非虚调用；混合 25 参数签名溢出整数/浮点寄存器；窄值、64 位 long、提升的 float/double、对象及原生类型数组描述符；同一 va_list 重复 V；虚调用重写相差 100；全部标量结果类别及对象/void 调用 |
| 引用与异常 | PASS | UTF-16 内嵌 NUL 以 modified UTF-8 往返；数组 element commit/release 及 region 数值；局部 frame 提升、全局/弱/局部引用类别；真实 pending IllegalArgumentException、缺失方法、无效描述符/ID/类别及缺失类 NoClassDefFoundError；配置的隔离 loader 及 FindClass 初始化 |
| JVM worker 生命周期 | PASS | detached GetEnv 及版本拒绝；普通/daemon Attach、重复 Attach 身份、显式 Detach 或宿主线程退出自动 Detach，后者晚于仍可调用 JNI 的 Bionic key 析构；不 detach 借用的主线程；join 后精确保留一个主代理 |
| 持久宿主线程绑定 | PASS | 客体 pthread 身份、key 值、emutls 地址/值在返回宿主后保留；宿主控制的嵌套客体入口改变同一 errno/TLS；最后绑定的 key 析构仍可调用 JNI 并重入该绑定，然后释放 TLS 并使运行时 idle；不证明 Java native 入口 thunk |
| JVM → guest native 注册 | PASS | 六个固定签名方法经真实 JVM RegisterNatives PE 入口进入：混合 25 参数、long/float/double/对象/void 结果、实例/静态调用、对象/数组修改及 Java 异常传播；五层 Java↔guest 回调、普通/daemon worker native 调用；拒绝数据入口、非 native Java 方法、槽位配额及其他 loader；key 清理时 native 重入，真实注销后 UnsatisfiedLinkError |
| 显式 JNI 库生命周期 | PASS | 普通 NDK CRT/libc/libdl 链接；依赖/根库/hook trace 为 `2 1 3`，重复加载根库不变；无 hook 根库仅追加构造 `1`，不调用依赖 hook `9`；错误版本及 pending IllegalStateException 仅运行一次并返回失败，重试不重跑；拒绝数据型 JNI_OnLoad；错误版本 hook 注册的方法可在 hook 内调用，但失败后调用会明确终止 |
| JNI 导出查询 | PASS | short name 优先于冲突的 long name；int/long 重载、数组/对象描述符、下划线/中文 UTF-16 转义及 DT_NEEDED 依赖导出经 JVM 返回精确值；显式注册优先；重复绑定不分配重复入口；JVM 专属 `1bad` 即使有匹配导出也抛出 UnsatisfiedLinkError |
| 故障及误用边界 | PASS | 不支持的槽 217 及跨线程 JNIEnv：带明确类别退出 3；客体 trap/访问违规：已注册模块/偏移及退出 3；热 Java 空指针/除零异常仍由 JVM 所有并正常完成；主线程/worker 只读检查 x18/sp |
| 首批 APK 调用点集成 | PASS | `ApkJni` 六项检查：off/restricted 启动启用 CheckJNI、真实 Activity 返回值 43、跨 System/Runtime 加载的显式注册及仅一次 hook、后定义类导出、缺失/目录外拒绝及 DEX 前 ZIP 路径穿越拒绝；两次启动退出码均为 0。完整 Activity/G3 矩阵仍未完成 |

回归同时通过 requirements、Host 23、Native 58、Bionic 104、Java 43；
Go 格式/vet/测试（含禁用 CGO）、MyGo vet/i18n 及文档镜像通过。
日志在 `build/windows-arm64/test-data/logs/P4-jni-*.log` 和 `T09-*`。
后续绑定增量的完整回归在 `P4-context-*.log`；只向既有正例进程添加持久性及销毁语义检查，不另加循环。
静态 native 入口增量的回归在 `P4-native-*.log`，只向同一进程添加一个语义组。
`llvm-readobj --unwind` 也已解码两个汇编函数的 Windows 保存/恢复记录；
这不是客体展开或启用 CFG 的测试。
显式加载增量的完整 requirements/build All 及 Host 23、Java 43、Native 58、Bionic 104、Jni 24
回归在 `P4-load-*.log`。六个库变体使用普通 NDK 共享库链接，
不使用核心探测的 `-nostdlib`/仿真 TLS 参数；不推定任意 APK 兼容。
首批 APK 增量的 requirements/build All 及完整回归在 `P4-apk-*.log`：
Host 23、Java 43、Native 58、Bionic 104、Jni 24、ApkJni 6 PASS。ApkJni 4.77 秒、Jni 0.96 秒
（单次测量）。APK 夹具使用普通 NDK API 30；此前 API-24 紧凑 RX 元数据布局被拒绝，
不从可执行字节扫描中豁免。该首批增量当时未完成关卡/层或发布；G3 及层 B 当时仍为 NOT_RUN。
首次混合 trap 实验失败：JVM 在末尾客体处理器运行前退出 1。
修复安装严格限定客体 PC 的首位处理器，绝不替换 HotSpot 处理器，
每个非客体 PC 仍走原有链。保留的 T09 用例保护这条边界。
此前修复未完成关卡或发布，当时未运行 CFG。当前 G3/CFG 证据如下。

## G3 原生集成检查

2026-11-17，在上述 Windows ARM64 机器上，版本 0.1.0，未发布。
Go 1.27.4、MyGo v0.9.2 及已合并 Mac.apk `3f3561131af0f8d2db26fb181c32d76b830386dc`
已检查、未变。夹具为 `tests/windows-arm64/apk-fixtures/hello-jni`，manifest/native API 30，
使用普通 NDK 共享库链接、CRT/libc 及显式 SONAME/依赖配方。
最终 APK SHA-256：`62e44daf81f3f7e095c54f90cd18ad59ec61cae3de5aa1870c04b61c91026ef3`。
精确 DEX/库哈希、源码路径、链接及参数记录于生成的 `tests/fixtures/hello-jni.json`。

| 契约 | 结果 | 证据 |
|---|---|---|
| 真实 APK 数值及呈现 | PASS | Activity 显示 `native.value=43 checks=PASS matrix=PASS`；已检查 `T09-apk-activity.png` 真实位图；输入等待 surface 就绪 |
| 双向及类型数值 | PASS | 显式注册和导出、后定义类、数组修改为 99、long 4294967297/4294967298、float/double 1.5/-2.25/9.75、实例接收方；嵌套回调返回 `JNI:nested`；CheckJNI 无警告 |
| 异常及库生命周期 | PASS | 识别/清除回调 IllegalStateException；传播客体 IllegalArgumentException；依赖独有导出在显式依赖 hook 前为 3141、之后 3142；跨 System/Runtime 加载根 hook 保持 1；错误版本 hook 在两次失败中仅运行一次 |
| Worker 及不支持 JNI | PASS | 客体 pthread 附着、加载回调类、重入 native、返回 45、分离并 join；独立窗口点击调用 MonitorEnter，以退出码 3 及 `GUEST_ABI_UNSUPPORTED JNI: unsupported entry (slot 217)` 终止 |
| 准入及正常关闭 | PASS | off 仍拒绝；缺失/目录外加载失败；ZIP 路径穿越在 DEX/boot 前停止；off/restricted 正例窗口正常关闭；映射采用进程生命周期，不宣称动态卸载 |
| 启用 CFG 的回归 | PASS | Debug `/guard:cf`：Host 23、Java 43、Native 58、Bionic 104、Jni 24、ApkJni 8；运行中 JNI/APK CFG=1；运行中 GFID 包含全部 64 个对齐 PE 入口；ARM64 PE 头含 Guard、CF Instrumented 和 FID table present |
| 恢复普通构建的回归 | PASS | clean-first Debug：运行中 JNI/APK CFG=0；Host 23、Java 43、Native 58、Bionic 104、Jni 24、ApkJni 8；记录依赖数组后的最终 APK 重跑也通过 |

命令：requirements、build All、上述六套测试、文档所述独立 CMake CFG 配置、
`llvm-readobj --file-headers --coff-load-config`，随后普通 native `--clean-first` 及同样套件。
日志：`build/windows-arm64/test-data/logs/G3-*`。中间共享 bin 的运行出现混合 CFG 策略，不计为普通构建证据。
最终普通 Jni：1.96 秒；最终 APK 重跑：16.51 秒；CFG Jni/ApkJni：1.57/16.88 秒（单次测量）。
八项 APK 检查使用三个 Activity 进程及一个 ZIP 拒绝，不加压力循环。
Go 格式化/vet/测试、CGO 关闭测试、MyGo vet/i18n 及文档镜像检查通过。

G0–G3 / 层 A、B：在声明的 profile 内 PASS。G4 / 层 C：NOT_RUN，
其中厂商 Vulkan 路径因本机只有 Dozen 驱动而 BLOCKED；G5 / 层 D：NOT_RUN。
macOS、挂起/第二设备及跨显示器 DPI 仍为 NOT_RUN。无设计偏离、版本升级、标签或推送。
此 G3 报告之后，用户已允许明确标注的 Dozen 实验（ADR-0004）；厂商驱动验证仍需其他硬件。
D3D11 永不替代 Vulkan 结果。

## P5a 宿主图形

用户已允许现有 ARM64 Dozen 路径（ADR-0004）。ANGLE `801a1a5` 和 depot_tools
`ec77017` 的源码构建及 ARM64 DLL 暂存通过。`GraphicsHost` 6 项通过（2.38 秒）：
Adreno 8cx Gen 3 上 D3D11 和 Vulkan/Dozen 均完成绘制、回读、resize 和销毁；
显式 Vulkan 不可用时不回退。驱动和像素证据见[图形能力](graphics-capabilities.md)。
厂商 Vulkan 仍为 BLOCKED。下文的 Java 增量不通过 G4/G5 或层 C/D；客体 GLES/Vulkan 仍为 NOT_RUN。

准备阶段回归通过 requirements/build All 及 AngleProbe 编译、Host 24
（新增 PE 是 angle-probe）、Java 43、Native 58、Bionic 104、Jni 24、ApkJni 8。
日志为 `P5-baseline-*.log`；最终 APK 运行为 `P5-baseline-ApkJni-final.log`，23.11 秒。
中间 APK 就绪检查曾在 JNI 值正确时失败：焦点通知不是可靠的首帧信号，且 CheckJNI/字体绘制
可能达到 15 秒截止时间。测试现以既有 30 秒截止等待真实首个位图帧，不增加休眠/重试或进程。

初次 Go vet 在遍历新下载的非产品 build 目录时取消，不记为 PASS。
go.mod 加入 `ignore ./build` 后，包发现耗时 2.51 秒，仍覆盖相同的六个产品包；
Go vet/测试、CGO 关闭测试、MyGo vet/i18n 及文档镜像检查通过。
版本仍为 0.1.0、未发布；跟随上游已检查、未变，已合并 Mac.apk `3f35611`；
仅配置 origin → `<local_gitea_address>`。

## P5b 仅 Java 的 GLES

在同一 Adreno 8cx Gen 3 上，`GraphicsJava` 四项通过：显式 Vulkan 经 Dozen、子进程没有
Vulkan ICD 时 `auto` 选择 D3D11、哈希检查及显式 Vulkan 不可用时拒绝并退出 1。
普通 APK 启用 CheckJNI，验证两种像素颜色、resize 保留一个 context、无 current context
和只读缓冲区的拒绝、D3D11 恢复及 EGL 正常销毁。位图路径保持独立。
`doctor` 的后端盘点不是渲染测试。一次中间组合回归发现 PowerShell 会把原本未设置的 loader
变量恢复成空字符串；测试现会移除原本未设置的变量。

修复后的 Windows ARM64 回归：环境要求、`build.ps1 -Component All` 及最终增量 `Host`
构建通过。GraphicsJava 4（7.63 秒）、Host 27、Java 43、Native 58、Bionic 104、Jni 24、
ApkJni 8、GraphicsHost 6 通过。日志为 `P5b-*.log`。
T10 Java APK SHA-256：`61e2cda0de295ea98f02d144abe3fbf81b1d9b64acbd84e3a8e10804f1d3c291`。
共享 SurfaceView/GLSurfaceView 改动的 macOS 构建和 smoke 仍为 NOT_RUN。

## P5b native window 引用

同一 Windows ARM64 设备上，`Surface` 4 项通过（3.48 秒）。`hello-surface.apk` 在 CheckJNI
下使用五个获准的 `libandroid.so` 函数，验证 resize、换挂载时的引用归属、Java release、
无关/未知对象和令牌拒绝及正常关闭。这不是绘制测试；没有启用客体 EGL 或客体 Vulkan。
夹具 APK SHA-256 为 `f727d1c50d3cf7b0845816dd80f08a2b9c27254e6e5921ca6cda53bda6f433d6`。
环境检查及 Build All 通过；Host 27、Java 43、Native 58、Bionic 104、Jni 24、ApkJni 8、
GraphicsHost 6、GraphicsJava 4 均通过。日志为 `P5-surface-*.log`。
共享 `Surface` 和 `SurfaceView` 改动没有 macOS 构建或 smoke 证据（`NOT_RUN`）。

## P5b 客体 EGL/GLES

T11 APK 使用普通 NDK r30 API-30 ARM64 共享库，链接 `libandroid.so`、`libEGL.so`
及 `libGLESv2.so`，APK SHA-256 为
`56079dace1f38642913f6cef69be9e69370a30d26c63007885880cb3fcc58924`。
在同一 Adreno 8cx Gen 3 上，`GraphicsGuest` 通过四项（7.15 秒），包括显式 ANGLE D3D11、
Vulkan 经 Dozen，以及 Vulkan 不可用时拒绝且不回退。APK 核验纹理/FBO 数据、混合
shader 像素、逻辑句柄和 proc 行为。此测试不运行 Android Vulkan dispatch 或 WSI。
G4/层 C 与 G5/层 D 仍为 NOT_RUN；本机厂商 Vulkan 仍为 BLOCKED。

环境检查及 Build All 通过；Host 27、Java 43、Native 58、Bionic 104、Jni 24、ApkJni 8、
GraphicsHost 6、GraphicsJava 4、Surface 4 均通过。日志为 `P5-T11-*.log`。

## P6 客体 Vulkan 实例与 WSI

T13.wsi 使用含 `DT_NEEDED libvulkan.so` 的普通 ARM64 NDK API-30 APK。定向运行在 4.74 秒内通过三项：
产物身份、经系统 loader 与 Dozen 查询已挂载 Activity 的实际 Win32 surface
支持和 capabilities，以及子进程发现不了 ICD 时的明确拒绝。正例还验证从 `360x720` 到
`424x752` 的 resize、替换内容后 surface 失效，以及实例与 surface 分别销毁。
未创建逻辑设备，未获取或呈现图像。完整客体图形的 G4 与层 C 仍为 NOT_RUN；G5 与层 D
也为 NOT_RUN。厂商 Vulkan 为 BLOCKED；此测试未启用 validation layers。
已验证的 APK SHA-256 为 `8c5dbddc771f8c56f0e0a810f2e5691aea55624a07b7fb557432f1c7f50dfcd1`。
环境检查及 Build All 通过；Host 27、Java 43、Native 58、Bionic 104、Jni 24、ApkJni 8、
GraphicsHost 6、GraphicsJava 4、Surface 4、GraphicsGuest 4 均通过。日志为 `P6-WSI-*.log`。

## P6 客体 Vulkan 交换链清屏

T13 后续增量在同一正例 APK 中，启动时完成两次真实 FIFO 交换链呈现，窗口从
`360x720` 改到 `424x752` 后再呈现一次。客体录制两次图像 barrier 和一次清屏，
等待真实 acquire fence、提交并等待队列，再检查两种 present 返回值。旧尺寸的交换链
在 acquire 时返回 `VK_ERROR_OUT_OF_DATE_KHR`；替换视图仍检查 surface 失效和有序销毁。
负例子进程发现不了 ICD。没有交换链像素回读、shader/缓冲区测试或驱动丢失注入。
System32 loader 未枚举 `VK_LAYER_KHRONOS_validation`，validation 为 `NOT_RUN`。
这仅是 Dozen 证据，不是厂商 Vulkan 或 G4 验收。

最终 Windows ARM64 运行：`VulkanWsi` 3 项通过（5.34 秒），APK SHA-256 为
`bc72336205b84b76d17c3e1e6229e2d5db5a99bc270a951b92bd7845e0d61b29`。
环境检查及 Build All 通过；Host 27、Java 43、Native 58、Bionic 104、Jni 24、
ApkJni 8、GraphicsHost 6、GraphicsJava 4、Surface 4、GraphicsGuest 4 均通过。
日志为 `P6-clear-*.log`。

后续 `VulkanWsi` 运行通过三项，APK SHA-256 为
`b20a19e2e30df83a6163c2610ff5f07a085d2fd7b79fab15c2a5544b38798c23`。
第二次呈现移至真实最小化及恢复之后，不增加启动或帧数。最小化 surface 报告零尺寸，
acquire 拒绝旧交换链，夹具恢复原尺寸后重建并呈现，resize 后再次重建呈现。
日志为 `T13-restore-directed.log`。

传输缓冲区增量在 ARM64 Dozen 上通过 `VulkanWsi` 三项检查（日志 `T13-transfer-directed.log`，
APK SHA-256 为 `9fbcdea8730a473a050c7e9b5dcbacad704ddaac1c5587e61d400a330bdb3a33`）。
原正例启动验证真实 Vulkan 填充，并在 transfer→host barrier 及队列完成后逐字核对 16 个值。
另验证外来分配、同步之前映射和已销毁缓冲区令牌的拒绝。没有新增帧或启动；
shader、通用图像和分配/调试回调仍为 `NOT_RUN`。

### 计算 pipeline 实验（未纳入交付）与图形管线验证

ARM64 T13 APK 原型和原生 Windows 对照在同一 Adreno 8cx Gen 3／Dozen 上调用
`vkCreateComputePipelines` 均返回 `VK_ERROR_OUT_OF_HOST_MEMORY`（`-1`）。对本机 Adreno 8cx Gen 3
（`30.0.4122.4000`）直接查询 D3D12 能力确认其 `HighestShaderModel=0x62` 且 `WaveLaneMin=64, WaveLaneMax=128`，
导致 Dozen 计算着色器生成的 subgroup 要求在 `ID3D12Device4::CreatePipelineState` 失败（而支持 SM 6.6+ 的微软 WARP 返回 `VK_SUCCESS`）。不交付计算入口。

相对地，`vkCreateGraphicsPipelines` 在同一块 Adreno 8cx Gen 3 + Dozen 上返回 `0`（成功）。
更新后的单次启动 `VulkanWsi` 夹具（`hello-vulkan-wsi.apk` SHA-256
`34563c4f14606a641a29c05d9921ed73792f9a55d6a2b9365d44c768e2ad107b`）用 NDK `glslc` 编译 SPIR-V 1.0
顶点与片元着色器，经 `VkRenderPass`/`VkFramebuffer` 渲染到独立的 `4x4` `VK_FORMAT_R8G8B8A8_UNORM`
`VkImage`，再拷贝到一致回读缓冲区并验证全部 16 个像素等于 `0xFFCC8822`；同时验证客体 `VkAllocationCallbacks`
（返回 `NULL` 拒绝与平衡释放）及 `VK_EXT_debug_report` 调试回调。`VK_LAYER_KHRONOS_validation` 仍为
`NOT_RUN`（本机未安装），厂商 ARM64 原生 Vulkan ICD 仍为 `BLOCKED`。

## P7 本地 CLI 包

Release CLI 及四个 DLL 均为 ARM64，不导入 Debug CRT。`Package` 四项通过：产物和源码清单、
无 JVM 时可检查 APK 但拒绝启动、doctor 配合外部 ARM64 JVM，以及真实 JNI APK 冷启动、
绘制位图后正常退出。测试解压到含中文和空格的新路径，使用全新的配置根目录及仅含 Windows
目录的 `PATH`。这验证了使用已有依赖的本地后端 ZIP，不代表干净机器或 G5 验收。
不捆绑前端、ANGLE DLL、ICD 或 JVM。发布、ANGLE 链接许可审核和独立 ARM64 机器复现仍待完成。

DEX 转换器在创建进程时原子加入随启动器退出的 Job Object。`DexJob` 暂停真实转换器 JVM 的
启动，只终止启动器；子进程在截止时间内退出，未发布转换 JAR。Job 配置、进程启动或等待失败时
记录 Win32 操作及错误码。这不是安全沙箱，也不是暂缓的前端进程管理；T14 长期稳定性仍为 `NOT_RUN`。

## 已知限制

- 共享 Windows hook 包括平台条件化的 CMake/SQLite 改动及 Windows 客体 DEX、Boot、AppClassLoader
  路由；其他宿主/客体实现位于 `runtime/platform/windows` 和 `runtime/guest`，
  Java 中另有宿主定义的 GuestNativeLoader。已实现及未绑定的宿主 native 见 [port-audit.md](port-audit.md)。
- 客体原生：G3 仅覆盖已声明 C/Bionic/JNI profile 及普通 API-30 夹具配方。C++ 展开、ELF TLS、动态卸载、应用生成库、额外 ClassLoader 及紧凑 API-24 RX 元数据仍不支持。客体 PC 边界仅覆盖识别出的客体故障，不覆盖宿主/JVM 故障或任意分支目标。普通 CFG 关闭；独立启用 CFG 的回归通过（[abi-compatibility.md](abi-compatibility.md)）。
- 这台电脑没有厂商 Vulkan 驱动：Vulkan 是基于 Direct3D 12 的 Mesa Dozen（[decisions.md](decisions.md)）。
- `CMakeLists.txt`、`AppClassLoader` 与 `native_sqlite.cpp` 改动后的 macOS 构建和 smoke：NOT_RUN（这里没有 Mac）；该分支只在 `WIN32` 下返回，Java 检查在未设置 `winapk.guestNative` 时不起作用，`_WIN32` 之外的 CoreFoundation 辅助函数没有改变。
- DPI：应用的 density 在启动时固定。把窗口移到另一缩放的显示器，或在运行中改变缩放，窗口会调整尺寸以保持其点数（`WM_DPICHANGED`），但应用保持最初的 density：NOT_RUN，也尚未作为 Android 的配置变更处理。
- 输入范围（`PLAN.md` §8.4）：一个指针（鼠标；没有多点触控或捏合），映射的按键，以及经 WM_CHAR / `--embed` 文本提交到达的任何字符。输入法的组字在输入过程中不显示在输入框里，只在提交时落入，与 macOS 相同；候选窗口在 Windows 默认的位置。未运行真实的输入法会话。
- 验证覆盖范围：单台物理 Windows 11 ARM64 机器（`t14-30min-baseline.json`：20 次启动——冷启动 2657.6 ms、DEX 转换 281 ms、热启动 p50 1850 ms / p95 2065.2 ms；100 次 resize/最小化恢复循环；1800 秒连续运行后预热后 commit 356,640 → 359,476 KB、句柄 361 → 359、线程 19 → 15 且正常退出码 0）。P8 宿主服务（`HostServices` 4/4 通过）、WASAPI 音频与实时默认设备重绑（`Audio` 3/3 通过）、硬件 Direct3D 12 Skia AGSL/RenderEffect（`Agsl` `T15` 3/3 通过，全部 11 项上游像素契约）以及随包 ARM64 ART（`ArtGuest` 12/12 通过、`TestRealARTRuntimeEmbed`、`TestRealARTGuestGLESEmbed`）均已在本机验证；ART 当前运行 AOSP C++ switch 解释器（`-Xint -Xusejit:false`，ARM64 `nterp`/JIT 留作后续独立里程碑）。`VK_LAYER_KHRONOS_validation`（`NOT_RUN`）、厂商原生 ARM64 Vulkan ICD（8cx Gen 3 上为 `BLOCKED`）、macOS smoke（`NOT_RUN`）及第二台设备复验仍开放。

## 独立 ART 回归

2026-12-03，Windows 11 ARM64 build 26300，Snapdragon Compute Platform，clang-cl 22.1.3 和 ARM64 OpenJDK 21.0.13。[ART 夹具指南](../../tests/windows-arm64/art/README.md)记录锁定的 Android 13 r84 输入、构建与对照命令。

| 检查 | 状态 | 证据 |
|---|---|---|
| 公开输入与全新 Release 构建 | PASS | 核验 28 个源码归档、34 个 Darwin 补丁前的文件和 13 项 SDK 运行输入。Windows 补丁应用于新源码树。从空构建目录编译 216 个 ART 单元，链接无未解析符号。工具超时后在原构建目录继续 Ninja。确认全部 32 个 EXE 和 DLL 为 ARM64 PE。 |
| CTest 与 E0 | PASS | 宿主测试 23/23。E0 创建与销毁 VM，完成 JNI 回调，退出码 0。GC 计数 0 → 1，对象从 `0x7004097f98` 移至 `0x700c001190`。验收记录中的五个已加载 DLL 的 SHA-256 与磁盘产物吻合。 |
| 双后端 DEX 夹具 | PASS | `DexSemantics`、`DexRuntimeSemantics` 和 `DexJniSemantics` 在新构建的解释器与 DEX → JVM 上输出一致。ART 确认发生显式 SemiSpace 收集，并核对实际加载的 JNI 夹具哈希。 |
| APK 试点与 macOS 回归 | NOT_RUN | 夹具结果尚未展示 APK 兼容性收益或 Framework 复用证据。实验覆盖独立 Windows PE JNI。 |

本地 `build/art-study/rebuild-004/` 保留 `runtime/compile.json`、`host/Testing/Temporary/LastTest.log`、`link-replay/link.log`、`e0/run/receipt.json`、`arm64-sha256.json` 和 `comparison/`。产品 `check-requirements.ps1`、`build.ps1 -Component All` 和 `test.ps1 -Suite Host` 在显式指定 ARM64 JDK 后通过。本实验未复跑产品门禁 G1–G5。

## ART APK Framework 探针

Windows 启动器的启动时钟记录两个后端的 Java 启动阶段。共享 Framework 资源视图缓存位于 Windows 运行时数据根目录下的 `fwview`。ART 在解码 Framework 资源行前筛选匹配的配置，并使用完整的平台引用索引解析资源 ID 和枚举名称。缓存验证模式将筛选结果与全量解析器的结果对照。

ART 为缓冲缓存读取提供 `FileInputStream.available()`，将 GC 后的堆空间余量设为 16–32 MiB 的目标范围。Canvas 未裁剪时，不透明填充和透明黑清屏直接更新位图，预热阶段的整幅替换省去 Skia 光栅的全量上传和回读。

在 Windows 11 ARM64 build 26300 上，以 N2 和 ANGLE D3D11 在 400×750 独立窗口运行公开的 MyAnime v1.9.9 APK。使用全新的 `--data-dir` 时，`fb7a172` 到日历首帧耗时 93.6 秒，两个优化构建分别实测得 20.5–21.2 秒。峰值工作集从 835.6 MiB 降到 700.9 MiB。分别复用数据根后，首帧耗时 11.7–12.1 秒，点击可进入文字正常的设置页。优化后的四次运行均退出 0。ART 跟踪显示，修改 Canvas 前每个早期预热帧的准备约耗时 410 毫秒，修改后的前两帧各约 19 毫秒。

无缓存时，Framework 资源视图构建从 38.2 秒降到 8.8–9.2 秒。重复启动用 680–708 毫秒读回该视图。全量解析对照与磁盘缓存往返验证均匹配 1,343 个样式和 10,869 个值。T11 调整尺寸跨过资源限定阈值时，资源视图重建从此前约 38 秒降到 7.9 秒，并通过重建表面后的像素断言。基线运行记录了 82 次分配触发的 GC，累计 20.9 秒；优化后的空缓存运行记录了 5 次，累计 1.4–1.5 秒。GC 时间与资源处理和绘制阶段有重叠。应用 ART 专用 Canvas 优化前，同一 APK 在启动优化版 JVM 上以全新数据根运行时耗时 11.2 秒。

Windows ART 为 Android libcore 提供 `remove`、64 位 `lseek` 和进程内 `setenv`。宿主在 ART 启动前创建应用包的数据目录，使 Framework 能创建 `files` 和 `cache` 目录。ART Activity 的 `onCreate` 抛出未捕获异常时，APK 进程报告 `APP_CRASHED`，退出码为 1。现有 ELF 与客体准入失败沿用原有类别。启动器在两个后端都将 APK 路径提供给 Framework 的呈现 SDK 选择逻辑。JVM 路径在 `Boot.run` 返回后最多等待 10 秒关闭虚拟机。若 JVM 挂起，进程报告 `APP_CRASHED`，退出码为 1。

从 GitHub 下载公开的 MyAnime v1.9.9 Flutter APK，核对发布方 SHA-256 `aef366db96cc893a4628ce0aef7abc0696d0696ad1d15c4abf22d8365b0b8f7e` 一致。更新后的构建使用 `--vm=jvm --native=restricted --profile=N2 --graphics=d3d11`，在 Adreno 8cx Gen 3、D3D11 驱动 `30.0.4122.4000` 上呈现 API 36，并在 13.4 秒后显示日历首页。点击进入设置页面，已通过 Win32 客户区截图确认。旧构建关闭窗口后 25 秒仍在运行。新构建记录 JVM 关闭超时，在 10.2 秒后以退出码 1 结束。 [MyAnime v1.9.9](https://github.com/YuanZhe-99/MyAnime/releases/tag/v1.9.9)

首次 ART 复测使用 `--vm=art --native=restricted --profile=N2 --graphics=d3d11`，MyAnime 呈现 API 36，初始化 Impeller OpenGLES，加载 `libmpv.so`，读取了 APK 签名块，Activity 启动推进到 `SurfaceView.surfaceCreated`。300 秒内 400×750 客户区一直为黑屏，关闭后 0.9 秒以退出码 0 结束。日志记录 Framework 持久化设置时无法使用 `java.nio.file` 默认提供者。T03 libcore 与失败报告、T09 受限 JNI、T11 独立窗口 GLES 和 `TestRealARTRuntimeEmbed` 已在该构建通过。

Win32 关窗现在给 Android Activity 销毁预留最多两秒，同时继续分派图形与窗口消息。使用同一 MyAnime APK，JVM 路径执行了 Flutter 的原生表面与引擎销毁，并在 1.7 秒后以退出码 0 结束。旧关窗流程的线程转储显示，`Boot.run` 返回后，客体仍有附着到 JVM 的非守护线程。关闭超时继续处理 Activity 销毁后仍有线程存活的应用。

ART libcore 适配层为 `File.renameTo` 提供同卷文件重命名与替换。Framework 的 `SharedPreferences` 写入新值前使用该操作保留旧文件。

ART 下的 `android.os.Process.myPid()` 通过 Android 引导类库的 `Os.getpid()` 获取 Windows 进程 ID。原先对 `ProcessHandle` 的调用在 Flutter 请求通知权限时失败，同时导致 Framework 的未捕获异常处理器无法记录该异常。修复后，Skia 仍会去宿主 ART 引导目录找字体。客体现在以 `ANDROID_ROOT=/system` 启动，通过现有只读映射解析字体。

最终在同一台 Windows ARM64 设备上使用 N2 和 ANGLE D3D11，分别以全新数据目录运行 MyAnime。两个后端的 Win32 客户区截图均可见日历首页、系统字体，以及点击后进入的设置页。ART 在 122.9 秒显示日历，关窗后 1.0 秒退出 0。JVM 在 12.4 秒显示日历，关窗后 0.8 秒退出 0。这次验证覆盖独立窗口启动、绘制、输入和退出。视频播放与嵌入式 ART GLES 未纳入本次运行。 [MyAnime v1.9.9](https://github.com/YuanZhe-99/MyAnime/releases/tag/v1.9.9)

2026-12-03，同一台 Windows ARM64 主机。`test_apk_framework.ps1` 使用转为 DEX 的产品 Framework 与 loader JAR，以及自有 `hello-java.apk`，验证通过。ART 注册 `winapk-bridge.dll`，复用 Mac.apk 的二进制 Manifest 和 ARSC 读取器，并通过以 Framework 为父加载器的 ART `PathClassLoader` 构造入口 Activity。资源读取覆盖含空格和中文的路径，缺失 APK 返回 `FileNotFoundException`。接入新的 r84 核心库注册后，E0 与 23 项 ART 宿主测试通过。

原有 `Boot.run` 读到清单后，在 JVM 专用的 `PathClassLoader(URL[], ClassLoader)` 构造器处停止。ART 启动分支直接使用 APK 路径并已进入 Framework 资源初始化。Windows 只读 NIO 映射探针关闭通道后，仍可在非对齐偏移读出 APK 签名。Framework 和应用中依赖 `java.nio.file` 的路径仍需受支持的文件系统提供者。Android 启动类库缺少 `java.awt.GraphicsEnvironment`，当前 Canvas 使用 Java2D。APK 生命周期、帧与嵌入仍待验证。探针与启动诊断见 [ART 夹具指南](../../tests/windows-arm64/art/README.md)。

Windows ARM64 `libjavacrypto.dll` 使用锁定的 Conscrypt 与 BoringSSL 源码构建。`test_apk_framework.ps1` 通过 ART 加载相邻 DLL，并用 `AndroidOpenSSL` 提供者核对 `abc` 的精确 SHA-256 摘要。同一构建通过 E0 的 VM 创建、移动 GC 和销毁检查。该探针覆盖摘要初始化与计算，TLS 和 Android Keystore 行为需独立验证。

接入 Conscrypt 后，首次 APK 运行进入 `AndroidKeyStoreProvider.install()`。改用双方支持的数值版 `java.security.Provider` 构造器并保留 ART 自带的 AndroidOpenSSL 提供者后，真实 `hello-java.apk` 进入 `MainActivity.onCreate`。Windows 窗口回调改用 JNI 1.6 后，观察到的空 `JNIEnv` 崩溃消失，探针进入 `onResume`。Framework 在 `onCreate` 抛错后继续，因此 T03 生命周期和呈现验收仍待完成。日志记录缺失 `java.awt.Font`、SQLite 数据目录失败与 `java.nio.file` 默认提供者初始化错误。早期启动失败还触发过 ART 线程退出断言。

自有 `hello-art-lifecycle.apk` 在实际 `Boot.run` 和 Win32 桥上单独通过资源与生命周期断言。APK 读取自身编译的字符串，同一个 Activity 依次记录 `lifecycle=onCreate-return` 和 `lifecycle=onResume`。内容由 Framework 创建默认窗口装饰。诊断探针在 120 秒后结束仍打开的进程，本次只验收资源和生命周期。

`test_win32_frames.ps1` 在 ART 解释器和现有 Win32 呈现器上通过。独立窗口客户区读回 RGB `2468ac` 并关闭。嵌入夹具经命令管道从 160×120 调整为 240×180，读回 RGBA `2468acff` 和 `ac6824ff`，再经同一管道停止。两个窗口循环均返回，进程退出码 0。T03 的 Canvas 控件、应用输入与前端重新挂接仍待验证。

Windows ART 放行 JNI 1.8 后，`test_skia_raster.ps1` 在 ART 中加载产品的 ARM64 Skiko DLL。原生 Skia 光栅表面的 16 个像素均读回预期 ARGB `ff2468ac`，进程退出码 0。同一运行时 DLL 通过 E0。探针使用显式的本机加载路径，结果仅覆盖光栅表面。Framework Canvas、文本、GLES 和 Vulkan 仍需各自验证。

扩展光栅探针还用 Windows Skiko 字体管理器解析 Segoe UI，并以 20 像素字号绘制 `ART`。读回确认预期区域内有白色字形，区域外保留蓝色底色。此项覆盖 Canvas 实现所需的本机字体和光栅操作。

显式启用的 Framework `Canvas` 现在通过 Skia 在可写 `ARGB_8888` 位图上绘制实心矩形。`test_framework_canvas.ps1` 在原生 ART 上逐一核对 96 个前景和背景像素，解除光栅绑定后退出码为 0。同一 ART 链接产物通过 E0。Win32 呈现器由独立探针验证。View 帧、`Canvas` 文本与变换、交互式 APK 验收仍待完成。

扩展后的 `test_framework_canvas.ps1` 验证了原生 Skia 平移、矩形求交裁剪、交集为空时绘制、变换与裁剪恢复，以及 `Canvas.drawText` 默认字体字形的可见像素和边界。在 ARM64 ART 上退出码为 0。旋转、缩放、文本排版和通用 Paint 模式仍需单独验证。本轮 ART 后端暂缓 Vulkan 验收。

`hello-art-view.apk` 夹具通过现有 Framework 运行应用自有 `View`。嵌入探针在 400×800 处读回预期中心像素 `ac6824ff`，并经真实管道向 Activity 传递按下和抬起事件。呈现省略逻辑计入 ART 绘制后，共享内存收到绿色重绘像素 `119933ff`。调整到 480×620 后仍读回绿色像素。首次停止在 VM 销毁时触发了 FLS 回调断言。让 Windows 线程清理开始后的键释放回调直接返回，`Boot.run` 正常返回，APK 进程退出码为 0。产品 Java 套件也通过全部 43 项。独立 E0 探针仍明确要求并记录 `DestroyJavaVM` 返回。

嵌入验收脚本在停止期间持续读取管道事件。完整运行在同一进程中通过指针、像素、调整尺寸和进程退出检查。同一 APK 在独立窗口响应 Win32 指针消息，客户区像素变为 RGB `119933`，关闭后退出码为 0。本地证据为 `build/art-study/art-view-embed-010/` 与 `build/art-study/art-view-standalone-001/` 下的 `frame.json` 和 `run/receipt.json`。

实验性产品入口 `winapk run --vm=art` 也能在独立窗口启动 View APK 并呈现 200×280 像素。`TestRealARTRuntimeEmbed` 通过 Go `Runtime.Launch` 使用同一产品入口，验证重新挂接 API、指针输入和调整尺寸后的连续出帧、提交字符 `界` 和 Back 的可见响应，以及停止后退出码为 0。管道 `OVERLAPPED` 缓冲区固定到 Windows 完成连接或确认取消。由于 VM 可能直到进程退出才释放 APK 与 Framework 文件，启动器将已核验输入存入按内容寻址的代码目录。

`test_guest_jni_art.ps1` 利用 ART 和自有 T09 APK 测试现有 Windows N1 ELF/JNI 桥。探针验证两次请求只执行一次 `JNI_OnLoad`、显式注册和导出绑定分别返回 1 和 43、嵌套 Java 回调以及拒绝未准入库。产品入口将主 APK 类加载器的库请求交给同一桥接层。ART 版的 `ApplicationInfo.nativeLibraryDir` 使用斜杠前缀，通过 Android 的绝对路径检查。原生桥按准入列表解析库名，并检查绝对路径请求是否位于该 APK 的暂存目录。

在 Windows 11 ARM64 build 26300 上，普通 T09 APK 通过产品 ART 入口报告 `native.value=43 checks=PASS matrix=PASS`。矩阵验证 `System` 和 `Runtime` 按库名及准入绝对路径加载、延迟导出绑定、显式 JNI 注册、Java 异常往返和客体工作线程挂接 ART。它还检查 `JNI_OnLoad` 版本错误、缺失库及无关绝对路径的拒绝。关闭原生模式启动 T09 时，CLI 在创建 ART 前返回 64。

T11 通过产品 ART 入口，使用 N2 和随构建提供的 ARM64 ANGLE `libEGL.dll`、`libGLESv2.dll` 与 D3D 编译器。渲染器报告 Qualcomm Adreno 8cx Gen 3、D3D11 驱动 `30.0.4122.4000`，最高 GLES 3.0。夹具验证了 360×720 的混合三角形中心像素、最小化时的 `EGL_BAD_SURFACE`、恢复后的 360×720 回读，以及 EGL 表面重建后的 424×752 回读。EGL 释放完成，进程退出码为 0。显式选择 Vulkan 时，CLI 在 ART 启动前返回 64。这次调整尺寸跨越了 Framework 资源限定阈值，在 Activity 线程同步重建索引约耗时 38 秒。测试给重建预留 90 秒并保留精确的像素和尺寸断言。该结果的范围限于独立窗口 T11。

前端交接构建使用产品版本 `0.1.7`、Mac.apk `93c0351`、Go `1.27.4` 和 MyGo `v0.10.0`。`check-requirements.ps1`、`build.ps1 -Component All`、`test.ps1 -Suite Host`、`test.ps1 -Suite ApkJni`、ART CTest（23/23）、E0 移动 GC 探针和 `TestRealARTRuntimeEmbed` 在 Windows ARM64 上通过。ART 链接包含 216 个运行时编译单元，未解析符号为零。宿主构建检查 ARM64 PE 文件，夹具构建检查 AArch64 客体 ELF 文件。前端使用同一构建中的 `winapk.exe`、同目录的桥接库、资源和配套 `bin/art`。

JVM 产品的 G0 至 G3 保持已记录的 `PASS` 状态。独立的 ART 启动、嵌入式 Java 夹具及受限 N1 APK 矩阵通过。G4 因缺少厂商原生 ARM64 Vulkan ICD 仍为 `BLOCKED`。本次交接的 ART Vulkan 运行测试、G5、D 发布层和 macOS 回归为 `NOT_RUN`。

工作区构建位于 `build/windows-arm64/bin/`。使用时将 `art/`、`angle/`、`guest/`、`skia/` 和 `tools/` 与 `winapk.exe` 及其 DLL 放在同一目录。`stage_winapk_art.ps1` 使用配套运行时和 Framework 输入暂存该布局。T09 和 T11 验收套件的本机日志位于 `build/windows-arm64/test-data/logs/`。 [构建及夹具命令](../../tests/windows-arm64/art/README.md)

## 前端中的 ART

2026-12-10，Windows 11 ARM64 build 26300、Snapdragon Compute Platform、自带 Java 运行时 21.0.13.1。用本仓库构建的前端（Go 1.27.4、MyGo v0.10.0）通过 `WINAPK_CLI` 连接 `build/windows-arm64/bin/` 中 `f32b29f` 的交接构建，使用单独的设置和应用数据文件夹。通过“添加 APK…”添加 `hello-art-view.apk`，并在应用详情中选择 ART（实验性），应用库条目随之保存 `"vm": "art"`。颜色是窗格或窗口内的屏幕像素。

| 检查 | 状态 | 证据 |
|---|---|---|
| ART 启动 | PASS | 窗格启动 `winapk run … --native=off --graphics=off --size 412x915 --vm=art`，标题栏显示“运行中 · ART” |
| 首帧 | PASS | ART 解释器在 0.3 秒后创建，启动后 53 秒出现首帧。窗格显示 `#2468ac` 背景上的 `#ac6824` |
| 点击 | PASS | 在窗格中点击后中心变为 `#119933` |
| 输入 `界` | PASS | 提交文本后中心变为 `#cc7711` |
| Back | PASS | 窗格的返回按钮和主窗口中的 Esc 使其变为 `#9132b0`；日志显示 `keyCode=4` |
| 调整尺寸 | PASS | 手机改为平板 1024×640：旧帧保持加边显示，约 37 秒后出现 1024×640 帧。切换为横屏在 36.5 秒内重建 Framework 资源索引，与 T11 相同 |
| 独立窗口及返回 | PASS | 双向 `Reattach` 保持同一进程。在独立窗口中点击变绿、Esc 变紫；回到窗格后点击和 `界` 仍会改变画面 |
| 停止 | PASS | 窗格显示“已停止”和“再次打开”；两次 ART 运行的退出码都是 0 |
| 切回 Java | PASS | 选择 Java 后条目中的 `vm` 被移除。下一次启动传入 `--graphics=auto` 且没有 `--vm`，创建了 JVM，3.3 秒后出现首帧，点击变绿，退出码为 0 |

这次运行发现了一个前端缺陷。应用从独立窗口移回窗格后，窗格第一次构建时还没有测得的空间，画面以替代比例显示，直到应用再次绘制。现在窗格会再请求一次构建。去掉这次构建时 `TestPaneFrameSizedOnFirstShow` 失败；重新构建的前端在同一台机器上立即以完整尺寸显示画面（第二次 ART 运行，以平板尺寸启动，65 秒后出现首帧）。帧在 `Window.Update` 之前复制到界面自有的缓冲区；直接显示运行时复用的缓冲区时 `TestFramesShowTheNewestCopy` 失败。`TestRealARTRuntimeEmbed` 用本仓库再次通过，耗时 97 秒。

停止时 ART 记录关闭警告（线程未分离、守护线程未挂起、条件变量仍有一个等待者），进程退出码仍为 0。两个后端的应用日志中每行都出现两次，与此次更改之前相同。未覆盖：拖动独立窗口边缘调整尺寸（在窗口角上拖动落到了画面上，成为一次点击）、ART 嵌入式 GLES、从前端以客体原生代码运行 ART、在前端显示真实的 ART 拒绝（由 `TestFailedARTReopensOnJava` 在替身运行时上覆盖）、Vulkan 和 G5。G4 仍为 `BLOCKED`；ART Vulkan、G5、D 层和 macOS 回归为 `NOT_RUN`。

## MyGo 1.0 前端

2026-12-10，Windows 11 ARM64 build 26300、Snapdragon Compute Platform、Adreno 8cx Gen 3、自带 Java 运行时 21.0.13.1。前端升级到 MyGo v1.0.0-beta.10（Go 1.27.5、Mac.apk `86d4005`），用 `go tool mygo build` 构建为 ARM64 PE（`AA64`），通过 `WINAPK_CLI` 连接 `build/windows-arm64/bin/winapk.exe`，使用单独的设置和应用数据文件夹。唯一的应用是 `hello-art-view.apk`。

| 检查 | 状态 | 证据 |
|---|---|---|
| 主页和添加应用 | PASS | 主页列出了该应用；在命令行中指定的 APK 打开了“添加应用”，“添加到应用库”添加了它 |
| Java 窗格 | PASS | “打开”在平板 1024 × 640 下按窗格比例显示夹具的画面；点击使其变绿；“旋转”使其转向 |
| 独立窗口及返回 | PASS | 先“在独立窗口中打开”，再“回到主窗口”，应用以完整比例回到窗格 |
| 拆分和详情 | PASS | 向右拆分出主页并保留焦点边框；“高级”写入 ART 和 Java 选择，ART 下“图形”变灰 |
| ART 窗格 | PASS | 在“高级”中选择；窗格显示“运行中 · ART”，首帧在启动约 55 秒后出现，点击使其变绿 |
| 设置 | PASS | 常规、运行时和关于正常显示（徽标、找到的 Java 运行时）；搜索筛选页面并保持焦点；深色主题重绘了所有视图；Esc 关闭面板 |
| 诊断 | PASS | 这台电脑分三栏排布，Vulkan 横跨两栏；应用日志显示该次运行，“只显示错误和警告”对其筛选；移入独立窗口再移回后保留页面和筛选 |
| 移除应用 | PASS | 确认对话框在保留和删除应用数据之间切换；选择删除后从测试用的应用数据文件夹中移除了应用及其数据 |

这次运行发现了一个移植引入的回归。未选择应用时打开应用日志，会显示第一个应用的运行，但工具栏（复制日志、保存以提交错误报告…）保持禁用：回退值只在构建下方日志时写入模型，此时工具栏已经读取过模型，而 MyGo 1.0 不会因为构建期间的写入重新生成视图。现在显示的应用和运行在不写入模型的情况下得出（`diagShown`）；去掉这一点时 `TestAppLogsToolbarFollowsShownRun` 失败。有一次选择“更改 … 的打开方式…”后，主窗口没有显示内容；在新实例中重试相同步骤两次（其中一次同样从命令行启动）都显示了详情，也没有记录任何内容。“打开”的 ▾ 菜单是系统菜单，只显示标签，因此设计中的副标题和“默认”标记不显示；MyGo v0.11.1 也是如此。平板竖屏时，应用的独立窗口按应用的屏幕尺寸打开，高于这块屏幕，标题栏位于屏幕顶边之上；这次升级没有改动窗口尺寸。未覆盖：系统剪贴板上的“复制版本”和“复制日志”、真实的 ART 拒绝、客体原生代码、Vulkan 和 G5。G4 仍为 `BLOCKED`；G5、D 层和 macOS 回归为 `NOT_RUN`。

## 运行时独立窗口衔接与 MyAnime 验收

2026-12-10，Windows 11 ARM64 build 26300.9974、Snapdragon Compute Platform、Qualcomm Adreno 8cx Gen 3（D3D11 驱动 `30.0.4122.4000`，Dozen Vulkan 1.2.359）、自带 Java 运行时 21.0.13.1。产品版本 `0.1.7`、Mac.apk `86d4005`、Go `1.27.5`、MyGo `v1.0.0-beta.10`，构建为 ARM64 PE（`0xAA64`），经 `WINAPK_CLI` 连接 `build/windows-arm64/bin/` 中 `982c629` 的构建，使用独立的测试设置和应用数据目录。本次补齐了 `LaunchSpec.RuntimeWindow` 与显式的“在运行时独立窗口中打开”入口（不传 `--embed`、使用 `CREATE_NO_WINDOW`、基于 `WinApkAppWindow` 可见性与 `stderr` 的状态跟踪、`WM_CLOSE` 停止与 `Process.Focus`），使前端能调用已验收的 ART + N2 + ANGLE D3D11 独立窗口路径，同时保持 N2 受限原生代码由用户选择。

| 检查 | 状态 | 证据 |
|---|---|---|
| `hello-art-view.apk` ART 窗格、输入、旋转与调整尺寸 | PASS | `--embed … --native=off --graphics=off --size 412x915 --vm=art`；首帧 18.4 秒出现 `#2468AC` 上的 `#AC6824`（运行中 · ART）；点击变 `#119933`；输入 `界` 变 `#CC7711`；返回变 `#9132B0`；12.4 秒旋转为横屏（`298×666` → `912×410`）；13.6 秒切换平板 `1024 × 640`（`416×666`） |
| `hello-art-view.apk` 双向迁移、停止与切回 Java | PASS | 窗格 ↔ MyGo 独立窗口双向 `Reattach` 保持同一 `winapk.exe` PID（`16416`）；独立窗口点击变绿、回窗格输入 `界` 变 `#CC7711`；停止在 2.4 秒后退出码 0（已停止 / 再次打开）；切回 Java 后移除 `vm`，传入 `--graphics=auto`（首帧 4.1 秒、点击变绿、退出 0） |
| 真实运行时 ART 启动拒绝与手动切回 Java | PASS | `hello-jni.apk` 在 ART 嵌入模式（`--graphics=off --profile=N2`）于 0.4 秒被拒绝（退出码 64，`APK_UNSUPPORTED`）；窗格用平常话说明并提供“改用 Java 并重新打开”，不暴露原始类别；诊断页显示 `APK_UNSUPPORTED`、`exit 64 · ART` 及拒绝日志；点击“改用 Java 并重新打开”后清除 `vm`，JVM 运行 `matrix=PASS` 且退出码 0 |
| MyAnime v1.9.9 CLI 基线复现（`982c629`） | PASS | GitHub Release 原版 APK（SHA-256 `aef366db…b8f7e`），`--vm=art --native=restricted --profile=N2 --graphics=d3d11`（`400×750`）：空数据根首帧 21.8 秒（峰值 700.8 MiB），复用数据根 11.7 秒（峰值 703.9 MiB）；JVM 冷启动 10.3 秒；均呈现日历首页、系统字体与点击后的设置页，0.7–1.1 秒退出 0 |
| MyAnime v1.9.9 前端 ART 运行时独立窗口 | PASS | 用户选择受限 N2 并设置 ART + Direct3D 11，经“在运行时独立窗口中打开”启动（`--native=restricted --graphics=d3d11 --size 412x915 --vm=art --profile=N2`，无 `--embed`）；空数据根首帧 20.7 秒，日历、字体和设置点击截图核验通过，关窗 1.0 秒退出 0，诊断保留完整日志；复用数据根 11.5 秒，经前端“停止”（`WM_CLOSE`）1.5 秒退出 0，界面回到已停止 |
| MyAnime v1.9.9 前端 JVM 运行时独立窗口回归 | PASS | 在详情切回 Java，经“在运行时独立窗口中打开”启动（`--native=restricted --graphics=d3d11 --size 412x915 --profile=N2`，无 `--vm=art`、无 `--embed`）；日历首帧 9.0 秒，字体与设置点击核验通过，关窗 0.6 秒退出 0 |
| Go、MyGo 与嵌入套件 | PASS | `gofmt`、`go vet`、`go test`（含 `CGO_ENABLED=0`）、`mygo vet`、`mygo i18n check`（429 条消息）、`checkdocs`、`TestRealARTRuntimeEmbed`（30.9 秒）和 `TestRealRuntimeEmbed`（19.7 秒）全部通过 |

此前启动 `winapk.exe` 使用了 `HideWindow: true`（`STARTF_USESHOWWINDOW` / `SW_HIDE`），导致 Windows 抑制运行时独立窗口的首次 `ShowWindow`；将 `hideConsole` 改为 `CREATE_NO_WINDOW` 后修复该问题并保持无控制台窗口。改动前对 `hello-jni.apk` 做拒绝测试时，复现过一次已知的 MyGo `v1.0.0-beta.10` 原生弹出菜单后局部重绘缺陷（仅脏区绘制、控件仍可通过 UIA 响应）；改动后重跑与 MyAnime 运行中未再出现。本轮范围之外：ART 嵌入式 GLES、MyAnime 视频/WebView、客体 Vulkan/G4（`BLOCKED`）、G5（`NOT_RUN`）、D 层（`NOT_RUN`）和 macOS 回归（`NOT_RUN`）。

## 集成 ART 运行时打包验收

2026-12-11，Windows 11 ARM64 build 26300、Snapdragon Compute Platform、Adreno 8cx Gen 3、JDK 21.0.13.0.2（`WINAPK_JAVA_HOME`）、clang-cl 22.1.3、MSVC 14.51.36231、Go `1.27.5`、MyGo `v1.0.0-beta.11`、Mac.apk `86d4005`。ARM64 Android 13 r84 ART 运行时已从独立手动暂存整合入产品构建（`build.ps1 -Component Art` / `-Component All`）、`stage-app-resources.ps1`、`package.ps1` 与 GitHub Actions CI，由纯 Go 工具 `tools/artprep` 按需拉取并校验 AOSP r84（`tests/windows-arm64/art/aosp-tree-sha256.json`）、`art-darwin`（`763fab2`）与 Android 33 SDK ext4/APEX 启动输入，无需 WSL、Python 或 `debugfs`。

| 检查 | 状态 | 证据 |
|---|---|---|
| `tools/artprep` 纯 Go 提取与源码装配 | PASS | 直接从 `system.img`（`ext4`）提取全部 13 份锁定 SDK 33 APEX 文件并校验 SHA-256；在原生 NTFS 上拉取并校验全部 18 个必需 AOSP r84 仓库 + 34 个 Darwin 前置哈希，顺利应用 `r84-windows.patch`；`go test ./tools/artprep`（CGO 与 `CGO_ENABLED=0`）通过 |
| `build.ps1 -Component Art` 与 `-Component All` | PASS | 编译 5 个 Release ARM64 ART DLL（`libart-link-probe.dll`、`libicu_jni.dll`、`libjavacore.dll`、`libjavacrypto.dll`、`libopenjdk.dll`），通过 23/23 宿主 CTest 与 E0 移动 GC 探针，经 D8 转换 `framework.jar`，复用 `bin/skia/skiko-windows-arm64.dll`（节省 22.2 MB）并镜像至 Debug 与 Release 宿主目录 |
| `test.ps1 -Suite Host`、`Native`、`Bionic`、`Jni`、`DexJob`、`ArtGuest` | PASS | `T01.art.inventory`（`files=True`，18 个 ARM64 PE）、全部 `T03.art.*` / `T09.art.*` / `T11.art-d3d11` 检查以及 `TestRealARTRuntimeEmbed`（32.5 秒）全部通过 |
| NSIS 安装包与便携 Bundle ZIP（`T14.package.*`） | PASS | `mygo build -platform windows/arm64` 生成 `windows-arm64-apk-setup-*.exe`（73.3 MB）；`package.ps1 -Target Bundle` 生成 113.4 MB ZIP（143 个载荷文件、16 个 ARM64 PE）；`T14.package.art` 在无 Java 环境的全新中文解压目录中运行 `hello-art-view.apk`，渲染 100% 非零位图帧并正常退出 0 |

首次运行 `T14.package.art` 捕获到一个仅在 Release 构建复现的 UCRT 缺陷：Release `winapk.exe` 与 `libicu_jni.dll`/`libjavacore.dll` 共用 `ucrtbase.dll`，其缓存的 `_wdupenv_s` 环境未同步 `SetEnvironmentVariableW(L"ANDROID_I18N_ROOT", ...)`。修改 `run.cpp`（`SetProcessEnv` 同时调用 `SetEnvironmentVariableW` 与 `_wputenv_s`）并将 `icu_jni_entry_windows.cpp`、`javacore_entry_windows.cpp` 改为 `GetEnvironmentVariableW` 后问题修复，并由 `T14.package.art`、`ArtGuest` 与 `TestRealARTRuntimeEmbed` 复验通过。GitHub Actions CI 首次运行无头 `TestRealARTRuntimeEmbed`（工作区在 `D:`、`t.TempDir()` 在 `C:`）时又捕获到一个跨盘符缺陷：Android `AndroidDataFiles.generateIcuDataPath()` 用 `:` 拼接 `ANDROID_DATA`、`ANDROID_TZDATA_ROOT` 与 `ANDROID_I18N_ROOT`，导致运行时与应用数据位于不同盘符时 `ICUBinary` 把盘符（`D:`）拆断。在 `run.cpp` 新增 `StageArtInputs`（同盘用无 `:` 相对路径、跨盘在应用数据根下按内容哈希 `.art-inputs-<hash>` 一次性暂存 6 份 ICU/tzdata 数据文件，并统一 `ANDROID_DATA=../../android`）后修复，已在 `W:` → `C:` 及真实 `C:` → `D:` 跨盘运行中通过 `TestRealARTRuntimeEmbed`（37.4 秒）验证。本机 GPU 的 Dozen 转译 Vulkan 驱动上客体 Vulkan / G4 仍为 `BLOCKED`；macOS 回归为 `NOT_RUN`。

## 窗格内开箱即用 ART、诊断展示与依赖引导

2026-12-11，Windows 11 ARM64 build 26300.9974、Snapdragon Compute Platform、Qualcomm Adreno 8cx Gen 3（D3D11 驱动 `30.0.4122.4000`，Dozen Vulkan 1.2.359）、Go `1.27.5`、MyGo `v1.0.0-beta.11`、Mac.apk `86d4005`。

| 检查 | 状态 | 证据 |
|---|---|---|
| 窗格嵌入式 ART + N2 + ANGLE D3D11（`TestRealARTGuestGLESEmbed`） | PASS | `hello-guest-gles.apk` 以 `--embed --vm=art --native=restricted --profile=N2 --graphics=d3d11` 启动（`22.2 秒`）：`backend=gles-d3d11`，360×720 共享内存 RGBA8 混合像素匹配，双向 `Reattach` 成功，正常 `Stop` 退出 0 |
| `winapk doctor` ART 清单与 `run --vm=art --graphics=auto` | PASS | `test.ps1 -Suite Host`（37/37 PASS，`T01.art.inventory files=True base=android-13.0.0_r84 missing=0`）与 `-Suite ArtGuest`（12/12 PASS，含 `T09.art.opt-in` 与显式 Vulkan 的 `T11.art.backend-refusal`） |
| 前端诊断、设置、VC++ 检测与 ART 一键恢复 | PASS | `go test ./...` 与 `CGO_ENABLED=0 go test ./...`、`TestARTOutOfBoxPaneDiagnosticsSettingsAndRecovery`（并经 6 卡诊断网格、设置 › 运行时 ART 区块、ART 拒绝恢复卡片与 VC++ ARM64 引导横幅截图目视核验）、`mygo vet`、`mygo i18n check -generated`（469 条消息）与 `checkdocs` |

目视检查 ART Vulkan 拒绝恢复卡片截图时捕获到 420 点卡片宽度下按钮右溢；将恢复卡片加宽至 480 点并启用行换行后修复（已重新截图确认）。本机 GPU 的 Dozen 转译驱动上客体 Vulkan / G4 仍为 `BLOCKED`；G5 第二台设备复现与 macOS 回归仍为 `NOT_RUN`。

## ART 启动、光栅画布与实时窗口缩放优化

2026-12-11，Windows 11 ARM64 build 26300.9974、Snapdragon Compute Platform、Qualcomm Adreno 8cx Gen 3（D3D11 驱动 `30.0.4122.4000`，Dozen Vulkan 1.2.359）、Go `1.27.5`、MyGo `v1.0.0-beta.11`、Mac.apk `86d4005`。

| 检查 | 状态 | 证据 |
|---|---|---|
| Framework 引用索引磁盘缓存（`fw-*.idx`）、`ArscReader` 热路径与 ART GC 调优 | PASS | 热启动 ART 从 `9.89 秒` 降至 `2.82 秒`（`hello-guest-gles.apk`，`T11: PASS`）与 `2.88 秒`（`hello-art-view.apk`），`framework resource table` 磁盘缓存读回仅 `355 ms`（原约 `7.5 秒`）；冷启动从 `21.54 秒` 降至 `15.13 秒`；跨配置桶首次重建 `fwview` 从 `11.7–12.6 秒` 降至 `5.05 秒`（命中缓存后 `0.87–0.90 秒`）；`test.ps1 -Suite Host`（37/37 PASS）与 `-Suite ArtGuest`（12/12 PASS，含 `T03.art.framework-cache`） |
| 原生 ARM64 `ArtRasterCanvas` 裁剪区像素同步与字体缓存 | PASS | `hello-art-view.apk` 首个 400×800 帧渲染耗时从 `3.06 秒` 降至约 `230 ms`（稳态 `< 5 ms`）；`TestRealARTRuntimeEmbed`（冷启 + 绘图 + 点击 + 突发缩放 `(440,660)→(460,640)→(480,620)` + 输入法 + 返回 + 退出）从 `40.76 秒` 降至 `22.77 秒` |
| 前端实时缩放防抖、`embed.cpp` 合并、`WM_ENTERSIZEMOVE`/`WM_EXITSIZEMOVE` 与缩放加载遮罩 | PASS | `TestLiveResizeDebounceAndOverlay`（并经 `resizing-overlay.png` 截图目视确认半透明遮罩与居中加载卡片，不卸载 `ui.Image`）、`TestRealARTGuestGLESEmbed`（`17.19 秒`）、`TestRealRuntimeEmbed`（`24.00 秒`）、`go test ./...`、`CGO_ENABLED=0 go test ./...`、`mygo vet`、`mygo i18n check -generated`（471 条消息）与 `checkdocs` |

ART 当前仍运行 AOSP C++ switch 解释器（`-Xint -Xusejit:false`）；移植 ARM64 `nterp` / JIT 属于单独的后续运行时里程碑，需在严格不触碰 `x18` 与 `TPIDR_EL0` 的前提下补齐 quick-code ABI、Windows SEH 展开元数据与 W^X/CFG 代码缓存集成。本机 GPU 的 Dozen 转译驱动上客体 Vulkan / G4 仍为 `BLOCKED`；G5 第二台设备复现与 macOS 回归仍为 `NOT_RUN`。
