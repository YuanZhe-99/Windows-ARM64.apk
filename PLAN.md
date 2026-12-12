# PLAN：Windows-ARM64.apk — Windows ARM64 与 x64 运行时

> 交付对象：负责实施的 Coding Agent。本文是一份实施计划，不代表移植已完成或已验证。
>
> 目标：在 Windows 11 ARM64 上，以 Windows 原生进程运行选定的 Android APK；复用 Mac.apk 的 DEX → JVM 与 Android Framework 实现，逐步建立 Android ARM64 ELF、Bionic、JNI 和图形兼容层。
>
> 图形方向：Android Vulkan → ABI/WSI 适配 → Windows 原生 Vulkan；Android OpenGL ES/EGL → ANGLE → Vulkan。ANGLE/D3D11 是独立、可配置的备选后端。

## 当前状态（2026-12-11）

当前产品版本为 `v0.2.4`，合入的 Mac.apk 为 `86d4005`。版本变更见[版本历史](doc/zh-cn/version-history.md)。下表为 ARM64 基线；x64 独立验收见 §22。

| 关卡 / 层级 | 状态 | 已有证据与待办 |
| --- | --- | --- |
| G0 宿主、G1 / A Java、G2 原生最小执行、G3 / B 原生集成 | `PASS` | Windows 11 ARM64 真机通过已声明的 Java、ELF/ABI、C/Bionic 和 JNI 范围。见[平台验收记录](doc/zh-cn/platform-notes.md)。 |
| G4 / C 图形 | `NOT_RUN` | 本轮跳过 Vulkan 验收，保留历史结果和独立的 D3D11 测试。见[图形能力](doc/zh-cn/graphics-capabilities.md)。 |
| G5 / D 实验版独立复现 | `NOT_RUN` | ARM64 实验包、NSIS、签名发布流程和单机 30 分钟 T14 已验证。仍需第二台 Windows ARM64 设备按 §14 复现。见[平台验收记录](doc/zh-cn/platform-notes.md)。 |
| macOS 回归 | `NOT_RUN`（本轮跳过） | 暂缓 Apple Silicon 构建与冒烟测试。 |

ARM64 ART 已随包交付，解释器、APK 试点及限制见 §20 和 ADR-0006。

2026-12-10 用复杂 Flutter APK 试跑 ART 与 JVM，发现的问题已交接，见 §20“复杂 Flutter APK 试跑交接”和 §19。

