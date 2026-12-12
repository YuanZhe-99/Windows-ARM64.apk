# 界面

实验性 Windows x64 便携包将 AMD64 MyGo 前端与 AMD64 JVM/ART 命令行宿主配套使用。
设置和应用库保存在 `Windows-ARM64.apk/x64`，本地产品目录下使用 `Apps-x64` 和
`Runtime-x64`。诊断区分 Windows、进程和首选客体架构。x64 只准入不带原生库的
应用。`doctor` 的 `artFilesNative` 表示当前架构 ART 文件齐全，可选 ART 进行 CPU 绘制；独立 X2 探针不作为应用后端。ARM64 沿用现有目录和 profile。

MyGo 前端（`cmd/windows-arm64-apk`、`internal/gui`），按 `design/` 中的界面构建。它保存应用库和
自己的设置；运行应用是运行时的事，只通过 `internal/winapk` 包访问。默认连接 `winapk.Runtime`；设置
`WINAPK_DEMO=1` 时对接 `winapk.Mock`，显示示例应用并明确说明这是示例。

## 窗口

| 窗口 | 内容 |
|---|---|
| 主窗口 | 窗口底色上的侧边栏，旁边是当前组的窗格，距窗口边缘 8 点；没有标题栏条：右上窗格的标题栏绘制最小化、最大化和关闭，标题栏的空白处可以移动窗口 |
| 应用的独立窗口 | 一个应用，没有侧边栏，从不拆分；标题栏有返回、旋转、回到主窗口、⋯ 和窗口按钮；关闭它就停止应用 |

- **侧边栏。** 切换侧边栏（`sb-hide`：单击在 56 点仅图标紧凑模式与展开模式之间切换，双击完全隐藏）
  和添加 APK…；主页及应用数量；已打开，每组一个条目（单独的窗格是一行，多个窗格是一张以它们名称为
  标题的卡片）；在独立窗口中；设置；运行时状态（`Java 与 ART 已就绪 · ARM64`、`已找到 Java 运行时 · ARM64`、
  `ART 已就绪 · 尚未安装 Java`、`暂时无法运行应用` 或 `运行时检查失败`），点击打开诊断。
- **标签。** 窗格显示主页、诊断或一个已打开的应用。主页从不关闭；它可以与应用拆分，并移入它们
  的组。
- **组。** 组是一棵拆分树（`layout.go`）。向右拆分 / 向下拆分提供其他组的窗格、主页和打开应用…；
  只有两半都能保持 360 × 280 点、且组内少于四个窗格时才提供拆分，否则按钮变灰并说明旁边没有空间 /
  下方没有空间。最大化让一个窗格显示在组的上方，其他窗格继续运行。窄于 560 点的窗格把独立窗口和
  拆分按钮收进 ⋯。空的组会消失，主窗口回到主页所在的组。
- **应用的窗格。** 缩放到窗格中的手机式外框（手机 412 × 915、平板 1024 × 640，或不带外框的
  适应窗格），以及一个工具栏：返回（焦点窗格也可用 Esc）、旋转和屏幕尺寸。画面显示应用的状态：
  正在启动、运行中（在实验性 ART 运行时上显示 · ART）、没有响应（停止 5 秒无回应后出现，可强制停止）、
  已停止（再次打开）或未能启动（用平常话说明，提供重试、显示详情；ART 失败按原因提供一键修复按钮——原生关闭、
  profile N0、Vulkan 或 ART 文件缺失——并始终提供改用 Java 并重新打开；Java 下受限运行的应用还提供关闭原生代码再试一次）。
- **拖动窗格。** 窗格的标题栏（图标和名称）和侧边栏的行都可以拖动。拖到另一个窗格上时，会显示可放置的
  区域：在有空间的每一侧放在它旁边（左侧、右侧、上方、下方），或放在它的位置（放在这里；被替换的窗格
  单独成组）；在同一个组内只能交换位置（交换位置）。放到侧边栏的列表上会离开所在的组，单独成组。应用的
  窗格在主窗口外松开时，会在独立窗口中打开；在窗口内没有区域的地方松开或按 Escape，则留在原处。从侧边栏
  把独立窗口中的应用拖到窗格上，它会回到主窗口成为那个窗格。
- **打开。** 每个应用默认作为窗格、在 MyGo 独立窗口中或在运行时独立窗口中打开（在它的详情中设定；新应用跟随“设置 › 常规”）。
  “打开”使用默认方式；▾ 临时提供作为窗格打开、在当前窗格旁打开、在独立窗口中打开和在运行时独立窗口中打开。已经打开的应用
  会在原处显示到前面（运行时独立窗口模式会把运行时自建 Win32 窗口前置）。在窗格和 MyGo 独立窗口之间移动时，请运行时重新挂接画面（`Process.Reattach`），做不到时
  重新启动应用；运行时自建 Win32 窗口不会重新挂接回窗格。
