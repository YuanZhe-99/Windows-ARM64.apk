# 第三方代码

Windows-ARM64.apk 以 AGPL-3.0 授权。本清单列出它复用或嵌入的每个上游、用途及相应义务。声明文本本身见
`THIRD_PARTY_NOTICES.md`。

## 清单

| 组件 | 仓库与版本 | 用途 | 许可证 | 修改 | 义务 |
|---|---|---|---|---|---|
| MyGo | `egoist/mygo`，最新标签 | 界面框架、打包 | MIT | 无 | 保留版权声明；其内嵌的 Kage 编译器和 MingCute 图标为 Apache-2.0 |
| Kyokai、Easytier-MyGo 与 Nextcloud-MyGo 的文件 | `YuanZhe-99/Kyokai`、`YuanZhe-99/Easytier-MyGo`、`YuanZhe-99/Nextcloud-MyGo` | `tools/checkdocs`、`internal/version` 模式、MyGo 维护 skill、工作规范；Kyokai 是设计参考 | AGPL-3.0 / GPL-3.0，由其作者以 AGPL-3.0 重新授权 | 调整了名称和注释 | 除 Windows-ARM64.apk 自身许可证外无其他义务 |
| Microsoft Build of OpenJDK 21 | 21.0.13，`build-lock.json` | 构建 Java 侧；`winapk` 为 `--vm=jvm` 嵌入的 JVM | GPL-2.0 附 Classpath Exception | 无 | 默认 Java 运行时的外部依赖，不随包捆绑；前端可按需在私有目录内安装；随包捆绑的 ART 无需 Java |
| Vulkan-Headers | 1.4.363.0，经 vcpkg，`build-lock.json` | 编译 `winapk` 的 Vulkan 探测 | Apache-2.0 | 无 | 仅构建时使用；不随包发布 |
| zlib | 1.3.2，经 vcpkg，`build-lock.json` | 在 `winapk` 中解压 APK 条目（`apk.cpp`） | zlib | 无 | 以 DLL 形式随 `winapk.exe` 发布；保留其声明 |
| liblzma（XZ Utils） | 5.8.4，经 vcpkg，`build-lock.json` | 在 `winapk-bridge.dll` 中提供 `.xz` 资源解压 `NativeOs.xzDecompress`（`host_services.cpp`） | 0BSD | 无 | 以 `liblzma.dll` 形式随 `winapk.exe` 发布；保留其声明 |
| SQLite | 3.54.1，经 vcpkg，`build-lock.json` | 经上游的 `NativeSqlite`（`winapk-bridge.dll` 中的 `native_sqlite.cpp`）提供 `android.database.sqlite` | 公有领域 | 无 | 以 DLL 形式随 `winapk.exe` 发布；无须声明 |
| AOSP `frameworks/base/core/res` | 标签 `android-16.0.0_r2`，`build-lock.json` | 编译为 `bin/tools/framework-res.apk`，即应用解析 `@android:` 所用的平台资源 | Apache-2.0 | 无（与上游一样，所有 feature flag 编译为只读 true） | 随运行时发布；保留许可证和 NOTICE |
| Android SDK build-tools、平台和 NDK | build-tools 36.0.0、android-36、NDK r30，`build-lock.json` | 平台资源所用的 `aapt2`；构建夹具 APK、其中的库以及客体 ELF 夹具 | Android Software Development Kit License | 无 | 仅构建时使用；不随包发布，夹具是生成的，从不提交 |
| Capstone | 5.0.9 经 vcpkg，`build-lock.json` | 客体加载器对 ARM64 代码的筛查（`elf_loader.cpp`） | BSD-3-Clause | 无 | 本地运行时 ZIP 含 `capstone.dll` 及其声明，不含原生探测程序 |
| Android 的 `org.apache.http.legacy` | 经 Mac.apk（`macapk/thirdparty/apache-http-legacy`，来自 Android 14 系统镜像、AOSP `platform/external/apache-http`） | 打包进 `android-framework.jar` 的 Apache HttpClient 及 Android 的旧 HTTP 客户端，如同设备上的共享库 | Apache-2.0 | 无（上游已用其 DEX 转换器转换） | 随运行时发布；保留许可证和 Apache HttpComponents 的 NOTICE |
| Kotlin 编译器与标准库 | 2.4.0，Android Studio 自带，`build-lock.json` | 编译 Kotlin 夹具 T04；`kotlin-stdlib.jar` 转为 DEX 放入该 APK | Apache-2.0 | 无 | 仅构建时使用；夹具是生成的，从不提交，也不随包发布 |
| ANGLE 及公开 DEPS | `google/angle`、`801a1a5`、`build-lock.json` | 私有 ARM64 EGL/GLES 运行时（`bin\angle\`），含 Vulkan 与 D3D11 | BSD-3-Clause；链接的 GN 目标（`abseil-cpp` Apache-2.0、`vulkan_memory_allocator` MIT、`volk`/`ceval` MIT、`xxhash` BSD-2-Clause、`astc-encoder` Apache-2.0、Khronos 头文件 Apache-2.0/MIT、`zlib` Zlib、LLVM `libc++`/`libc++abi` Apache-2.0 附 LLVM 例外） | 固定 Chromium build 依赖适配锁定 SDK/自定义 VS，不改 renderer | 实际链接 GN 依赖审核已记录于 `THIRD_PARTY_NOTICES.md`；凡附带私有 ANGLE DLL 时须一并保留声明 |
| JetBrains Skiko / Skia | `org.jetbrains.skiko:skiko-awt-runtime-windows-arm64:0.150.2`，`build-lock.json` | P8 基于 Direct3D 12 的 AGSL `RuntimeShader` 与 `RenderEffect` GPU 后处理（`NativeSkiaD3D12` + `skiko-windows-arm64.dll`，T15）及 ART 共用光栅画布后备（`bin\skia\`） | Apache-2.0（Skiko）、BSD-3-Clause（Skia）、Unicode-DFS-2016（`icudtl.dat`） | 无（从 Maven Central 获取并经 SHA-256 与 `0xAA64` PE 校验的锁定产物） | 随包附带 `skiko-windows-arm64.dll` 时保留 Apache-2.0、Skia BSD-3-Clause 与 Unicode 声明 |
| 随包捆绑的 Windows ARM64/x64 ART 运行时（`android-13.0.0_r84` + SDK 33 APEX 启动输入 + `art-darwin` `763fab2`） | AOSP `android-13.0.0_r84`（`tests/windows-arm64/art/aosp-tree-sha256.json`）、`tiann/art-darwin`（`763fab2`）、Google SDK `arm64-v8a-33_r02.zip` / `x86_64-33_r02.zip`（`tests/windows-arm64/art/sdk33-runtime.sha256.json`），`build-lock.json` | 随包发布的原生 ARM64/x64 ART 运行时（`bin\art\`：5 个 ARM64/x64 DLL、经 D8 转换的 `framework.jar` 与 13 份 SDK 33 APEX 启动 JAR/ICU/时区数据），构建时由 `tools/artprep` 按需拉取校验，不提交进 Git 仓库 | Apache-2.0（ART/Conscrypt/art-darwin）、GPL-2.0 附 Classpath Exception（libcore `ojluni` 与 `core-oj.jar`）、Unicode/ICU、OpenSSL/ISC（BoringSSL）、MIT（Expat/BouncyCastle）、BSD-2-Clause（lz4）、Zlib | 应用 `art-darwin` high-heap 补丁、Windows ARM64 补丁（`tests/windows-arm64/art/r84-windows.patch`）及 Windows 原生适配层 | 随 `bin/art/` 一并发布 `licenses/ART-APACHE-2.0.txt`、`licenses/ART-libcore-GPL2-CE.txt` 与 `licenses/ART-darwin-NOTICE.txt`，并在 `THIRD_PARTY_NOTICES.md` 中记录声明 |
| Mac.apk | `kksimp/Mac.apk`，最新 `main`，`macapk/` 下的 git subtree（在 `86d4005`） | DEX 转换、Android Framework、APK/资源解析、加载器与桥代码 | AGPL-3.0（上游另提供商业许可，本项目不使用） | 为 Windows 原地修改，按提交记录 | 保留文件头和声明；每次发行附带 `macapk/` 的完整对应源码；其内含组件保留各自许可证（`macapk/THIRD_PARTY_NOTICES.txt`） |

## 仅限 X2 探针

`build-lock.json` 锁定未归档的 `azahar-emu/dynarmic` master 快照（6.7.0，2026-09-26）
和 A64 → x64 构建使用的六个子模块提交。归档许可证为 0BSD（Dynarmic）、MIT（mcl、robin-map、
Zydis 和 Zycore）、带可选二进制声明例外的 MIT（fmt）、BSD-3-Clause（Xbyak 和独立的 Capstone 5.0.9 A64 解码器）及 BSL-1.0（Boost 头文件）。
这些宽松条款允许该配置与 AGPL-3.0 组合。分发时须保留许可文本、声明及对应源码。
排除测试、Unicorn、A32、LLVM 反汇编及其他宿主汇编器。引擎和探针不参与打包。

## 商标

“Mac.apk”及其标志用于标识官方 Mac.apk 项目，不随代码授权（上游 `TRADEMARKS.md`）：分支必须使用不同的名称和图标，
可以说明“基于 Mac.apk”，不得自称官方或暗示获得认可。Windows-ARM64.apk 据此使用自己的名称和图标。Android 是 Google LLC 的商标。

## 外部前置依赖与排除项

发布包与本地打包产物依赖外部 ARM64 Microsoft Visual C++ v14 Redistributable；默认 `--vm=jvm` 运行时
还依赖包含 `java.desktop` 的 ARM64 OpenJDK 21（前端可按需下载、校验并安装至自有私有目录）。每次发布均包含
`LICENSE`、`THIRD_PARTY_NOTICES.md`、`licenses/` 下暂存的各类许可证声明（vcpkg、AOSP 资源、ANGLE、
Skia/Skiko 与随包 ART），以及独立的 AGPL-3.0 对应源码压缩包。

Vulkan loader（`vulkan-1.dll`）与 GPU 驱动属于 Windows 系统组件，绝不随包发布。Mac.apk 的 macOS 预编译产物
（ANGLE、MoltenVK、Skia `.dylib`）绝不进入 Windows 包。