- [Mac.apk 上游仓库](https://github.com/kksimp/Mac.apk)。实际合入的提交见 [build-lock.json](build-lock.json)，入口核对与移植审计见[上游契约](doc/zh-cn/upstream.md)和[移植审计](doc/zh-cn/port-audit.md)。
- Mac.apk、Go 和 MyGo 的跟进流程见 [AGENTS.md](AGENTS.md)。
- 产品名称为 **Windows-ARM64.apk**，`winapk` 用于内部 CLI 和构建标识。

## 1. 给 Coding Agent 的执行要求

1. 先完成 P0 的代码与环境盘点，再以小范围提交推进；每一步必须能说明修改位置、行为变化和验证证据。
2. 复用已有 DEX 转换器、Framework 和 APK/资源解析逻辑。优先抽取平台接口，避免另写一套 Android Framework。
3. 将“宿主 Windows ARM64 代码”和“客体 Android ARM64 代码”视为两个 ABI 域。相同指令集不等于相同运行环境。
4. 将原生执行验证提前到 P2。P2 可以在 P0 后独立开展，不必等基础界面全部完成；不让 UI 投入掩盖原生路线的不确定性。
5. 保留纯 Java APK 的独立交付路径。原生执行尚未通过时，该路径仍应能构建、运行、测试和发布实验包。
6. 不以加载成功、窗口出现、空实现返回成功代替功能完成。每个阶段都要有可复现的功能样例和失败样例。
7. 运行时不依赖 WSA、WSL、Android 虚拟机、Android 系统镜像或完整 Linux 用户空间。使用 JVM 是本方案既定设计，与“不启动 Android 虚拟机”并不矛盾。
8. 第一阶段支持自建、可审计的测试 APK/ELF；不承诺任意 APK、商业游戏、保护壳、ART 私有接口或完整 Android 系统兼容性。
9. 默认不实现 ARM32 重编译、通用二进制翻译或通用指令模拟。若原生路线必须依赖这些能力，先提交架构决策和独立实验结果，不把它们悄悄加入 MVP。
10. 实现普通适配和修复不需要反复确认。确实受硬件、依赖或架构选择阻塞时，记录证据、完成不受影响的工作，再提出具体问题。

## 2. 目标、范围和交付层级

### 2.1 成功定义

| 交付层级 | 可观察结果 | 不代表什么 |
| --- | --- | --- |
| A：Java MVP | 原生 Windows ARM64 JVM 运行由 APK 转换得到的代码；基础 Activity、资源、窗口、输入和本地存储可用 | 不代表 APK 内的 Android `.so` 可运行 |
| B：Native PoC | 受支持的 `arm64-v8a` ELF 经自定义加载器运行；JNI 双向调用、有限 libc/线程/TLS 场景通过 | 不代表任意 Bionic、Linux syscall 或 C++ 库兼容 |
| C：Graphics PoC | GLES 样例经 ANGLE/Vulkan 呈现；Android Vulkan 样例经 Windows 原生 Vulkan 呈现 | 不代表 Android 图形扩展、硬件缓冲和跨 API 共享全部支持 |
| D：可交付实验版本 | A、B、C 的测试资产、依赖、日志和启动入口可在干净 ARM64 机器上复现 | 不代表生产级 APK 平台或安全沙箱 |

不要把 A 标注为 B/C/D 已完成。最终报告按层级分别列出 `PASS / FAIL / BLOCKED / NOT_RUN`。

### 2.2 第一轮必须覆盖

- Windows 11 ARM64 原生进程、原生 ARM64 JVM 和原生 ARM64 宿主 DLL。
- 先以单 APK 验证，每个 APK 一个独立运行时进程；支持在程序主窗口内的手机式窗格中打开，也支持独立窗口打开。
- Java/Kotlin 经 DEX → JVM 的既有路线；先用无应用原生库的简单 Java APK建立基线。
- 基础 View/Canvas 呈现、点击、键盘、返回、窗口尺寸变化和数据持久化。
- ELF64/AArch64 `ET_DYN` 的受限加载、重定位、依赖解析和入口调用。
- 有明确能力清单的 Bionic/JNI 桥。
- Vulkan 驱动探测、Win32 WSI、ANGLE/Vulkan GLES，以及独立的客体 Vulkan 桥。
- 可重复构建、测试夹具、结构化能力报告和兼容性报告。

这里的“纯 Java APK”指应用不携带或依赖客体 Android 原生库，并不表示宿主不需要 JNI、JDK 本地库、字体或位图呈现组件。

### 2.3 明确后置

- ARM32/Thumb、32 位 x86 Android 应用原生代码。x86_64 见 §22。
- 任意 ELF 可执行程序、`fork/exec`、完整 Binder 服务、Linux 进程模型。
- ART 内部对象布局、ART JIT、应用自生成机器码、通用自修改代码。
- 通用 POSIX 信号兼容、跨 Windows/Android C++ 运行库异常展开。
- AHardwareBuffer 完整互操作、视频零拷贝、完整多 Surface 合成。
- Google Play Services、DRM、设备完整性认证和反作弊兼容。
- 摄像头、麦克风、定位、传感器、WebView、媒体编解码的完整实现。
- 安装商店、自动更新、MSIX、文件关联和高级管理功能。

### 2.4 产品前端与设计交接

- **名称与前端：** 本程序名为 `Windows-ARM64.apk`，程序本身的前端使用 **MyGo**。
- **两种打开方式：** App 可以在主窗口内一个类似手机模拟器的窗格中打开，也可以作为独立窗口打开。手机式窗格是呈现形式，底层仍沿用本文的原生兼容运行时。
- **设计交接：** 由设计 Agent **参考 Kyokai**，具体设计主窗口、App 展示窗格、独立窗口以及打开方式的选择交互；本 PLAN 不预设详细布局和视觉样式。
- **实现边界：** MyGo 负责产品前端，运行时保留独立进程及窗口/Surface 接口；嵌入呈现的具体接入方式由 Coding Agent 配合设计方案验证，不预设必须使用某一种窗口嵌入技术。
- **用户已确定的设计决定（2026-11-03，设计稿见 `design/`）：**
  1. 与 Kyokai 一致：Library 是主页（Home）窗格；每个打开的 App 是主窗口内的独立小窗格，可同时打开多个、分组并排/上下拆分，也可移到独立窗口。
  2. App 在窗格与独立窗口之间移动时尽量不重启，具体取决于运行时能否转移窗口/Surface；做不到时改为“在…中重新打开”。
  3. 关闭主窗口时，窗格中的 App 随之停止，独立窗口中的 App 默认继续运行；窗格中仍有运行的 App 时先提醒确认。
  4. 应用数据目录允许用户移动，具体取决于运行时支持。
  5. 原生执行 profile（N0/N1/N2）在高级设置中可调整（单个 App 与默认值）。
  6. 找不到 Java 时，程序自行安装一个仅供本程序使用的独立 Java 运行时（JRE 或 JDK，放在自己的目录），不修改系统 Java、PATH 或环境变量；APK 检查是否需要 JVM 取决于运行时实现。
  7. 诊断与截图中可以显示真实 GPU 名称。
  8. 诊断（Diagnostics）与 Kyokai 的状态窗格一致，作为窗格出现在“Open”列表中，而不是 Settings 那样的整页面板。
  9. 独立 Java 运行时的来源不限（设计稿默认 Microsoft Build of OpenJDK 21，任一合适的 ARM64 构建均可），可以自动更新（默认开启，校验同首次下载）；程序本身仍不自动更新。

## 3. 已核实事实与待验证假设

### 3.1 上游代码定位

以下是本计划核查时上游提交中实际存在的入口，不是建议新建的目录。

| 上游路径 | 本次核查所得 | 移植动作 |
| --- | --- | --- |
| `runtime/java/`、`runtime/java/com/macapk/dex/` | Framework 与 DEX 转换逻辑在 Java 侧 | 保留主体，隔离平台调用和路径假设 |
| `runtime/java/com/macapk/loader/Boot.java` | 启动流程包含 `NativeCocoa`、本地库和 macOS 路径耦合 | 拆出宿主启动服务，保留应用生命周期 |
| `runtime/java/com/macapk/loader/NativeCocoa.java` | 大量窗口、Surface、呈现和宿主服务 JNI 方法 | 新增平台中立入口，渐进替换调用 |
| `runtime/src/jvm_loader.cpp` | JVM 嵌入和运行时选项依赖 macOS 加载环境 | 实现 Windows JVM 加载与选项选择 |
| `runtime/CMakeLists.txt` | 顶层直接启用 OBJCXX，包含 Apple 依赖和 Homebrew 路径 | 平台条件化语言、源文件、链接和依赖发现 |
| `runtime/translator/src/arm64_native.cpp` | ELF 映射/重定位与 macOS 内存、寄存器、补丁机制交织 | 复用解析算法，分离宿主内存与执行策略 |
| `runtime/translator/src/arm64_pack.cpp`、`arm64_macho_emit.cpp` | 现有链路包含 Mach-O 包装产物 | Windows 改用宿主 PE 桥和虚拟客体库注册 |
| `runtime/translator/src/bionic_shim.cpp` | Bionic/系统调用/线程等桥接与 Darwin 机制耦合 | 按能力拆分，不整文件机械替换 |
| `runtime/translator/src/bionic_shim_vulkan.cpp` | 已有面向 MoltenVK/Metal Surface 的客体 Vulkan 适配 | 保留可复用的扩展处理思路，新增 Win32 后端 |
| `runtime/src/angle_glue.cpp`、`gles_bridge.cpp` | 已有 GLES/ANGLE 桥入口 | 分离宿主表面、后端选择和客体 ABI |

入口依据：[构建定义](https://github.com/kksimp/Mac.apk/blob/f87be03575a79c7eeed578f421ee852bf99a814b/runtime/CMakeLists.txt)、[原生加载器](https://github.com/kksimp/Mac.apk/blob/f87be03575a79c7eeed578f421ee852bf99a814b/runtime/translator/src/arm64_native.cpp)、[客体 Vulkan 桥](https://github.com/kksimp/Mac.apk/blob/f87be03575a79c7eeed578f421ee852bf99a814b/runtime/translator/src/bionic_shim_vulkan.cpp)。

上游构建说明明确区分：基础 Canvas 仍使用 Java2D，AGSL/RenderEffect 通过 Skia 的 Metal GPU 后端执行并回读。因此 Windows 计划不能把“基础 Canvas”“GLES”“Vulkan”“AGSL”视作一个替换 Metal 的任务。[上游 BUILDING.md](https://github.com/kksimp/Mac.apk/blob/f87be03575a79c7eeed578f421ee852bf99a814b/BUILDING.md)

### 3.2 不应继承为结论的假设

- “Windows ARM64 与 Android ARM64 都是 AArch64，因此 `.so` 可以直接调用”：必须经过 ABI、加载器、TLS 和系统调用验证。
- “某款 Qualcomm GPU 已认证 Vulkan，因此当前设备可用”：以当前机器的 ARM64 Vulkan Loader、ICD、功能与呈现探测结果为准。
- “Android `x18` 一定被所有应用使用”：NDK 通常保留它，具体二进制必须检查；也不能因为没发现使用就宣布整个程序兼容。
- “上游注释中的 TLS/x18 描述就是 Android 平台规范”：上游可能描述自己的重写后状态或特定应用行为；标准行为按 Android/AOSP 文档与实测确认。
- “Vulkan 原生支持意味着不用做桥接”：仍有 ABI、函数指针、回调、扩展筛选、Surface、生命周期和同步适配。
- “ANGLE 与客体都使用 Vulkan 就能共享所有资源”：独立 instance/device、分配器和同步对象仍然需要设计，MVP 不做隐式共享。

## 4. 架构决策

### 4.1 默认技术选择

| 项目 | 默认方案 | 采用条件/限制 |
| --- | --- | --- |
| 宿主架构 | 原生 ARM64 PE/COFF | 第一轮不用 ARM64EC 混合 ABI |
| 宿主语言 | 沿用 C/C++ 和 Java | Objective-C++ 仅留在 macOS 目标中 |
| 产品前端 | MyGo | 名称为 `Windows-ARM64.apk`；由设计 Agent 参考 Kyokai 设计双模式打开体验 |
| 运行时窗口后端 | Win32 `HWND` 与消息循环 | 服务于主窗口内窗格或独立窗口呈现，与 MyGo 产品前端分层 |
| JVM | 可获得、可再分发的 Windows ARM64 OpenJDK 21 构建作为首选 | P0 核实版本、模块、JNI 和 AWT/Java2D；确有不兼容再通过 ADR 调整 |
| 构建 | CMake + Ninja + Windows SDK；优先 clang-cl 工具链 | 宿主与 NDK 客体工具链分开；汇编按实际目标格式编译 |
| 基础 Canvas | 复用 Java2D 离屏渲染，Win32 位图呈现 | 明确是基础路径，不宣称 GPU Canvas 完成 |
| GLES/EGL | Windows ARM64 ANGLE，Vulkan 优先 | D3D11 备选需独立测量与能力记录 |
| 客体 Vulkan | Windows Vulkan Loader/ICD | 不引入 MoltenVK，不把 Android 扩展直接透传给 Windows |
| Skia/AGSL | 后期构建 Windows ARM64 Skia GPU 桥 | 优先验证 Vulkan；不可直接使用 macOS `.dylib` |
| 客体原生库 | 自定义 ELF 加载器 + 受限执行 profile | 不使用 `LoadLibrary` 加载 ELF |
| JNI 接入 | 一个宿主桥 DLL + 按 ClassLoader 隔离的客体库注册表 | 默认不为每个 `.so` 生成完整 PE 包装；实际困难记录 ADR |
| 应用隔离 | 每个 APK 一个运行时子进程 | 进程隔离用于故障管理，不声称提供 Android 安全沙箱 |

ANGLE 提供 Vulkan 和 D3D11 后端，但某一固定版本的 Windows ARM64 构建与目标驱动组合仍须验证。[ANGLE 官方仓库](https://github.com/google/angle)

### 4.2 运行路径

```text
Windows-ARM64.apk（MyGo 前端，窗格内 / 独立窗口）或 winapk CLI
    └─ 每个 APK 启动一个 Windows ARM64 runtime 进程
         ├─ APK / Manifest / Resources / Assets
         ├─ DEX → JVM bytecode → ARM64 OpenJDK
         │    └─ Android Framework → Host Platform API
         │         ├─ Java2D bitmap → Win32 基础呈现
         │         └─ Java GLES JNI → ANGLE → Vulkan（备选 D3D11）
         └─ arm64-v8a ELF → Guest Loader / ABI / Bionic / JNI
              ├─ GLES / EGL → 客体 ABI 桥 → ANGLE
              └─ Vulkan → 客体 ABI + Android WSI 桥
                              └─ vulkan-1.dll → ARM64 ICD → GPU

Host Platform API
    ├─ Windows：窗口、事件、内存、线程、路径、时钟、动态库
    └─ macOS：继续使用原有平台实现
```

### 4.3 平台接口边界

接口以调用需求驱动，不先做“大而全”的平台框架。以下名称可调整，但职责必须保持清楚。

| 接口 | 职责 | 关键约束 |
| --- | --- | --- |
| `HostWindow` | 创建、显示、关闭、尺寸/DPI、原生窗口句柄 | `HWND` 由宿主拥有；窗口操作归消息线程 |
| `HostEventLoop` | 消息泵、任务投递、退出与事件队列 | 不把 JVM 主 Looper、渲染线程和 Win32 消息线程随意合并 |
| `HostFramePresenter` | 呈现位图、dirty rect 和 Surface 内容 | 像素格式、stride、alpha、所有权显式定义 |
| `HostMemory` | reserve/commit/protect/free、指令缓存刷新 | 区分 Windows 分配粒度、页大小、ELF 对齐 |
| `HostLibrary` | 加载宿主 DLL、查找宿主导出 | 不兼任 ELF 解析或客体符号搜索 |
| `GuestModuleRegistry` | ELF 模块、导入、符号、引用和依赖状态 | 宿主 DLL handle 与客体 handle 不得混用 |
| `GuestThreadContext` | 客体 errno、pthread/TLS、JNI 绑定 | 不替换 Windows TEB，不借用宿主保留寄存器 |
| `HostFilesystem` | 应用数据、缓存、资源与路径映射 | UTF-8/UTF-16、大小写冲突和文件句柄语义明确 |
| `HostClock` | 单调时钟、wall clock、deadline | 不把不同纪元或单位混为同一个时间值 |
| `GraphicsCapabilities` | 后端、扩展、格式和可用功能 | 只报告已实现且验证的能力 |

跨平台 C 接口尽量使用固定宽度整数、显式长度和 opaque handle；不让 `std::string`、Windows `long`、CRT `FILE*` 或平台 pthread 对象跨客体边界。

### 4.4 仓库目录映射

Mac.apk 以 git subtree 位于 `macapk/`，文档统一维护在 `doc/en-us/` 并镜像到 `doc/zh-cn/`（不另建 `docs/windows-arm64/`）：

```text
doc/en-us/（及镜像 doc/zh-cn/）
  port-audit.md
  abi-compatibility.md
  native-profiles.md
  decisions.md
  platform-notes.md
  gui.md
macapk/runtime/platform/
  windows/               # winapk CLI、JVM/Vulkan 探测、Win32 桥、native-probe
macapk/runtime/guest/
  loader/                # 受限 ELF 加载器（已实现 N0）
  abi/                   # 按阶段新增（P3+）
  bionic/                # 按阶段新增（P3）
  jni/                   # 按阶段新增（P4）
  graphics/              # 按阶段新增（P5b/P6）
scripts/windows/         # 环境检查、构建、测试（PowerShell 7）
tests/windows-arm64/     # 自建 APK 与客体 ELF 夹具源码
tests/fixtures/          # 生成的测试夹具与哈希记录（不提交）
build/windows-arm64/     # 构建与测试输出（不提交）
```

已有 `macapk/runtime/translator/` 不删除或改名；Windows 目标仅复用经审计的数据结构，逐步建设独立客体组件。

## 5. ABI 与原生执行的硬约束

### 5.1 ABI 检查表

| 风险 | 必须采取的措施 | 验证样例 |
| --- | --- | --- |
| `x18` | Windows 中始终保留真实宿主用途；不将其临时改为客体 TLS/SCS 指针 | 入口/回调前后读取并比对，线程切换与嵌套回调压力测试 |
| `TPIDR_EL0` | 视为宿主保留状态；不用写寄存器的方式安装 Android TLS | TLS 指令扫描、不同 TLS model 的正/负样例 |
| 数据模型 | 显式描述 Android LP64 与 Windows LLP64 的接口类型 | `long`、指针、结构体大小、偏移、返回值测试 |
| 可变参数 | 不跨平台复用 `va_list`；解析 guest 参数后调用类型明确的 host 函数 | 混合整数/浮点、寄存器溢出到栈、JNI `...`/`V`/`A` |
| 固定参数 | 按签名证明兼容；不以一个整数加法推广到所有接口 | float/double、HFA、结构体、间接返回、栈参数 |
| 类型布局 | guest/host 结构体分别定义、显式转换 | `stat`、`timespec`、`sockaddr`、pthread 相关类型 |
| 浮点扩展 | `long double` 等不得按宿主类型盲转 | 明确实现转换或将对应 ABI 标记不支持 |
| 异常/展开 | 区分 Android C++/DWARF 与 Windows SEH | 客体内 throw/catch、桥处拒绝跨域展开、错误诊断 |
| Linux syscall | 导入 shim 与内联 `svc` 分别处理 | 导入成功但含内联 syscall 的拒绝样例 |
| JIT/自修改 | MVP 不允许客体动态生成可执行代码绕过检查 | executable allocation / protection change 负样例 |

依据：Windows ARM64 的 `x18` 用于 TEB，`TPIDR_EL0` 保留；Android NDK 的 `x18` 保留给平台机制。不要实现“进入客体时换 x18，返回时恢复”作为通用方案，因为异步异常和回调也可能发生。[Windows ARM64 ABI](https://learn.microsoft.com/en-us/cpp/build/arm64-windows-abi-conventions?view=msvc-170)、[Android ABI](https://developer.android.com/ndk/guides/abis)

Windows 的 LLP64 数据模型使 `long` 仍为 32 位。客体接口里的 64 位 Android `long` 应使用独立类型表达，避免地址截断。[Windows 数据模型](https://learn.microsoft.com/en-us/windows/win32/winprog64/abstract-data-models)

### 5.2 受限原生执行 profiles

**N0：可审计的 leaf ELF。** 仅自建夹具、已知编译参数和哈希；无 TLS、无 libc/动态依赖、无内联 syscall、无 x18 访问、无异常和自修改代码。用于证明映射、重定位和最小 ABI。

**N1：受限 C/JNI ELF。** 允许已实现的显式依赖、导入、构造函数和 JNI；仅允许通过 shim 管理的线程状态。具体 TLS model 以测试矩阵为准，不把“支持 `thread_local`”写成无条件承诺。

**N2：图形样例 ELF。** 在 N1 基础上开放经验证的 EGL/GLES/Vulkan/ANativeWindow 子集和回调。

**扩展 profile：** 仅在单独 ADR 与测试通过后加入复杂 TLS、客体内部 C++ 异常或二进制重写。

静态反汇编扫描只是筛查手段，不能证明任意 ELF 没有隐藏代码、跳入数据或运行时解密行为。因此初期准入依赖可审计夹具及其构建来源，不是“扫描无命中即可安全运行所有 `.so`”。

### 5.3 `x18`、TLS 与重写策略

1. 将上游 x18、TPIDR 和 syscall 补丁机制列入复用审计，默认不在 Windows 启用。
2. 不复制 macOS entitlement、TPIDR 位开关或 Mach signal handler。
3. Guest TLS 通过线程上下文、模块 TLS 表和受控 resolver 实现；分别处理 emulated TLS、GD/LD、IE/LE、TLSDESC。
4. 对要求直接读取 Android thread pointer 的代码，若尚无可靠适配，拒绝该 profile，不返回伪造地址或全零结果。
5. 如研究二进制重写，必须覆盖无符号代码、指令/数据混排、PC-relative 寻址、分支距离、活跃寄存器、异常元数据和新生成代码；单独报告覆盖边界。
6. 测试夹具可以调整编译参数帮助定位问题，但报告必须区分“特制兼容夹具”和“常规 NDK 默认构建”。不得用前者证明普遍兼容。

TLS 的加载和访问不仅是一个 `TlsAlloc` 调用；它涉及模块布局、访问 model 和线程初始化。[AOSP ELF TLS 设计](https://android.googlesource.com/platform/bionic/+/HEAD/docs/elf-tls.md)

## 6. 阶段依赖和验收关卡

§22 是独立扩展路线：X0 与 X2 探针可并行，X0 宿主通过后进入 X1；X3 依赖 X0 宿主、X2 全部门禁及对应桥的回归。各阶段不替代以下 ARM64 关卡。

```text
P0 盘点/依赖/探测（已完成，G0 PASS）
 ├─ P1 纯 Java 启动与 Win32 基础界面（已完成，G1 PASS） ─────────┐
 ├─ P2 ELF + ABI 最小实验（已完成，G2 PASS） → P3 Bionic/TLS → P4 JNI ┤
 └─ P5a 宿主 ANGLE/Vulkan 构建与呈现 ─────────────────────────────┤
                                                                  ↓
                                                    P5b 客体 GLES/EGL 集成
                                                                  ↓
                                                    P6 客体 Vulkan/WSI 集成
                                                                  ↓
                                                    P7 打包、回归、实验版交付

P8：P7 后的可选扩展（Skia/AGSL、媒体、ARM32 等）
```

依赖图不要求创建多个 Agent；单个 Agent 也按这个依赖顺序推进。P2 失败时继续交付 P1，并给出原生路线的最小失败复现。

| 关卡 | 必须证明 | 未通过的处理 |
| --- | --- | --- |
| G0：宿主就绪 | ARM64 JVM/桥 DLL可启动；工具链与依赖可追溯 | 只完成可做的静态构建/审计，不能声称运行验证通过 |
| G1：Java MVP | APK 中的真实 DEX 经转换、加载、显示并交互 | 修复平台调用/资源问题，不绕过 APK 直接运行桌面 Demo |
| G2：Native 最小执行 | N0 正确返回、ABI 测试通过、无破坏宿主状态 | 暂停广泛 native 移植，保留 Java 路线 |
| G3：Native 集成 | N1 的依赖、TLS 子集和 JNI 往返正确 | 报告具体 profile 不支持，不能用空 shim 掩盖 |
| G4：图形 | GLES 与 Vulkan 两条客体路径各自通过 | 后端分别报告，不互相代替 |
| G5：实验版 | 干净机器构建/运行/错误报告可复现 | 标记未验证项，不把打包成功当兼容性通过 |

## 7. P0 — 仓库盘点、工具链与能力探测

G0 `PASS`。依赖记录见 [build-lock.json](build-lock.json)，构建与 T01 见[开发指南](doc/zh-cn/development.md)和[平台验收记录](doc/zh-cn/platform-notes.md)。

## 8. P1 — 纯 Java APK 与 Win32 基础界面

G1 `PASS`，含 Kotlin 夹具及 100% 和 200% 缩放。跨显示器 DPI、运行中 Android 配置变更及真实 IME 组字以[平台验收记录](doc/zh-cn/platform-notes.md)为准。

## 9. P2 — ELF 加载与 ARM64 ABI

G2 `PASS`。N0/T05–T06 的准入、拒绝和调用规则见[原生配置](doc/zh-cn/native-profiles.md)及 [ABI 兼容性](doc/zh-cn/abi-compatibility.md)。

## 10. P3 — Bionic、线程、TLS 与客体模块语义

T07/T08 覆盖已声明的 C/Bionic 子集。行为边界见[原生配置](doc/zh-cn/native-profiles.md)，真机正负例见[平台验收记录](doc/zh-cn/platform-notes.md)。

## 11. P4 — JNI 与 APK 原生库集成

G3 `PASS`。JNI 双向桥与 CFG 的契约见[原生配置](doc/zh-cn/native-profiles.md)和 [ABI 兼容性](doc/zh-cn/abi-compatibility.md)，真实 Activity 与 CFG 回归见[平台验收记录](doc/zh-cn/platform-notes.md)。

### 11.1 客体库加载契约

客体 `System.loadLibrary`/`System.load` 进入 `GuestNativeLoader`。宿主和 JDK 库走宿主加载路径。加载时序与 ClassLoader 边界见[原生配置](doc/zh-cn/native-profiles.md)，替代加载方案按 [ADR](doc/zh-cn/decisions.md) 流程记录。

## 12. P5 — ANGLE、EGL 与 GLES

宿主 ANGLE、Java GLES 和客体 GLES 的 T10/T11 已分别通过已声明的用例。双后端稳定性见 T14，真实 EGL context loss 仍待单独验证。后端、Surface 生命周期、版本与扩展边界见[图形能力](doc/zh-cn/graphics-capabilities.md)。

## 13. P6 — Android Vulkan 到 Windows 原生 Vulkan

T13 的 Android WSI、呈现、回读、图形管线和回调已在 Dozen 验证。厂商原生 ARM64 Vulkan ICD 路径仍需真机。扩展和 AHardwareBuffer 的支持边界见[图形能力](doc/zh-cn/graphics-capabilities.md)。

### G4 验收

1. 运行宿主 Win32 Vulkan 样例，确认 ARM64 loader、厂商 ICD 与 WSI。
2. 分别运行 T11 客体 GLES、T13 客体 Vulkan，验证真实 APK 命令、图像、shader、交换链与多帧同步。记录 ANGLE/Vulkan、D3D11 和客体 Vulkan 各自结果。
3. 验证 resize、最小化/恢复、Surface 生命周期和关闭后的清理，以及函数指针、allocation/debug callbacks 和不支持扩展的拒绝。
4. 使用可用的 ARM64 Vulkan 验证层运行相同路径并记录诊断。环境缺少验证层时记 `NOT_RUN`。

## 14. P7 — 打包、诊断与回归

### 14.1 运行入口与部署

MyGo 与运行时 IPC 见[界面契约](doc/zh-cn/gui.md)。ARM64 构建、ANGLE 随包分发、NSIS 和签名发布见 [CI 与发布](doc/zh-cn/ci.md)及[开发指南](doc/zh-cn/development.md)。本机包验收与 T14 稳定性见[平台验收记录](doc/zh-cn/platform-notes.md)。

### 14.2 日志与错误模型

统一记录：时间、进程/线程、APK/package、阶段、模块、guest symbol/offset、backend、错误码与说明。

建议稳定错误类别：

| 错误类别 | 示例 |
| --- | --- |
| `HOST_ARCH_UNSUPPORTED` | 当前 runtime/JVM 不是 ARM64 |
| `DEPENDENCY_MISSING` | 缺少 JRE、资源包或已请求的 ANGLE 后端 |
| `APK_UNSUPPORTED` | 请求了尚未支持的包结构/ABI |
| `ELF_RELOCATION_UNSUPPORTED` | 指定模块的某个重定位类型未实现 |
| `GUEST_SYMBOL_UNRESOLVED` | 所需 Bionic/JNI 符号缺失 |
| `GUEST_ABI_UNSUPPORTED` | x18/TLS/可变参数或执行 profile 不满足 |
| `GRAPHICS_CAPABILITY_MISSING` | Vulkan ICD、present 或已请求扩展不可用 |
| `GUEST_EXECUTION_FAULT` | guest 模块偏移对应的运行故障 |

未知导入默认严格报错；能力缺失不能自动变成空实现。Minidump/详细内存诊断按需生成并保存在本地，默认日志不输出应用数据、令牌或完整环境变量。

### 14.3 macOS 回归

- [ ] 公共 Java/DEX 改动跑已有公开测试；Windows 分支不要污染 macOS 编译目标。
- [ ] 可用时执行 macOS 构建和代表性 smoke；没有 Mac 时明确标记未运行。
- [ ] 不以“Windows 通过”推断 macOS 无回归；列出公共代码变化与剩余验证任务。

### G5 验收

- 从干净源码与锁定依赖构建，或按文档取得可追溯二进制依赖；不使用开发机私有目录。
- A/B/C 每个层级的结果有测试日志、版本信息和样例哈希。
- 失败测试能够输出具体缺失能力，而不是黑窗、卡死或无说明退出。
- 有独立 Windows ARM64 机器的复现结果；若缺少第二台设备，明确实验覆盖只有单机。
- README/compatibility 报告准确说明支持范围、后端、默认开关和未完成项。

## 15. P8 — 宿主服务与后续扩展

宿主服务、WASAPI 和 Skia D3D12 AGSL/RenderEffect 已在本机验证。T15 像素契约与合成边界见[图形能力](doc/zh-cn/graphics-capabilities.md)和[平台验收记录](doc/zh-cn/platform-notes.md)。

- 媒体解码、完整 IME、摄像头、传感器及 WebView 按目标 APK 的需求安排，先探测平台能力。
- 更广的客体 C++ runtime、复杂 TLS、信号及受控重写单独立项。ARM32 还需验证地址宽度、shim、JNI 和展开，待 ARM64 稳定且有明确样例需求再启动。

## 16. 测试资产与结果矩阵

所有 fixture 都应提供源码、构建参数、哈希、期望输出；不依赖私人 APK 集或无法获得的二进制。

| ID | 测试 | 验证重点 | 阶段 |
| --- | --- | --- | --- |
| T01 | `doctor` / 宿主 JNI hello | 进程/JVM/DLL 架构，环境诊断 | P0 |
| T02 | Java2D bitmap presenter | 像素格式、DPI、消息泵 | P1 |
| T03 | `hello-java.apk` | DEX、资源、Activity、输入、持久化 | P1 |
| T04 | `hello-kotlin.apk`（后加） | Kotlin 生成 DEX 与所需标准库 | P1 |
| T05 | N0 ELF leaf suite | 映射、重定位、整数/浮点/结构体 ABI | P2 |
| T06 | ELF malformed/unsupported suite | 提前拒绝和可定位错误 | P2 |
| T07 | N1 dependency/constructor suite | DT_NEEDED、符号、构造与重复加载 | P3 |
| T08 | pthread/errno/TLS suite | 线程隔离、析构、支持 model | P3 |
| T09 | JNI matrix APK | 动态注册、导出名、双向/多线程回调 | P4 |
| T10 | host ANGLE + Java GLES APK + Surface APK | 后端构建、Java 图形、客体 native window 寿命（分别验收） | P5 |
| T11 | guest GLES APK | N2 ABI、EGL 生命周期、函数指针 | P5 |
| T12 | host Vulkan sample | Loader/ICD/Win32 WSI 环境 | P6 |
| T13 | guest Vulkan APK | Android WSI 桥、dispatch、callbacks | P6 |
| T14 | resize/relaunch/cache stress | 长运行稳定性、生命周期、资源 | P7 |
| T15 | AGSL pixel contracts | Skia GPU/effect 语义 | P8 |
| T16 | EngineN2 | NDK/Bionic 引擎运行库与平台服务 | GPU-P5 |

### 验证方法

- 解析/资源/Java 测试可在普通 CI 上运行；ARM64 执行、JVM 集成和 GPU 验证必须有对应原生环境。
- 使用自托管 ARM64 runner 或可用的 ARM64 CI；无桌面/GPU 的 runner 不承担当次窗口呈现验收。
- 用固定输入和结果断言证明行为；截图用于界面验证，不能代替数值、生命周期和错误断言。
- 图形读回测试使用确定性图案，声明像素容差；字体渲染不依赖不同机器上完全相同的像素哈希。
- 初始稳定性门槛：代表样例至少 20 次冷/热启动、100 次 resize/最小化恢复、一次 30 分钟运行；执行前可根据已观察到的问题增加针对性用例。
- 记录冷/热启动时间、转换时间、RSS/commit、handle/thread count、帧时间 p50/p95；先建立同机基线，不编造统一 FPS 保证。
- 在 warm-up 后比较重复循环资源曲线，检查持续增长；缓存保留要有明确上限，不能把所有内存增长都解释为正常。
- GLES/Vulkan 分别测量。选择同一 GPU API 不足以证明某个后端更快。

### 每次验收报告模板

```text
Build / upstream commit:
Windows build / CPU / RAM:
JDK vendor / version / architecture:
GPU / driver / Vulkan Loader / ANGLE commit:
Fixture ID / source commit / binary hash:
Native profile / graphics backend:
Command:
Expected result:
Actual result:
Status: PASS | FAIL | BLOCKED | NOT_RUN
Evidence:
Known limitations:
Next blocking issue:
```

## 17. 风险、决策与停止条件

| 风险 | 优先级 | 缩小风险的行动 | 触发后的处理 |
| --- | --- | --- | --- |
| x18/TPIDR/TLS 不能在目标二进制上可靠适配 | 最高 | P2 提前做受控实验，按 model 分层 | 保留 Java 交付；缩小 native profile 或提出独立重写研究 |
| JNI varargs/ClassLoader 语义错误 | 最高 | 双向参数矩阵、依赖库与线程测试 | 阻止扩展真实应用，修复桥契约 |
| 当前 Loader/Shim 深度绑定 Darwin | 高 | 先抽取 parser/HostMemory，小块替换 | 不整块移植；保留最小可运行分支 |
| ARM64 JDK/ANGLE/Skia 构建不可得 | 高 | P0/P5a 单独验证，锁定可复现源码构建 | 记录具体阻塞；Skia 可后置，JDK 不能伪造通过 |
| 当前设备 Vulkan 驱动/WSI 不可用 | 高 | 原生宿主 probe + guest probe 分开 | Java 可继续；GLES 可用已验证 D3D11，guest Vulkan 仍不支持 |
| Linux syscall/信号/C++ 展开需求扩大 | 高 | 显式符号/指令/用例清单 | 拒绝超出 profile 的应用，不用万能 stub |
| 多线程 WSI/JVM 死锁 | 高 | 线程归属、超时日志、resize/回调压力用例 | 保留最小复现，停止扩大图形范围 |
| “统一 Vulkan”引入错误资源共享 | 中 | 独立 device/resource 所有权 | MVP 不做共享，互操作单独设计 |
| 公共 Framework 改动破坏 macOS | 中 | 小提交、平台边界、双平台验证 | 回退隔离问题提交，不删除原实现 |

### 必须停止该依赖链的情形

- 需要破坏 Windows 保留寄存器或关闭全局安全机制才能运行样例。
- 数据布局、参数或返回值仍有未解释的偶发错误。
- 缺少真实 ARM64/GPU 运行证据却准备宣布对应关卡通过。
- 使用未实现函数的“假成功”让测试通过。
- 样例依赖未被证明的异常/TLS/系统调用语义。

停止的是受影响的依赖链，不是整个项目。继续可独立完成的构建、Java MVP、文档和宿主图形实验，并写出最小阻塞报告。

## 18. 构建与命令接口

构建、CLI 与定向验证命令见[开发指南](doc/zh-cn/development.md)。`inspect` 只静态解析 APK；脚本应报告外部命令失败，核验下载与生成产物，清理限于已确认的构建目录。

## 19. 提交与待完成的交付项

每项能力单独提交，附对应测试结果。版本、标签和推送遵循 [AGENTS.md](AGENTS.md)。

- [ ] G4（本轮跳过 Vulkan）：在具备厂商 ARM64 Vulkan ICD 的设备上跑独立图形路径，记录驱动和验证层结果（§13）。
- [ ] G5：在第二台 Windows ARM64 设备复现实验包、A/B/C 测试及失败诊断，保存版本、日志和夹具哈希（§14）。
- [ ] macOS（本轮跳过）：在 Apple Silicon 上构建并运行 smoke（§14.3）。
- [x] JVM：`Boot.run` 返回后最多等待 HotSpot 关闭 10 秒，超时报 `APP_CRASHED` 并结束进程。T03 非守护线程夹具和公开 MyAnime APK 已验证退出。
- [x] JVM：关窗先分派 Android Activity 销毁。MyAnime 完成 Flutter 表面和引擎销毁，退出码 0（§20 交接第 5 项）。
- [x] ART：补齐 `libcore.io.Linux` 的 `remove`、64 位 `lseek`、`setenv`，由宿主创建应用数据目录。`onCreate` 失败时报告稳定错误类别。T03 正向和错误路径已通过（§20 交接第 1–2 项）。
- [x] ART：修复 `Process.myPid()` 中缺失 `ProcessHandle` 导致的通知权限回调中断。公开 MyAnime v1.9.9 真机出帧，能从首页切到设置页。
- [x] ART：客体使用 Android 的 `ANDROID_ROOT=/system`。真机截图确认 MyAnime 日历首页和设置页文字均已恢复。
- [ ] 前端：修复“Change how … opens…”后主窗口空白、添加首个应用后文字和图标显示为黑块，以及以 APK 路径再次启动时未打开添加界面（§20 交接第 6 项）。

## 20. 独立 ART 移植实验

Android 13 r84 的 Windows ARM64 独立解释器已通过 W0–W4。原生 E0 连续三次通过 VM 创建、JNI 回调、移动 GC 和 VM 销毁。同一 DEX 的五项 Java 输出一致，同一 PE 夹具的 JNI 回调结果一致。五次短进程测量的中位数为 ART 200 ms / 约 91 MiB，DEX → JVM 90 ms / 约 41 MiB；JVM 使用已翻译的 JAR。

W5 的 APK 试点为 `NOT_RUN`。独立 ART 用于 DEX 语义对照。重新评估试点需要可复现的兼容性收益及 Mac.apk Framework 复用证据；试点还需验证 Activity 生命周期、输入、呈现和失败报告。本实验的 JNI 对照走宿主 PE，Android ELF 桥需独立验收。

### ART 内核回归工具

1. 保存可公开的 Windows 适配补丁、构建与验证脚本及可核验的公开输入清单。
2. 从新工作目录生成 ARM64 Release 运行时及配套库，记录输入与加载模块哈希，通过 23 项宿主测试及 E0 的 JNI、移动 GC 与 VM 销毁。
3. 对相同 DEX 验证初始化失败后的行为、默认方法与反射、监视器与线程退出、移动 GC 下的 JNI 引用生命周期。
4. 对观察到的差异记录最小复现与来源，并根据兼容性收益及 Framework 复用证据更新 W5 判定。

2026-12-03 从新目录重建通过。216 个运行时单元编译成功，链接无未解析符号，宿主测试 23/23，E0 验证移动 GC 与 VM 销毁。三组对照夹具使用新产物复跑，目标行为输出一致。初次用 `System.gc()` 触发的显式 GC 在 ART 中未出现，Android libcore 的 `System.gc()` 会记录待执行请求，并在已完成终结处理时才直接调用 `Runtime.gc()`。夹具改用 `Runtime.getRuntime().gc()` 后，ART 报告显式 SemiSpace 收集且 JNI 引用与数据检查通过。该差异来自引导类库的 GC 请求行为，当前夹具仍未提供 APK 兼容性收益或 Framework 复用证据。W5 继续为 `NOT_RUN`。 [详细验收](doc/zh-cn/platform-notes.md#独立-art-回归)

### ART APK 后端试点

2026-12-03 确认启动技术试点，用真实 APK 检验 Framework 复用。现阶段保留已完成的独立回归作为基线。

1. 用自有 `hello-java.apk` 核对应用入口、框架类、APK 资源和宿主依赖。先验证 Activity 生命周期与资源读取，再扩展到实际呈现。
2. 同一 APK 通过 Win32 独立窗口与 `--embed` 契约的帧、输入、调整尺寸、返回、关闭和进程回收检查。
3. 通过单独夹具验证 ART 后端声明的客体 ELF/JNI 和 GLES 能力。记录实际加载的宿主库、驱动及显式失败行为。Vulkan 验收暂缓。
4. 交付本机已验证的 ARM64 构建、后端参数、能力报告、协议和失败样例。G5 独立设备复现与发布门禁暂缓。

ART 的 Framework `Canvas` 已通过可写 ARGB_8888 `Bitmap` 的背景和实心矩形读回。下一增量接入文本、变换和裁剪，再用真实 View 帧验收输入与呈现。

产品启动入口使用显式 `winapk run --vm=art`，由后端验证并加载独立的 ARM64 ART 运行文件，沿用现有 APK 检查和窗口控制。客体增量复用已有 ELF/JNI 桥，将普通库加载限定在已登记的 APK 类加载器和该 APK 已准入的库名，并通过真实夹具核对加载及绑定。

试点已在原生 ART 中注册现有 Win32 JNI 桥，通过 `hello-java.apk` 的二进制 Manifest、资源表、Activity 类加载和构造。APK 通过 ART 自带的 `PathClassLoader` 加载，包含空格和中文的资源路径及缺失文件响应已验收。`hello-art-lifecycle.apk` 在实际 `Boot.run` 中读取资源，`onCreate` 正常返回后执行 `onResume`。`hello-art-view.apk` 已通过独立窗口呈现和 Go 嵌入契约的出帧、调整尺寸、点击、文字、返回与停止；通用 T03 控件路径仍涉及 ART 缺失的 `java.awt`。 [详细结果](doc/zh-cn/platform-notes.md#art-apk-framework-探针)

公开的适配补丁、构建脚本和回归夹具见 [ART 夹具指南](tests/windows-arm64/art/README.md)。原始实验计划、构建产物和验收记录保存在 Git 忽略的 `build/art-study/`。

### 复杂 Flutter APK 试跑交接（2026-12-10）

环境：Windows 11 ARM64 build 26300，Snapdragon 8cx Gen 3 / Adreno，只有 Dozen 提供 Vulkan。runtime `v0.1.7` 位于 `build/windows-arm64/bin/winapk.exe`，前端用 MyGo `v1.0.0-beta.10` 和 Go 1.27.5 新构建。样本是一个私有 Flutter release 通用 APK：1 个 DEX，GLES 2.0，`profile=N2`，判定 `needs-native`。它含 15 个 arm64 库，包括 libflutter、libapp、libmpv 与 media_kit 辅助库、libllama 与 8 个 ggml 库和 datastore，并使用 flutter_inappwebview。该 APK、其日志和提取内容不入库，也不作夹具。

| 运行 | 退出 / 类别 | 结果 |
| --- | --- | --- |
| `inspect --json` | 0 | 报告 N2、`needs-native`、15 个 arm64 库，以及 10 个在 Windows 上不安全或大小写冲突的资源条目名 |
| JVM `--native=restricted --profile=N2 --graphics=auto` | `stage exit` 后挂起，强制结束 | 首帧约 15 s，点击 `PASS`。Impeller 先选 Vulkan，回落到 ANGLE D3D11 上的 OpenGLES。libmpv 已加载，inappwebview 插件已注册 |
| ART `--profile=N2 --graphics=off` | 64 `APK_UNSUPPORTED` | 按准入规则在 ART 启动前拒绝 |
| ART `--profile=N2 --graphics=d3d11` | 关闭后 0（360 s） | ART 创建，libflutter 加载，Impeller 直接使用 D3D11 上的 OpenGLES，media_kit 挂接并加载 libmpv。随后 `onCreate` 抛错，窗口一直空白，无法点击：`FAIL` |
| ART `--profile=N1 --graphics=off`（补充） | 关闭后 0 | libflutter 因 `x18` 被拒（`GUEST_ABI_UNSUPPORTED`）。Flutter 从 `app_lib` 备用加载时，又被 ART 的绝对路径检查拒绝 |
| 前端在应用详情中选 ART（experimental） | `APK_UNSUPPORTED` | 窗格显示无法启动并提供 Use Java & reopen。改用 Java 后正常呈现，窗格内点击可用 |

待处理问题，按阻塞顺序：

1. ART 第一阻塞：FlutterView 的 AccessibilityBridge 读取 `Settings.Global.getFloat`，Framework 的 `SettingsStore.persist` 随后调用 `File.delete`，而 ART 缺少 `libcore.io.Linux.remove`。`tests/windows-arm64/art/libcore_linux_windows.cpp` 只注册了 18 个 `Linux` 原生方法。本次还触发了缺失的 `lseek`（读取 APK 签名块）和 `setenv`（设置 `$TMPDIR`）。
2. ART 失败报告：`ActivityHost.runTolerant` 吞掉了 `onCreate` 的 `UnsatisfiedLinkError`。进程继续运行并显示空白窗口，没有报告 §14.2 的稳定错误类别。
3. ART 后续缺口：`java.nio.file` 默认 provider 报 “Platform not recognized”；`java.awt`、`ManagementFactory` 和 `UNIXProcess` 缺失。ART 向应用呈现 API 36，JVM 因未设置 `MACAPK_APK_PATH` 呈现默认的 API 29。
4. ART N1：`app_lib` 备用加载使用 Windows 盘符路径，ART 的绝对路径检查不接受。T09 只为 `nativeLibraryDir` 改用了斜杠开头的路径。
5. JVM 退出挂起：一个客体线程以非守护线程附着 JVM，线程名为乱码，且一直未分离。`DestroyJavaVM` 持续等待，约 540 MB 的进程不退出。前端窗格已显示已停止，但 `winapk.exe` 子进程仍在后台。同一场景下 ART 以 0 退出，并警告当前线程未分离。
6. 前端：选择 “Change how … opens…” 后主窗口全部或局部空白，控件仍有悬停提示，最小化再还原只重绘一部分。platform-notes 记为偶发，本次复现。添加首个应用后，部分文字和图标显示为黑块，重启前端后恢复。以 APK 路径第二次启动时进程以 0 退出，但没有打开添加应用界面。

未覆盖：libllama、WebView 页面、视频播放，以及嵌入窗格中的 ART GLES。

后端复测使用从 GitHub 下载并核对哈希的公开 MyAnime v1.9.9。两个后端均呈现 API 36。修复通知权限检查的 PID 查询和客体字体路径后，ART 在 ANGLE D3D11 下显示日历首页及文字，点击可进入设置，关窗约 1 秒退出 0。Win32 先执行 Activity 销毁后，JVM 同包完成相同交互，关窗约 0.8 秒退出 0。 [验收记录](doc/zh-cn/platform-notes.md#art-apk-framework-探针)

ART 启动优化覆盖 Framework 缓存、按配置解码资源、GC 堆余量和整幅清屏。MyAnime 空数据目录首帧从 93.6 秒降到 20.5–21.2 秒，复用缓存启动为 11.7–12.1 秒。验证了完整界面、设置页点击与退出 0。 [测量记录](doc/zh-cn/platform-notes.md#art-apk-framework-探针)

## 21. 双后端 GPU 扩展

GPU-P1–GPU-P6 已完成 ADR-0005 所列工作。ANGLE 随包分发与自动选择、Java 和客体 GLES、客体 Vulkan、N2 引擎运行库及 Skia/D3D12 合成见[图形能力](doc/zh-cn/graphics-capabilities.md)、[原生配置](doc/zh-cn/native-profiles.md)和[架构决策](doc/zh-cn/decisions.md)。T14 双后端稳定性、T16 和真实 Flutter Impeller APK 的真机范围见[平台验收记录](doc/zh-cn/platform-notes.md)。G4/G5 的剩余验收见 §19。

## 22. Windows x64 与可选 ARM64 用户态二进制转译

用户批准的 §1.9、§2.3、§4.1 扩展见 ADR-0007。仅增加独立 AMD64 目标和 A64 客体实验。§5、§14、§16、§17 继续适用。每个阶段重跑原生 ARM64 All、Host、Java、Native、Bionic、Jni、ApkJni 及受影响的 ART/GPU 套件；回归失败阻止合入。按宿主、客体、模式和 profile 分列哈希、结果及阻塞；交叉构建、Windows 仿真和真机不得相互替代。

| 阶段 | 依赖与任务 | 验收和停止条件 |
|---|---|---|
| X0 | 从 v0.2.3 分离 x64 工具链、PE、依赖、包和缓存。复用 JVM、JNI、窗口、WASAPI、ANGLE 和 Skia；另移植 r84 解释器及 SDK 33 x86_64 启动输入 | 原生 AMD64 T01–T04、错误架构拒绝、独立包复现；音频、T10/T12/T15 分验。ART 另验宿主测试、E0 GC、同 DEX、APK 和帧，不阻塞 JVM |
| X1 | X0 JVM 宿主通过后，扩展共用 Loader 的 EM_X86_64、重定位、符号、筛查；SysV ↔ Win64 thunk、对应 NDK Bionic 辅助库 | T05/T06 覆盖 LP64、SIMD、聚合、变参、red zone、shadow space、TLS、异常拒绝；T07–T09 后才开放 N1，再验 N2。未证明的调用约定禁止执行 |
| X2 | 与 X0 并行，锁定并审计 Dynarmic，独立 A64 JIT、Checked Memory、真实 N0 ELF、双向 HLE | T05/T06、AAPCS64 栈/寄存器/TLS、五层 JNI/HLE 重入、线程独立上下文/共享 ExclusiveMonitor、LL/SC、LSE、NEON/FP、宿主原子一致性、W^X/CFG、SEH/VEH 与 HotSpot 共存、失效均需真机证明。任一未通过不得接入 N1/N2 或 Flat Fastmem |
| X3 | X0 宿主与 X2 通过后，转译 ARM64 辅助库，复用 pthread/Bionic、JNI 2048、NDK、Looper/Choreographer/OpenSLES、GLES 505 和 Vulkan 290+，按签名生成双向桥 | T07–T09、T11、T13、T16 正反例及 Flutter Impeller、Skia、libmpv 实测；按 §16 记录冷启动、编译、跨界、CPU/GPU、内存。回调寿命或签名未证实时停止相应能力 |

本轮按用户决定跳过 X0/X2 的 AMD64 真机验收及 macOS 回归，均记为 `NOT_RUN`，不计为通过。X1/X3 仍为 `NOT_RUN`，保留原有前置条件。厂商 Vulkan、第二台 ARM64 及 §19 其余待办仍独立跟踪。

### 本机交付顺序

1. 本轮跳过 Vulkan 专项测试。沿用已有 Windows ARM64 回归，单独验证 Java、JNI、音频、Skia 和 D3D11。
2. X0 前端：按宿主选择 CLI、私有 JDK、数据目录与 VC++ 安装链接；诊断区分宿主与首选客体 ABI。x64 为不含原生库的应用提供 JVM 和匹配架构的 ART，禁止把 X2 探针作为应用能力。
3. 交叉构建 MyGo AMD64 便携包，检查包内所有 PE、资源、源码及架构拒绝。以模拟层验证前端逻辑和独立 X2 夹具，单列真机未验证项目。

本轮结果：双架构 MyGo 前端已构建。ARM64 便携包通过本机 T14；AMD64 便携包通过静态清单检查，
本机模拟启动显示架构不匹配。X2 已在模拟层验证双线程虚拟 TLS 读隔离和 JIT 页 RW/RX 切换；
ELF TLS、通用 LSE、CFG 调用和 HotSpot 异常共存仍待验证。X1、X3 入口保持关闭。

2026-12-11：AMD64 Debug/Release 宿主和独立 X2/JNI 探针已交叉构建。模拟层通过 T05 子集、T06、NEON 和 LL/SC 与宿主辅助的 64 位 LDADDAL 并发用例。锁定引擎不直接解码该 LSE 指令；不得据此开放通用 LSE 或 APK 转译。见[交叉构建证据](doc/zh-cn/platform-notes.md)。