- **它的屏幕。** 应用打开时以及屏幕变化时（旋转、新的屏幕尺寸、适应窗格和它的窗口的空间变化），都会
  被告知屏幕尺寸。持续拖动窗口边缘或拆分条时会进行防抖（150 ms）并在运行时桥接层合并队列中的连续
  尺寸变更，避免堆积大量中间尺寸重排；在等待防抖或等待运行时送回新尺寸画面期间，缩放后的上一帧画面
  上方会显示半透明的“正在调整窗口大小…”加载遮罩，同时保持画面焦点与窗口标题栏响应。独立窗口按应用
  的屏幕尺寸打开，旋转时随之转向。
- **添加与移除 APK。** 添加 APK…（Ctrl+O）、把 `.apk` 拖到主窗口的任何位置，或在命令行或第二次启动时给出一个
  APK，都会打开“添加应用”；不会把 Windows-ARM64.apk 注册为 `.apk` 文件的打开方式。添加应用时会把 APK 复制到
  `<AppData>\apks\<package>.apk`，删除或移动原文件也不会影响后续打开（应用库中已有的条目只要原文件可读也会自动复制过去）。
  移除应用时可选择暂时保留数据（只删除复制保存的 APK，之后重装可恢复使用）或同时删除 APK 与应用数据及转换缓存；Windows-ARM64.apk 之外的原始 APK 不会被删除。
  已保存的 APK 缺失时会显示找不到文件和查找…，读取并复制选中的文件且保留应用设置。
- **按键。** Ctrl+O 添加 APK，Ctrl+W 关闭焦点窗格（主页保留），Ctrl+, 打开设置，Esc 是焦点应用的返回。
  主窗口的标题是焦点窗格的名称。
- **关闭主窗口**会停止窗格中的应用。开启“先询问”时，对话框列出哪些会停止、哪些继续运行，并有
  “不再询问”。独立窗口中的应用继续运行，除非“常规”设为停止所有应用。

## 面板和对话框

| 面板 | 内容 |
|---|---|
| 添加应用 | `Inspect` 的结果：名称、版本、包名、大小、用平常话说的结论、包含的内容、打开方式；添加到应用库或添加并打开。说明文件中的任何内容都没有运行 |
| 应用详情 | 在这里能用的、上次的失败、打开方式（窗格、独立窗口或运行时独立窗口）、屏幕尺寸、移除应用…；高级：Android 运行时（Java，默认；或 ART（实验性），并在原生关闭 / profile N0 / Vulkan / 缺失 ART 时提供行内一键修复）、原生代码关闭或受限及 profile（使用默认、N0、N1、N2）、图形（使用 ART 时默认变灰，选择受限 profile N2 后启用并在窗格和窗口中支持 Direct3D 11） |
| 设置 | 常规（新应用的打开方式、关闭主窗口、先询问、应用数据的打开文件夹和移动…、语言、外观）；运行时（使用哪个 Java 运行时、更新 / 重新安装、保持最新；内置 Android ART 状态与新应用默认运行时；默认图形；默认原生执行 profile）；关于（更新：检查更新；安装 X 并重启会先停止所有正在运行的应用以解除 `bin\` 占用、显示 MB 下载进度与“正在安装…”，随后安装经 Ed25519 签名的更新并跳过“先询问”确认直接重启；失败时保留当前版本并记录日志） |
| 运行时与 Java 安装引导 | 缺少原生运行时前提（如 ARM64 Visual C++ 运行库）或未找到 Java 运行时时显示在窗格上方的引导横幅，以及逐步的 Java 安装对话框（下载、检查、安装、测试），可隐藏和取消 |
| 确认 | 有窗格应用时关闭主窗口；移除应用（选择暂时保留应用数据只删 APK，或同时删除） |

诊断是一个窗格：这台电脑（6 张卡片的 `doctor` 报告——Windows、Java 运行时、Android ART 运行时、
arm64 原生代码、OpenGL ES (ANGLE) 与 Vulkan——示例数据上有示例横幅，`doctor` 失败时显示运行时/VC++ 错误面板）和应用日志：每个应用自 Windows-ARM64.apk 启动以来最近的十次运行（何时开始、如何结束），所选运行的日志
及其错误类别，只显示错误和警告、复制日志和保存以提交错误报告…。窗格关闭后，运行的日志仍然保留。
只有诊断显示错误类别、路径和版本；窗格和主页用平常话说明发生了什么。

## 视图如何跟随模型

应用库、窗格、面板中的选择和设置都是 `App` 中普通的 Go 状态。在 MyGo 1.0 中，视图只构建一次并跟随信号：
显示这些状态的区域读取同一个修订信号（`App.rev`），每个处理函数（`act`）、在主线程上执行的每个运行时
结果（`onMain`）以及每个首帧或尺寸变化的帧都会递增它（`touch`），这些区域随之重新生成。编辑某个字段
的控件使用绑定到该字段的信号（`bind`）；视图在构建过程中从不写入模型。尺寸不变的帧只更新应用的
`ui.Bitmap`。元素测得的尺寸在产生它的布局之后一帧才到达，因此窗格在得知自身空间之前不显示手机外框，
而不是先以替代比例显示一次。

## 文件

| 文件 | 内容 |
|---|---|
| `%APPDATA%\Windows-ARM64.apk\gui.json`（`WINAPK_DEMO=1` 下为 `demo\gui.json`） | 界面的设置（`Prefs`）：主题、语言、新应用的打开方式、关闭、应用数据文件夹、Java 文件夹、保持最新、新应用默认 Android 运行时（`vm`）、默认图形和 profile、侧边栏紧凑/隐藏状态 |
| `library.json`（同一文件夹） | 应用库（`entry`）：每个 APK 的 `Inspect` 结果和用户为它做的选择，其中包括 `vm`（`art`，Java 时省略）和 `runtimeWindow`（默认使用运行时独立窗口时为 `true`）；显示示例应用库时不写入 |

两者都以原子方式写入（临时文件改名覆盖旧文件）；文件缺失或损坏时使用默认值。`demo` 文件夹把示例
运行与真实运行分开。

## 运行时 ↔ 前端契约

`internal/winapk`（`Runtime`）基于 `winapk.exe` 与每个 APK 一个的运行时进程实现运行时 ↔ 前端契约（窗格与 MyGo 独立窗口使用 `winapk run --embed <token>`；设置 `LaunchSpec.RuntimeWindow` 时启动不带 `--embed` 的 `winapk run`）。

`LaunchSpec.VM` 选择托管后端，空值使用默认 JVM。`VMART` 传递 `--vm=art`，图形模式默认 `off`（配合 `NativeRestricted` 与 profile `N2` 时 `auto` 解析为 `d3d11`）。ART 实验入口要求配套的 `bin/art` 和含 DEX 的 APK，且不依赖 Java 安装（`Report.ReadyFor(VMART)`）。软件绘制 APK 以及 `NativeRestricted` + profile `N2` + ANGLE `d3d11` APK 在窗格、MyGo 独立窗口（`--embed`）与运行时独立窗口（`RuntimeWindow: true`）中共用同一帧与控制通道。客体库要求选择 `NativeRestricted` 及 profile `N1` 或 `N2`。 [ART 夹具指南](../../tests/windows-arm64/art/README.md)

当用户在应用详情中选择了 ART（实验性）（`entry.VM`，也可由“设置 › 运行时”中的新应用默认运行时初始化）时，前端以 `LaunchSpec{Path: path, VM: VMART}` 启动应用，并始终尊重该应用自己的原生代码选择（绝不静默开启 N2）。在窗格、MyGo 独立窗口或运行时独立窗口下，只要用户为 ART 选择了 `NativeRestricted` 和 profile `N2`，“自动”解析为 `Graphics: "d3d11"`，显式选择的后端（如 `vulkan`）按原样透传、不回退；纯 Java 与 N1 的 ART 启动传入 `Graphics: "off"`。ART 拒绝启动时以带 `APK_UNSUPPORTED`（或 `bin/art` 缺失时的 `DEPENDENCY_MISSING`）的 `failed` 到达，失败页面会按原因给出针对性的一键修复按钮及“改用 Java 并重新打开”。显式的运行时独立窗口启动（`LaunchSpec.RuntimeWindow: true`）省略 `--embed`，由 `winapk.exe` 自建并绘制 Win32 `WinApkAppWindow`（以 `CREATE_NO_WINDOW` 启动，避免 Windows 隐藏其首次 `ShowWindow`）。运行期间，前端根据可见的 `WinApkAppWindow` 与 `stderr` 的后端/生命周期日志跟踪状态，在侧边栏“在独立窗口中”列出该应用，衔接显示（`Process.Focus`）、停止（`Process.Stop` 投递 `WM_CLOSE`）、强制停止与诊断日志，启动被拒绝时自动打开失败窗格。对于嵌入会话，`Process.SetFrameHandler` 把每个 RGBA8 帧复制到界面自有的缓冲区，因为运行时会复用它的两块共享内存缓冲区，而 `ui.Bitmap.Update` 会保留传给它的图像。较新的帧替换尚未显示的帧，副本通过显示该应用的窗口的 `Window.Update` 送到视图；`Reattach` 在主窗口和应用的独立窗口之间切换这个窗口。指针、按键、文本、Back 和屏幕尺寸在两个后端都走同样的 `Process` 调用。可执行文件与其 `bin/art` 目录来自同一构建。
[Windows ARM64 验收记录](platform-notes.md#art-apk-framework-探针)
[前端验收](platform-notes.md#前端中的-art)

| 调用 | 运行时契约 |
|---|---|
| `Doctor(ctx, javaHome)` | `winapk doctor --json`：`Report` 包括 JVM、宿主和首选客体 ABI、GPU/Vulkan/ANGLE/ART 清单、Mac.apk 提交和功能级别。`ErrHostMismatch` 拒绝系统、CLI 和界面架构不一致的组合；`ErrVCRedistMissing` 表示缺少原生 VC++ DLL。 |
| `Inspect(ctx, path)` | `winapk inspect --json`：`APK`，包括包名、标签（`resources.arsc`）、版本、大小、SDK 级别、权限、ABI、原生库、GLES/Vulkan 使用、所需的最低 profile（`N0`–`N2`）、结论（`can-run`、`needs-native`、`not-yet`、`unsupported`）和启动器 PNG 图标；不运行任何东西 |
| `Launch(spec, report)` | 启动 `winapk run --embed <token>`（当前用户的重叠双工命名管道 `\\.\pipe\winapk-<token>` 与双缓冲自上而下 `RGBA8` 共享内存 `Local\winapk-frame-<token>`），或在 `spec.RuntimeWindow` 为 true 时启动不带 `--embed` 的 `winapk run`（运行时自建 Win32 `WinApkAppWindow`，经窗口可见性与 `stderr` 跟踪状态）；持续推送 `State`（`starting`、`running`、`stopped`、带 `PLAN.md` §14.2 类别的 `failed`、图形后端、结构化日志条目）及嵌入式 `*image.RGBA` 帧；单份 `LogsDir` 日志限制为 4 MiB，并将归档清理至最多 10 个文件 / 20 MiB |
| `Process.Stop`、`Kill`、`Focus`、`Back`、`Resize`、输入 | 发送优雅 `stop`（嵌入模式走双工管道 `WM_CLOSE`，`RuntimeWindow` 模式直接向 `WinApkAppWindow` 投递 `WM_CLOSE`）、立即 `Kill`、独立窗口前置 `Focus`、`back`、以 DIP 计的 `resize` 以及 `pointer`、`wheel`、`key`、`text`，不耦合 Win32 线程输入队列 |
| `Process.Reattach(window)` | 嵌入会话返回 `true`（前端在窗格与 MyGo 独立窗口之间移动 `*ui.Bitmap` 画面，无需重启运行时进程）；`RuntimeWindow` 会话返回 `false` |
| `InstallJava(ctx, dir, progress)` / `CheckJavaUpdate` | 通过 HTTPS 下载 Microsoft Build of OpenJDK 21，校验 SHA-256 及 `jvm.dll` PE（`0xAA64` ARM64 或 `0x8664` x64），解压到 `dir`，切换前执行 `winapk doctor` 自检，并在空闲时检查更新的 `21.x` 摘要 |
| 存储辅助函数 | `ManagedAPKPath`、`CopyAPK`、`RemoveManagedAPK`、`AppDataSize`、`TotalAppDataSize`、`ConvertedCodeSize`、`ClearAppData`、`ClearAppArtifacts`、`ClearConvertedCode` 与 `MoveDataDir` 管理 `<AppData>\android`、`apks`、`code` 和 `logs` |

## 示例数据

`winapk.Mock` 代替运行时：设计中的六个示例应用、标记为 `Demo` 的示例 `doctor` 报告、只报告状态的
进程（受限运行的 Tile Puzzle 以 `GUEST_SYMBOL_UNRESOLVED` 失败；Vulkan Cube 和 Old Calc 以暂不支持 /
不支持失败），以及只走一遍进度的 Java 安装。不从 APK 读取任何内容，也不运行任何东西；画面和诊断会
说明这一点。`WINAPK_FRESH=1` 以空的应用库、没有 Java 运行时启动。
