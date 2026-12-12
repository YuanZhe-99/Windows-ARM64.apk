<#
.SYNOPSIS
Builds Windows-ARM64.apk's runtime parts for Windows 11 ARM64 or the experimental x64 host.

.DESCRIPTION
Component Java builds Mac.apk's Java side (the Android framework, the boot
loader and the DEX converter) the way macapk/runtime/scripts/build.sh does:
one javac pass over macapk/runtime/java, android-framework.jar (everything but
com/macapk) and macapk-loader.jar (com/macapk), the bundled fonts, the
java.base and jdk.unsupported patch modules, the net_spi resolver provider and
bcprov. Component Host builds the native host (winapk.exe, native-probe.exe) and its
Java probe with CMake, Ninja and clang-cl from Visual Studio, for ARM64. Component
NativeProbe builds native-probe.exe, the guest formatting helper and ELF fixtures (T05–T08)
with the NDK.
JniProbe builds the real-JVM JNI probe, Android JNI/Bionic helpers and T09 fixture recipes.
Angle builds pinned ANGLE DLLs; AngleProbe builds only the optional host experiment.
Art builds and verifies the bundled Android 13 r84 ART runtime (5 host DLLs, SDK 33
boot inputs and D8-converted framework.jar) into build/windows-<arch>/bin/art/.

Output goes to build/windows-<arch>/ (lib/ and bin/). Nothing outside the
repository is changed, and nothing is installed.

.PARAMETER Component
Java, FrameworkRes, Fixtures (the APKs), Host, NativeProbe, JniProbe, Angle, AngleProbe, Skia, Art, or All.

.PARAMETER Configuration
Debug or Release (Host only).
#>
[CmdletBinding()]
param(
    [ValidateSet('Java', 'FrameworkRes', 'Fixtures', 'ElfFixtures', 'Host', 'NativeProbe', 'JniProbe', 'Angle', 'AngleProbe', 'Skia', 'Art', 'All')]
    [string]$Component = 'All',
    [ValidateSet('Debug', 'Release')]
    [string]$Configuration = 'Debug',
    [ValidateSet('arm64','x64')][string]$Arch = 'arm64'
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot\common.ps1"

$repo = Get-RepoRoot
$out = Join-Path $repo "build\windows-$Arch"
if ($Arch -eq 'x64' -and $Component -notin 'Java','Host','FrameworkRes','Skia','ElfFixtures','Fixtures','Angle','AngleProbe','Art') {
    throw "X0: unsupported x64 component $Component; build Java, FrameworkRes, Skia and Host separately"
}
$rt = Join-Path $repo 'macapk\runtime'

<# Builds the Java side into $out\lib. #>
function Build-Java {
    $jdk = Find-Jdk $Arch
    $javac = Join-Path $jdk 'bin\javac.exe'
    $jar = Join-Path $jdk 'bin\jar.exe'
    $lib = Join-Path $out 'lib'
    $classes = Join-Path $out 'classes'
    # Wiped every time, as upstream does: a class whose source went away must
    # not stay in the jars.
    Reset-Dir $classes
    New-Item -ItemType Directory -Force $lib | Out-Null

    Write-Step "Compiling Mac.apk's Java sources with $jdk"
    # Upstream skips sync-conflict copies ("Foo 2.java").
    $sources = Get-ChildItem (Join-Path $rt 'java') -Recurse -Filter *.java |
        Where-Object { $_.Name -notmatch ' [2-9]\.java$' } |
        Sort-Object FullName | ForEach-Object { Quote-ArgFile $_.FullName }
    $list = Join-Path $out '.java.list'
    Set-Content -Path $list -Value $sources -Encoding utf8NoBOM
    # Android's org.apache.http.legacy (macapk/thirdparty/apache-http-legacy): on
    # the classpath so the framework's own org.apache.http slice compiles against
    # it, then unpacked beside the classes (never over one javac wrote, nor
    # META-INF) so it lands in android-framework.jar, as build.sh does.
    $legacy = Join-Path $repo 'macapk\thirdparty\apache-http-legacy\org.apache.http.legacy.jvm.jar'
    $cp = if (Test-Path $legacy) { @('-cp', $legacy) } else { @() }
    Invoke-Checked $javac (@('-d', $classes, '--release', '21', '-encoding', 'UTF-8', '-Xlint:-options') + $cp + @("@$list"))
    if (Test-Path $legacy) {
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $zip = [IO.Compression.ZipFile]::OpenRead($legacy)
        try {
            foreach ($e in $zip.Entries) {
                if ($e.FullName.StartsWith('META-INF/') -or $e.FullName.EndsWith('/')) { continue }
                $dest = Join-Path $classes $e.FullName
                if (Test-Path $dest) { continue }
                New-Item -ItemType Directory -Force (Split-Path $dest) | Out-Null
                [IO.Compression.ZipFileExtensions]::ExtractToFile($e, $dest)
            }
        } finally { $zip.Dispose() }
    }

    Write-Step 'Packaging android-framework.jar'
    Push-Location $classes
    try {
        $fw = Get-ChildItem -Recurse -File -Filter *.class |
            ForEach-Object { [IO.Path]::GetRelativePath($classes, $_.FullName) } |
            Where-Object { -not $_.StartsWith('com\macapk\') } | ForEach-Object { Quote-ArgFile $_ }
        $fwList = Join-Path $out '.framework.list'
        Set-Content -Path $fwList -Value $fw -Encoding utf8NoBOM
        Invoke-Checked $jar @('--create', '--file', (Join-Path $lib 'android-framework.jar'), "@$fwList")
        # Every .ttf in runtime/fonts goes into the framework jar under fonts/.
        $fonts = Get-ChildItem (Join-Path $rt 'fonts') -Filter *.ttf -ErrorAction SilentlyContinue
        if ($fonts) {
            $fontDir = Join-Path $classes 'fonts'
            New-Item -ItemType Directory -Force $fontDir | Out-Null
            $fonts | Copy-Item -Destination $fontDir -Force
            Invoke-Checked $jar @('--update', '--file', (Join-Path $lib 'android-framework.jar'), 'fonts')
        }
    } finally { Pop-Location }

    # Copies of JDK classes, valid only on the JDK they came from: compiled
    # beside and swapped in, so a failed compile leaves the old ones.
    foreach ($patch in @(@{ Dir = 'java_base_patch'; Module = 'java.base' }, @{ Dir = 'jdk_unsupported_patch'; Module = 'jdk.unsupported' })) {
        $src = Join-Path $rt $patch.Dir
        if (-not (Test-Path $src)) { continue }
        Write-Step "Compiling $($patch.Dir) (--patch-module $($patch.Module))"
        $next = Join-Path $lib ".$($patch.Dir).new"
        Reset-Dir $next
        $files = Get-ChildItem $src -Recurse -Filter *.java | ForEach-Object FullName
        Invoke-Checked $javac (@('--patch-module', "$($patch.Module)=$src", '-encoding', 'UTF-8', '-d', $next) + $files)
        $dest = Join-Path $lib $patch.Dir
        if (Test-Path $dest) { Remove-Item -LiteralPath $dest -Recurse -Force }
        Move-Item -LiteralPath $next -Destination $dest
    }

    # The DNS resolver provider (JDK 18+ API), compiled apart from the
    # --release 21 pass, with its ServiceLoader manifest.
    $netSpi = Join-Path $rt 'net_spi'
    if (Test-Path $netSpi) {
        $files = Get-ChildItem $netSpi -Recurse -Filter *.java | Where-Object { $_.Name -notmatch ' [2-9]\.java$' } | ForEach-Object FullName
        if ($files) {
            Write-Step 'Compiling net_spi'
            Invoke-Checked $javac (@('-d', $classes, '-encoding', 'UTF-8', '-Xlint:-options') + $files)
        }
        $services = Join-Path $netSpi 'META-INF\services'
        if (Test-Path $services) {
            $dest = Join-Path $classes 'META-INF\services'
            New-Item -ItemType Directory -Force $dest | Out-Null
            Copy-Item (Join-Path $services '*') $dest -Force
        }
    }
    $keybinds = Join-Path $rt 'java\com\macapk\loader\keybinds'
    if (Test-Path $keybinds) {
        $dest = Join-Path $classes 'com\macapk\loader\keybinds'
        New-Item -ItemType Directory -Force $dest | Out-Null
        Copy-Item (Join-Path $keybinds '*') $dest -Force
    }

    Write-Step 'Packaging macapk-loader.jar'
    Push-Location $classes
    try {
        $loader = Join-Path $lib 'macapk-loader.jar'
        Invoke-Checked $jar @('--create', '--file', $loader, 'com/macapk')
        if (Test-Path 'META-INF\services') { Invoke-Checked $jar @('--update', '--file', $loader, 'META-INF/services') }
    } finally { Pop-Location }

    $bc = Join-Path $rt 'thirdparty\bcprov-jdk18on-1.79.jar'
    if (Test-Path $bc) { Copy-Item $bc $lib -Force }
    Write-Step "Java side built: $lib"
}

<#
Builds the platform resource package, bin\tools\framework-res.apk, from AOSP's
frameworks/base/core/res at the tag build-lock.json names: the recipe of
macapk/scripts/build_framework_res.sh (aapt2 compile with every feature flag
read-only true, then link with the flags of core/res/Android.bp).
Notes: built once and kept; the source archive and the compiled resources are
cached under build\windows-arm64\framework-res. The archive comes from
android.googlesource.com, whose archives are generated on request, so it is
checked by its content (the Apache-2.0 marker and the manifest), and the
resulting package is hashed and recorded in platform-notes.md.
#>
function Build-FrameworkRes {
    $tools = Join-Path $out 'bin\tools'
    $apk = Join-Path $tools 'framework-res.apk'
    if (Test-Path $apk) { Write-Step "framework-res.apk already built: $apk"; return }
    $sdk = Find-AndroidSdk
    $aapt2 = Join-Path $sdk.BuildTools 'aapt2.exe'
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    if ($lock.guest.frameworkRes.source -notmatch 'tag (\S+), API (\d+)') { throw 'build-lock.json: guest.frameworkRes.source names no tag and API' }
    $tag, $api = $Matches[1], $Matches[2]
    $versionName = if ($tag -match '^android-(\d+)\.') { $Matches[1] } else { $api }
    $work = Join-Path $out "framework-res\work-$tag"
    $src = Join-Path $work 'src'
    New-Item -ItemType Directory -Force $work, $tools | Out-Null

    if (-not (Test-Path (Join-Path $src 'AndroidManifest.xml'))) {
        Write-Step "Fetching frameworks/base/core/res at $tag"
        $tarball = Join-Path $work 'core-res.tar.gz'
        & curl.exe -sSfL --connect-timeout 15 --max-time 180 -o $tarball "https://android.googlesource.com/platform/frameworks/base/+archive/refs/tags/$tag/core/res.tar.gz"
        if ($LASTEXITCODE -eq 0) {
            Reset-Dir $src
            Invoke-Checked "$env:SystemRoot\System32\tar.exe" @('-xzf', $tarball, '-C', $src)
        } else {
            Write-Step "android.googlesource.com timed out; fetching tag $tag via GitHub aosp-mirror"
            $tmpGit = Join-Path $work 'git-sparse'
            Reset-Dir $tmpGit
            Reset-Dir $src
            Remove-Item -LiteralPath $src -Recurse -Force -ErrorAction SilentlyContinue
            Invoke-Checked 'git' @('-C', $tmpGit, 'init', '-q')
            Invoke-Checked 'git' @('-C', $tmpGit, 'config', 'core.autocrlf', 'false')
            Invoke-Checked 'git' @('-C', $tmpGit, 'sparse-checkout', 'init', '--cone')
            Invoke-Checked 'git' @('-C', $tmpGit, 'sparse-checkout', 'set', 'core/res')
            Invoke-Checked 'git' @('-C', $tmpGit, 'fetch', '--depth', '1', '--filter=tree:0', 'https://github.com/aosp-mirror/platform_frameworks_base', "refs/tags/$tag")
            Invoke-Checked 'git' @('-C', $tmpGit, 'checkout', '-q', 'FETCH_HEAD')
            Move-Item -LiteralPath (Join-Path $tmpGit 'core\res') -Destination $src
            Remove-Item -LiteralPath $tmpGit -Recurse -Force
        }
        if (-not (Test-Path (Join-Path $src 'MODULE_LICENSE_APACHE2'))) { throw 'the archive did not unpack to a core/res tree (no MODULE_LICENSE_APACHE2)' }
    }

    # Every featureFlag the sources name, all read-only true, as upstream.
    $flags = Get-ChildItem (Join-Path $src 'res') -Recurse -Filter *.xml | Select-String -Pattern 'featureFlag="!?([^"]+)"' -AllMatches |
        ForEach-Object { $_.Matches } | ForEach-Object { $_.Groups[1].Value }
    $flags += Select-String -Path (Join-Path $src 'AndroidManifest.xml') -Pattern 'featureFlag="!?([^"]+)"' -AllMatches |
        ForEach-Object { $_.Matches } | ForEach-Object { $_.Groups[1].Value }
    $flagArg = (($flags | Sort-Object -Unique) | ForEach-Object { "${_}:ro=true" }) -join ','
    $flagArgs = if ($flagArg) { @('--feature-flags', $flagArg) } else { @() }
    Write-Step "$(($flags | Sort-Object -Unique).Count) feature flags (all :ro=true)"

    $compiled = Join-Path $work 'compiled.zip'
    if (-not (Test-Path $compiled)) {
        Write-Step 'aapt2 compile'
        Invoke-Checked $aapt2 (@('compile', '--dir', (Join-Path $src 'res'), '--pseudo-localize') + $flagArgs + @('-o', $compiled))
    }
    Write-Step 'aapt2 link'
    $next = "$apk.new"
    Invoke-Checked $aapt2 (@('link', '-o', $next) + $flagArgs + @(
        '--manifest', (Join-Path $src 'AndroidManifest.xml'), '-A', (Join-Path $src 'assets'),
        '--private-symbols', 'com.android.internal', '--no-auto-version', '--auto-add-overlay',
        '--min-sdk-version', $api, '--target-sdk-version', $api,
        '--version-code', $api, '--version-name', $versionName, $compiled))
    Move-Item -LiteralPath $next -Destination $apk -Force
    $hash = (Get-FileHash $apk -Algorithm SHA256).Hash.ToLower()
    Write-Step "framework-res.apk built from AOSP $tag (API $api, Apache-2.0): $([math]::Round((Get-Item $apk).Length / 1MB, 1)) MB, sha256 $hash"
}

<#
Builds the fixture APKs from tests\windows-arm64\apk-fixtures into tests\fixtures
(generated, never committed): aapt2 compile and link against the locked
android.jar, javac, d8, zipalign and apksigner.
Notes: each APK is signed with a debug key made under build\ on first use (never
committed); its classes.dex is reproducible from the source and is hashed into
tests\fixtures\<name>.json with the build parameters (AGENTS.md: every fixture
has source, build parameters, a hash and expected output).
#>
function Build-Fixtures {
    $sdk = Find-AndroidSdk
    $jdk = Find-Jdk $Arch
    $env:JAVA_HOME = $jdk
    $bt = $sdk.BuildTools
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $fixtures = Join-Path $repo 'tests\fixtures'
    New-Item -ItemType Directory -Force $fixtures | Out-Null
    $key = Join-Path $out 'fixtures\debug.keystore'
    if (-not (Test-Path $key)) {
        New-Item -ItemType Directory -Force (Split-Path $key) | Out-Null
        Write-Step 'Making the fixture debug key'
        Invoke-Checked (Join-Path $jdk 'bin\keytool.exe') @('-genkeypair', '-keystore', $key, '-storepass', 'android', '-keypass', 'android',
            '-alias', 'fixture', '-keyalg', 'RSA', '-keysize', '2048', '-validity', '10000', '-dname', 'CN=Windows-ARM64.apk fixture')
    }
    foreach ($dir in Get-ChildItem (Join-Path $repo 'tests\windows-arm64\apk-fixtures') -Directory) {
        $name = $dir.Name
        Write-Step "Building fixture $name.apk"
        $work = Join-Path $out "fixtures\$name"
        Reset-Dir $work
        $gen = Join-Path $work 'gen'; $classes = Join-Path $work 'classes'; $dex = Join-Path $work 'dex'
        New-Item -ItemType Directory -Force $gen, $classes, $dex | Out-Null
        $res = Join-Path $work 'res.zip'
        Invoke-Checked (Join-Path $bt 'aapt2.exe') @('compile', '--dir', (Join-Path $dir.FullName 'res'), '-o', $res)
        $unsigned = Join-Path $work 'unsigned.apk'
        $assetsDir = Join-Path $dir.FullName 'assets'
        $assetArgs = if (Test-Path $assetsDir) { @('-A', $assetsDir) } else { @() }
        Invoke-Checked (Join-Path $bt 'aapt2.exe') (@('link', '-o', $unsigned, '-I', $sdk.AndroidJar,
            '--manifest', (Join-Path $dir.FullName 'AndroidManifest.xml'), '--java', $gen) + $assetArgs + @($res))
        $sources = @(Get-ChildItem (Join-Path $dir.FullName 'src'), $gen -Recurse -Filter *.java | ForEach-Object FullName)
        Invoke-Checked (Join-Path $jdk 'bin\javac.exe') (@('-d', $classes, '-source', '8', '-target', '8', '-encoding', 'UTF-8',
            '-bootclasspath', $sdk.AndroidJar, '-Xlint:-options') + $sources)
        # src/**/*.kt: compiled after the Java (R included) against it; the Kotlin standard
        # library goes into the DEX with the app's classes, as a Gradle build does.
        $kt = @(Get-ChildItem (Join-Path $dir.FullName 'src') -Recurse -Filter *.kt | ForEach-Object FullName)
        $stdlib = @()
        if ($kt) {
            $kotlinc = Find-Kotlinc
            Invoke-Checked (Join-Path $kotlinc 'bin\kotlinc.bat') (@('-jvm-target', '1.8', '-no-reflect',
                '-classpath', "$($sdk.AndroidJar);$classes", '-d', $classes) + $kt)
            $stdlib = @(Join-Path $kotlinc 'lib\kotlin-stdlib.jar')
        }
        $classFiles = @(Get-ChildItem $classes -Recurse -Filter *.class | ForEach-Object FullName)
        $d8 = & (Join-Path $bt 'd8.bat') @(@('--release', '--min-api', '24', '--lib', $sdk.AndroidJar, '--output', $dex) + $classFiles + $stdlib) 2>&1
        if ($LASTEXITCODE -ne 0) { $d8 | Write-Host; throw "d8.bat exited with $LASTEXITCODE" }
        # d8 36.0.0 rewrites Kotlin metadata up to 2.2 and reports every newer kotlin-stdlib 2.4
        # class it leaves as it is, with stack traces (about a megabyte); the DEX code is
        # unaffected. So a Kotlin fixture's d8 output is shown only when d8 fails.
        if ($kt) { Write-Step "d8: $(@($d8 | Where-Object { "$_" -match 'kotlin metadata' }).Count) notes on Kotlin metadata newer than it rewrites (code unaffected)" }
        else { $d8 | Write-Host }
        # classes.dex goes in beside the resources, stored as the platform expects it.
        Add-Type -AssemblyName System.IO.Compression, System.IO.Compression.FileSystem
        $zip = [IO.Compression.ZipFile]::Open($unsigned, 'Update')
        try { [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, (Join-Path $dex 'classes.dex'), 'classes.dex', 'Optimal') | Out-Null }
        finally { $zip.Dispose() }
        # jni/*.c: one arm64-v8a library each, built with the locked NDK for the APK's minSdk.
        $jni = Join-Path $dir.FullName 'jni'
        $libs = @()
        if (Test-Path $jni) {
            $clang = Find-AndroidNdk
            $ndkRoot = Split-Path (Split-Path (Split-Path (Split-Path (Split-Path (Split-Path $clang)))))
            $glslc = Join-Path $ndkRoot 'shader-tools\windows-x86_64\glslc.exe'
            $shaders = @(Get-ChildItem -Path "$jni\*" -Include *.vert, *.frag -File)
            foreach ($sh in $shaders) {
                Invoke-Checked $glslc @('--target-env=vulkan1.0', '-mfmt=c', '-o', (Join-Path $work "$($sh.Name).inc"), $sh.FullName)
            }
            [xml]$manifest = Get-Content (Join-Path $dir.FullName 'AndroidManifest.xml') -Raw
            $api = $manifest.manifest.'uses-sdk'.GetAttribute('minSdkVersion', 'http://schemas.android.com/apk/res/android')
            $recipes = if (Test-Path (Join-Path $jni 'fixtures.psd1')) {
                (Import-PowerShellDataFile (Join-Path $jni 'fixtures.psd1')).Fixtures
            } else {
                @(Get-ChildItem $jni -Filter *.c | ForEach-Object {
                    @{ Source = $_.Name; Name = "lib$($_.BaseName).so"; Links = @() }
                })
            }
            foreach ($recipe in $recipes) {
                $so = Join-Path $work $recipe.Name
                $links = @($recipe.Links | ForEach-Object { Join-Path $work $_ })
                $system = @(if ($recipe.ContainsKey('AndroidLibraries')) {
                    $recipe.AndroidLibraries | ForEach-Object { "-l$_" }
                })
                Invoke-Checked $clang (@("--target=aarch64-linux-android$api", '-shared', '-fPIC', '-O2', "-I$work",
                    '-Wl,-z,max-page-size=16384', "-Wl,-soname,$($recipe.Name)", '-o', $so,
                    (Join-Path $jni $recipe.Source)) + $links + $system)
                # PLAN.md §7: every built ELF is checked to be ELF64 for AArch64 (e_machine 183).
                $b = [IO.File]::ReadAllBytes($so)
                if (-not ($b[0] -eq 0x7F -and $b[1] -eq 0x45 -and $b[4] -eq 2 -and [BitConverter]::ToUInt16($b, 18) -eq 183)) { throw "$so is not an ELF64 AArch64 library" }
                Write-Step "$([IO.Path]::GetFileName($so)): ELF64 AArch64"
                $libs += $so
            }
        }
        if ($libs) {
            $zip = [IO.Compression.ZipFile]::Open($unsigned, 'Update')
            try { foreach ($so in $libs) { [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $so, "lib/arm64-v8a/$([IO.Path]::GetFileName($so))", 'Optimal') | Out-Null } }
            finally { $zip.Dispose() }
        }
        $aligned = Join-Path $work 'aligned.apk'
        Invoke-Checked (Join-Path $bt 'zipalign.exe') @('-f', '-p', '4', $unsigned, $aligned)
        $apk = Join-Path $fixtures "$name.apk"
        Invoke-Checked (Join-Path $bt 'apksigner.bat') @('sign', '--ks', $key, '--ks-pass', 'pass:android', '--ks-key-alias', 'fixture', '--out', $apk, $aligned)
        Remove-Item "$apk.idsig" -ErrorAction SilentlyContinue
        $info = [ordered]@{
            fixture = $name
            source = "tests/windows-arm64/apk-fixtures/$name"
            buildTools = Split-Path $bt -Leaf
            platform = Split-Path (Split-Path $sdk.AndroidJar) -Leaf
            javac = '-source 8 -target 8 -bootclasspath android.jar'
            d8 = '--release --min-api 24'
            dexSha256 = (Get-FileHash (Join-Path $dex 'classes.dex') -Algorithm SHA256).Hash.ToLower()
            apkSha256 = (Get-FileHash $apk -Algorithm SHA256).Hash.ToLower()
        }
        if ($kt) {
            $info.kotlinc = "$($lock.guest.kotlinc.version) -jvm-target 1.8 -no-reflect"
            $info.kotlinStdlibSha256 = (Get-FileHash $stdlib[0] -Algorithm SHA256).Hash.ToLower()
        }
        if ($libs) {
            $info.ndk = $lock.guest.androidNdk.version
            $info.clang = "--target=aarch64-linux-android$api -shared -fPIC -O2 -Wl,-z,max-page-size=16384 -Wl,-soname,<recipe.Name>"
            $info.nativeRecipes = $recipes
            $info.libs = [ordered]@{}
            foreach ($so in $libs) { $info.libs["lib/arm64-v8a/$([IO.Path]::GetFileName($so))"] = (Get-FileHash $so -Algorithm SHA256).Hash.ToLower() }
        }
        if ($name -eq 'hello-gles') {
            $info.expected = 'T10.java: distinct RGBA8 halves after resize with one context; no-current and read-only buffer refused; explicit unavailable Vulkan fails'
        }
        if ($name -eq 'hello-surface') {
            $info.expected = 'T10.surface: client extent follows resize; Java release, detach, spent/unknown tokens and a distinct reattachment verified'
        }
        if ($name -eq 'hello-guest-gles') {
            $info.expected = 'T11: texture/FBO and blended shader readback, minimize refusal/restore, resize and drawable replacement, EGL proc/token refusals and normal teardown'
        }
        if ($name -eq 'hello-vulkan-wsi') {
            $info.expected = 'T13.wsi: real WSI, graphics pipeline + offscreen VkImage shader readback, guest VkAllocationCallbacks thunk, coherent GPU transfer-buffer readback, three swapchain presents through minimize/restore and resize, stale surface refusal and teardown'
        }
        $info | ConvertTo-Json -Depth 6 | Set-Content (Join-Path $fixtures "$name.json") -Encoding utf8NoBOM
        Write-Step "$name.apk: dex sha256 $($info.dexSha256)"
    }
}

<#
Writes $dest with one controlled ELF defect (tests/windows-arm64/guest-elf/fixtures.psd1, Mutation).
T06 patches one structural field; T07 changes a version name and its matching hash, or one chain offset.
Notes: little-endian ELF64 offsets; program header i is at e_phoff + 56 * i.
#>
function Write-ElfMutation([string]$src, [string]$dest, [string]$mutation) {
    $b = [IO.File]::ReadAllBytes($src)
    $u16 = { param($o) [BitConverter]::ToUInt16($b, $o) }
    $u32 = { param($o) [BitConverter]::ToUInt32($b, $o) }
    $u64 = { param($o) [BitConverter]::ToUInt64($b, $o) }
    $put = { param($o, [byte[]]$v) [Array]::Copy($v, 0, $b, $o, $v.Length) }
    $phoff = & $u64 0x20
    $phnum = & $u16 0x38
    $ph = 0..($phnum - 1) | ForEach-Object { $at = $phoff + 56 * $_; [pscustomobject]@{ At = $at; Type = (& $u32 $at); Flags = (& $u32 ($at + 4)); Offset = (& $u64 ($at + 8)); Vaddr = (& $u64 ($at + 16)) } }
    $loads = @($ph | Where-Object Type -EQ 1)
    switch ($mutation) {
        'bad-magic' { $b[3] = [byte][char]'X' }
        'truncated' { $b = $b[0..0xFFF] }
        'phdr-range' { & $put 0x38 ([BitConverter]::GetBytes([uint16]0xFFFF)) }
        # PT_LOAD 1's p_memsz grows 16 bytes into PT_LOAD 2 (moving a vaddr would break alignment first).
        'overlap' { & $put ($loads[1].At + 40) ([BitConverter]::GetBytes([uint64]($loads[2].Vaddr - $loads[1].Vaddr + 16))) }
        'rwx' { $x = $loads | Where-Object { $_.Flags -band 1 } | Select-Object -First 1; & $put ($x.At + 4) ([BitConverter]::GetBytes([uint32]7)) }
        'et-exec' { & $put 0x10 ([BitConverter]::GetBytes([uint16]2)) }
        'unknown-reloc' {
            # The first DT_RELA entry's type (the low half of r_info) becomes 0x7fff.
            $dyn = $ph | Where-Object Type -EQ 2
            for ($e = $dyn.Offset; ; $e += 16) {
                $tag = & $u64 $e
                if ($tag -eq 0) { throw "$src has no DT_RELA" }
                if ($tag -eq 7) { $rela = & $u64 ($e + 8); break }
            }
            $seg = $loads | Where-Object { $_.Vaddr -le $rela } | Select-Object -Last 1
            & $put ($rela - $seg.Vaddr + $seg.Offset + 8) ([BitConverter]::GetBytes([uint32]0x7FFF))
        }
        { $_ -in 'unknown-version', 'bad-version-chain' } {
            $dyn = $ph | Where-Object Type -EQ 2
            $tags = @{}
            for ($e = $dyn.Offset; (& $u64 $e) -ne 0; $e += 16) { $tags[(& $u64 $e)] = & $u64 ($e + 8) }
            $offset = {
                param([uint64]$address)
                $segment = $loads | Where-Object { $_.Vaddr -le $address } | Select-Object -Last 1
                $address - $segment.Vaddr + $segment.Offset
            }
            $need = & $offset $tags[[uint64]0x6ffffffe]
            if ($mutation -eq 'bad-version-chain') {
                & $put ($need + 12) ([BitConverter]::GetBytes([uint32]1))
            } else {
                # Change the version name and matching ELF hash, keeping the version table valid.
                $strings = & $offset $tags[[uint64]5]
                [long]$hash = 0
                foreach ($character in [Text.Encoding]::ASCII.GetBytes('NOPE')) {
                    $hash = ($hash -shl 4) + $character
                    $high = $hash -band 0xf0000000
                    if ($high) { $hash = $hash -bxor ($high -shr 24) }
                    $hash = $hash -band (-bnot $high)
                }
                for (;;) {
                    $aux = $need + (& $u32 ($need + 8))
                    for ($n = 0; $n -lt (& $u16 ($need + 2)); $n++) {
                        & $put ($strings + (& $u32 ($aux + 8))) ([Text.Encoding]::ASCII.GetBytes('NOPE'))
                        & $put $aux ([BitConverter]::GetBytes([uint32]$hash))
                        $aux += & $u32 ($aux + 12)
                    }
                    $next = & $u32 ($need + 12)
                    if (-not $next) { break }
                    $need += $next
                }
            }
        }
        default { throw "unknown mutation $mutation" }
    }
    [IO.File]::WriteAllBytes($dest, $b)
}

<#
Builds the guest ELF fixtures (T05, T06, T07, T08) that tests/windows-arm64/guest-elf/fixtures.psd1
lists into tests\fixtures\elf with the NDK, and records their build parameters and hashes in
fixtures.json there. Notes: generated, never committed (AGENTS.md).
#>
function Build-ElfFixtures {
    $clang = Find-AndroidNdk
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $src = Join-Path $repo 'tests\windows-arm64\guest-elf'
    $table = Import-PowerShellDataFile (Join-Path $src 'fixtures.psd1')
    $dir = Join-Path $repo 'tests\fixtures\elf'
    New-Item -ItemType Directory -Force $dir | Out-Null
    # Only the files this table names are replaced (Reset-Dir clears under build\ alone).
    foreach ($n in @($table.Fixtures.Name) + 'fixtures.json') { Remove-Item (Join-Path $dir $n) -ErrorAction SilentlyContinue }
    $clangVersion = (& $clang --version | Select-Object -First 1)
    $records = foreach ($f in $table.Fixtures) {
        $dest = Join-Path $dir $f.Name
        $rec = [ordered]@{ name = $f.Name; fixture = $f.Id }
        if ($f.ContainsKey('Mutation')) {
            Write-ElfMutation (Join-Path $dir $f.From) $dest $f.Mutation
            $rec.from = $f.From
            $rec.mutation = $f.Mutation
        } else {
            $soname = if ($f.ContainsKey('Soname')) { $f.Soname } else { $f.Name }
            $common = if ($f.ContainsKey('Common')) { $f.Common } else { $table.Common }
            $cargs = @("--target=$($f.Target)") + $common + $f.Flags + @("-Wl,-soname,$soname", '-o', $dest, (Join-Path $src $f.Source))
            if ($f.ContainsKey('Links')) { $cargs += @($f.Links | ForEach-Object { Join-Path $dir $_ }) }
            if ($f.ContainsKey('Libraries')) { $cargs += @($f.Libraries | ForEach-Object { "-l$_" }) }
            Invoke-Checked $clang $cargs
            $rec.source = "tests/windows-arm64/guest-elf/$($f.Source)"
            $rec.clang = ($cargs -join ' ')
        }
        if ($f.ContainsKey('Expect')) { $rec.expect = "$($f.Expect): $($f.Reason)" }
        if ($f.ContainsKey('Result')) { $rec.expect = $f.Result }
        $bytes = [IO.File]::ReadAllBytes($dest)
        if ($f.ContainsKey('Target') -and $f.Target -eq 'aarch64-linux-android30' -and
            ($bytes[4] -ne 2 -or [BitConverter]::ToUInt16($bytes, 18) -ne 183)) {
            throw "$($f.Name) is not ELF64 AArch64"
        }
        $rec.sha256 = (Get-FileHash $dest -Algorithm SHA256).Hash.ToLower()
        Write-Step "$($f.Id) $($f.Name): $($rec.sha256.Substring(0, 16))"
        $rec
    }
    [ordered]@{ ndk = $lock.guest.androidNdk.version; compiler = $clangVersion; fixtures = @($records) } |
        ConvertTo-Json -Depth 4 | Set-Content (Join-Path $dir 'fixtures.json') -Encoding utf8NoBOM
}

<# Builds the audited Android-ABI formatting helper, not a Windows DLL or a system libc. #>
function Build-GuestBionic {
    $clang = Find-AndroidNdk
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $directory = Join-Path $out 'bin\guest'
    New-Item -ItemType Directory -Force $directory | Out-Null
    $library = Join-Path $directory 'libwinapk-bionic.so'
    $source = 'macapk/runtime/guest/bionic/format.c'
    $arguments = @('--target=aarch64-linux-android30', '-shared', '-fPIC', '-fno-stack-protector',
                   '-O2', '-nostdlib', '-fno-builtin', '-Wall', '-Wextra', '-Werror',
                   '-Wl,-soname,libwinapk-bionic.so', '-o', $library, (Join-Path $repo $source))
    Invoke-Checked $clang $arguments
    $bytes = [IO.File]::ReadAllBytes($library)
    if ($bytes[0] -ne 0x7f -or $bytes[4] -ne 2 -or [BitConverter]::ToUInt16($bytes, 18) -ne 183) {
        throw 'guest formatting helper is not ELF64 AArch64'
    }
    $record = [ordered]@{
        source = $source; ndk = $lock.guest.androidNdk.version
        compiler = (& $clang --version | Select-Object -First 1)
        arguments = $arguments
        sha256 = (Get-FileHash $library -Algorithm SHA256).Hash.ToLower()
    }
    $record | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $directory 'bionic.json') -Encoding utf8NoBOM
    Write-Step "libwinapk-bionic.so: ELF64 AArch64, $($record.sha256.Substring(0, 16))"

    $n2Lib = Join-Path $directory 'libwinapk-bionic-n2.so'
    $n2Src = 'macapk/runtime/guest/bionic/bionic_n2_guest.c'
    $n2Args = @('--target=aarch64-linux-android30', '-shared', '-fPIC', '-fno-stack-protector',
                '-O2', '-nostdlib', '-fno-builtin', '-Wall', '-Wextra', '-Werror',
                '-Wl,-soname,libwinapk-bionic-n2.so', '-o', $n2Lib, (Join-Path $repo $n2Src))
    Invoke-Checked $clang $n2Args
    $n2Bytes = [IO.File]::ReadAllBytes($n2Lib)
    if ($n2Bytes[0] -ne 0x7f -or $n2Bytes[4] -ne 2 -or [BitConverter]::ToUInt16($n2Bytes, 18) -ne 183) {
        throw 'guest N2 Bionic helper is not ELF64 AArch64'
    }
    $n2Record = [ordered]@{
        source = $n2Src; ndk = $lock.guest.androidNdk.version
        compiler = (& $clang --version | Select-Object -First 1)
        arguments = $n2Args
        sha256 = (Get-FileHash $n2Lib -Algorithm SHA256).Hash.ToLower()
    }
    $n2Record | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $directory 'bionic-n2.json') -Encoding utf8NoBOM
    Write-Step "libwinapk-bionic-n2.so: ELF64 AArch64, $($n2Record.sha256.Substring(0, 16))"
}

<# Builds the Android-only JNI varargs helper and records its toolchain, flags and content hash. #>
function Build-GuestJni {
    $clang = Find-AndroidNdk
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $directory = Join-Path $out 'bin\guest'
    New-Item -ItemType Directory -Force $directory | Out-Null
    $library = Join-Path $directory 'libwinapk-jni.so'
    $source = 'macapk/runtime/guest/jni/calls.c'
    $arguments = @('--target=aarch64-linux-android30', '-shared', '-fPIC', '-fno-stack-protector',
                   '-O2', '-nostdlib', '-fno-builtin', '-Wall', '-Wextra', '-Werror',
                   '-Wl,-soname,libwinapk-jni.so', '-o', $library, (Join-Path $repo $source))
    Invoke-Checked $clang $arguments
    $bytes = [IO.File]::ReadAllBytes($library)
    if ($bytes[0] -ne 0x7f -or $bytes[4] -ne 2 -or [BitConverter]::ToUInt16($bytes, 18) -ne 183) {
        throw 'guest JNI helper is not ELF64 AArch64'
    }
    $record = [ordered]@{
        source = $source; ndk = $lock.guest.androidNdk.version
        compiler = (& $clang --version | Select-Object -First 1)
        arguments = $arguments
        sha256 = (Get-FileHash $library -Algorithm SHA256).Hash.ToLower()
    }
    $record | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $directory 'jni.json') -Encoding utf8NoBOM
    Write-Step "libwinapk-jni.so: ELF64 AArch64, $($record.sha256.Substring(0, 16))"
}

<# Builds pinned native ANGLE DLLs privately with its public DEPS. #>
function Build-Angle {
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $record = $lock.host.angle
    $argsText = (Get-Content (Join-Path $repo $record.gnArgs) -Raw).Replace('target_cpu = "arm64"', "target_cpu = `"$Arch`"")
    $argsHash = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($argsText))).ToLower()
    $deps = Join-Path $out 'deps'
    $dest = Join-Path $out 'bin\angle'
    $metaPath = Join-Path $dest 'angle.json'
    $licensePath = Join-Path $deps 'angle\LICENSE'
    $headerPath = Join-Path $deps 'angle\include\EGL\eglext_angle.h'
    if ((Test-Path -LiteralPath $metaPath) -and (Test-Path -LiteralPath $licensePath) -and (Test-Path -LiteralPath $headerPath)) {
        try {
            $meta = Get-Content -LiteralPath $metaPath -Raw | ConvertFrom-Json
            $wantArgsSha = $argsHash
            $patchesOk = ($meta.patches.Count -eq $record.patches.Count)
            if ($patchesOk) {
                for ($i = 0; $i -lt $record.patches.Count; $i++) {
                    $pSha = (Get-FileHash (Join-Path $repo $record.patches[$i]) -Algorithm SHA256).Hash.ToLower()
                    if ($meta.patches[$i].path -ne $record.patches[$i] -or $meta.patches[$i].sha256 -ne $pSha) { $patchesOk = $false; break }
                }
            }
            $dllsOk = $true
            foreach ($dllName in 'libEGL.dll', 'libGLESv2.dll', 'd3dcompiler_47.dll') {
                $dllFile = Join-Path $dest $dllName
                if (-not (Test-Path -LiteralPath $dllFile) -or (Get-PeMachine $dllFile) -ne $Arch -or
                    (Get-FileHash $dllFile -Algorithm SHA256).Hash.ToLower() -ne $meta.sha256.$dllName) {
                    $dllsOk = $false; break
                }
            }
            if ($meta.commit -eq $record.commit -and $meta.depotToolsCommit -eq $record.depotToolsCommit -and
                $meta.windowsSdk -eq $lock.host.windowsSdk.version -and $meta.argsSha256 -eq $wantArgsSha -and
                $patchesOk -and $dllsOk) {
                Write-Step "ANGLE DLLs already staged and verified: $dest"
                return
            }
        } catch {
            Write-Step "Rebuilding ANGLE (existing metadata unreadable: $($_.Exception.Message))"
        }
    }
    New-Item -ItemType Directory -Force $deps | Out-Null
    foreach ($source in @(
        @{ Name = 'depot_tools'; Url = 'https://chromium.googlesource.com/chromium/tools/depot_tools.git'; Fallback = ''; Commit = $record.depotToolsCommit },
        @{ Name = 'angle'; Url = $record.source; Fallback = 'https://github.com/google/angle'; Commit = $record.commit }
    )) {
        $path = Join-Path $deps $source.Name
        if ((Test-Path -LiteralPath $path) -and -not (Test-Path -LiteralPath (Join-Path $path '.git'))) {
            Remove-Item -LiteralPath $path -Recurse -Force
        }
        if (-not (Test-Path $path)) {
            & git clone --depth 1 $source.Url $path
            if ($LASTEXITCODE -ne 0) {
                if ($source.Fallback) {
                    Write-Step "$($source.Name) clone from $($source.Url) failed; trying $($source.Fallback)"
                    if (Test-Path $path) { Remove-Item -LiteralPath $path -Recurse -Force }
                    Invoke-Checked 'git' @('clone', '--depth', '1', $source.Fallback, $path)
                } else {
                    throw "git clone $($source.Url) exited with $LASTEXITCODE"
                }
            }
        }
        $remotes = @(& git -C $path remote)
        if ($LASTEXITCODE -ne 0) { throw "Not a source checkout: $path" }
        if ($remotes -contains 'origin') {
            Invoke-Checked 'git' @('-C', $path, 'remote', 'set-url', 'origin', $source.Url)
        } else {
            Invoke-Checked 'git' @('-C', $path, 'remote', 'add', 'origin', $source.Url)
        }
        $head = & git -C $path rev-parse HEAD
        if ($LASTEXITCODE -ne 0) { throw "Not a source checkout: $path" }
        $changes = & git -C $path status --porcelain --untracked-files=no
        if ($LASTEXITCODE -ne 0 -or $changes) { throw "Inspect local source changes before building $($source.Name)" }
        if ($head.Trim() -ne $source.Commit) {
            & git -C $path fetch --depth 1 origin $source.Commit
            if ($LASTEXITCODE -ne 0 -and $source.Fallback) {
                Invoke-Checked 'git' @('-C', $path, 'fetch', '--depth', '1', $source.Fallback, $source.Commit)
            } elseif ($LASTEXITCODE -ne 0) {
                throw "git fetch $($source.Commit) exited with $LASTEXITCODE"
            }
            Invoke-Checked 'git' @('-C', $path, 'checkout', '--detach', $source.Commit)
        }
    }
    $client = @'
solutions = [
  {
    "name": "angle",
    "url": "https://chromium.googlesource.com/angle/angle",
    "managed": False,
    "custom_deps": {},
    "custom_vars": {
      "checkout_angle_cl_deps": False,
      "checkout_angle_dawn_deps": False,
      "checkout_angle_internal": False,
      "checkout_angle_restricted_traces": False,
      "checkout_extra_traces": False,
    },
  },
]
'@
    $clientPath = Join-Path $deps '.gclient'
    if (Test-Path $clientPath) {
        $existing = Get-Content $clientPath -Raw
        if ($existing.Replace("`r", '').Trim() -ne $client.Replace("`r", '').Trim()) { throw 'Inspect the existing ANGLE .gclient configuration before changing it' }
    } else { $client | Set-Content $clientPath -Encoding utf8NoBOM }
    $depot = Join-Path $deps 'depot_tools'
    $angle = Join-Path $deps 'angle'
    $savedEnv = @{}
    foreach ($name in 'PATH', 'DEPOT_TOOLS_UPDATE', 'DEPOT_TOOLS_WIN_TOOLCHAIN', 'CIPD_CACHE_DIR', 'VPYTHON_VIRTUALENV_ROOT', 'GYP_MSVS_OVERRIDE_PATH', 'GYP_MSVS_VERSION') {
        $savedEnv[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
    }
    try {
        $env:DEPOT_TOOLS_UPDATE = '0'
        $env:DEPOT_TOOLS_WIN_TOOLCHAIN = '0'
        $env:CIPD_CACHE_DIR = Join-Path $deps 'cache\cipd'
        $env:VPYTHON_VIRTUALENV_ROOT = Join-Path $deps 'cache\vpython'
        $env:PATH = "$depot;$env:PATH"
        $syncStamp = Join-Path $deps '.winapk-angle-synced'
        $alreadySynced = (Test-Path $syncStamp) -and ((Get-Content $syncStamp -Raw).Trim() -eq $record.commit) -and
            (Test-Path (Join-Path $angle 'buildtools\win\gn.exe')) -and
            (Test-Path (Join-Path $angle 'third_party\llvm-build\Release+Asserts\bin\clang-cl.exe'))
        if (-not $alreadySynced) {
            Invoke-Checked (Join-Path $depot 'bootstrap\win_tools.bat') @()
            Push-Location $deps
            try {
                Invoke-Checked (Join-Path $depot 'gclient.bat') @('sync', '--no-history', '--nohooks', '--revision', "angle@$($record.commit)", '-j4')
            } finally { Pop-Location }
            $record.commit | Set-Content $syncStamp -Encoding utf8NoBOM
        }
        foreach ($relative in $record.patches) {
            $patch = Join-Path $repo $relative
            & git -C (Join-Path $angle 'build') apply --reverse --check --ignore-space-change $patch 2> $null
            if ($LASTEXITCODE -ne 0) {
                Invoke-Checked 'git' @('-C', (Join-Path $angle 'build'), 'apply', '--check', '--ignore-space-change', $patch)
                Invoke-Checked 'git' @('-C', (Join-Path $angle 'build'), 'apply', '--ignore-space-change', $patch)
            }
        }
        $vs = Find-VisualStudio $Arch
        $sdk = (Get-ItemPropertyValue 'HKLM:\SOFTWARE\Microsoft\Windows Kits\Installed Roots' 'KitsRoot10').TrimEnd('\')
        $env:GYP_MSVS_OVERRIDE_PATH = $vs.Root
        $env:GYP_MSVS_VERSION = '2026'
        Push-Location $angle
        try {
            # Run only the metadata hook needed by these DLL targets; no Rust/test/remote toolchain setup.
            Invoke-Checked (Join-Path $depot 'python3.bat') @('build/util/lastchange.py', '-o', 'build/util/LASTCHANGE')
        } finally { Pop-Location }
        # Fetch the exact public hook object directly: gsutil's own archive exceeds MAX_PATH here.
        $rc = Join-Path $angle 'build\toolchain\win\rc\win\rc.exe'
        $rcHash = (Get-Content "$rc.sha1" -Raw).Trim()
        if (-not (Test-Path $rc) -or (Get-FileHash $rc -Algorithm SHA1).Hash.ToLower() -ne $rcHash) {
            Invoke-WebRequest "https://storage.googleapis.com/chromium-browser-clang/rc/$rcHash" -OutFile "$rc.download"
            if ((Get-FileHash "$rc.download" -Algorithm SHA1).Hash.ToLower() -ne $rcHash) { throw 'ANGLE resource compiler hook hash mismatch' }
            Move-Item "$rc.download" $rc -Force
        }
        if ((Get-FileHash $rc -Algorithm SHA256).Hash.ToLower() -ne $record.resourceCompilerSha256) {
            throw 'ANGLE resource compiler SHA-256 mismatch'
        }
        $compiler = Join-Path $angle 'third_party\llvm-build\Release+Asserts\bin\clang-cl.exe'
        Invoke-Checked $compiler @('--version')
        $native = Join-Path $angle "out\Windows$Arch"
        New-Item -ItemType Directory -Force $native | Out-Null
        $gnArgs = $argsText + "`n" +
            "visual_studio_path = `"$($vs.Root.Replace('\', '/'))`"`nvisual_studio_version = `"2026`"`n" +
            "windows_sdk_path = `"$($sdk.Replace('\', '/'))`"`nwindows_sdk_version = `"$($lock.host.windowsSdk.version)`"`n" +
            "wdk_path = `"$($sdk.Replace('\', '/'))`"`n"
        $gnArgs | Set-Content (Join-Path $native 'args.gn') -Encoding utf8NoBOM
        $jobs = [Math]::Max(2, [Math]::Min(8, [Environment]::ProcessorCount))
        Push-Location $angle
        try {
            Invoke-InDevShell $vs @((Join-Path $angle 'buildtools\win\gn.exe'), 'gen', $native, '--fail-on-unused-args')
            Invoke-InDevShell $vs @((Join-Path $vs.NinjaDir 'ninja.exe'), '-C', $native, "-j$jobs", 'libEGL', 'libGLESv2')
        } finally { Pop-Location }
        $dest = Join-Path $out 'bin\angle'
        New-Item -ItemType Directory -Force $dest | Out-Null
        $hashes = [ordered]@{}
        foreach ($name in 'libEGL.dll', 'libGLESv2.dll') {
            $dll = Join-Path $native $name
            if ((Get-PeMachine $dll) -ne $Arch) { throw "$name is not $Arch; not staging it" }
            Copy-Item $dll (Join-Path $dest $name) -Force
            $hashes[$name] = (Get-FileHash $dll -Algorithm SHA256).Hash.ToLower()
        }
        $d3dc = Join-Path $native 'd3dcompiler_47.dll'
        if (-not (Test-Path $d3dc)) { $d3dc = Join-Path $sdk "Redist\D3D\$Arch\d3dcompiler_47.dll" }
        if (-not (Test-Path $d3dc)) { $d3dc = Join-Path $sdk "bin\$($lock.host.windowsSdk.version)\$Arch\d3dcompiler_47.dll" }
        if (-not (Test-Path $d3dc) -or (Get-PeMachine $d3dc) -ne $Arch) { throw "$Arch d3dcompiler_47.dll not found in ANGLE output or Windows SDK" }
        Copy-Item $d3dc (Join-Path $dest 'd3dcompiler_47.dll') -Force
        $hashes['d3dcompiler_47.dll'] = (Get-FileHash (Join-Path $dest 'd3dcompiler_47.dll') -Algorithm SHA256).Hash.ToLower()
        $patches = @($record.patches | ForEach-Object {
            [ordered]@{ path = $_; sha256 = (Get-FileHash (Join-Path $repo $_) -Algorithm SHA256).Hash.ToLower() }
        })
        [ordered]@{ commit = $record.commit; depotToolsCommit = $record.depotToolsCommit; patches = $patches
            compiler = $record.compiler; resourceCompilerSha256 = $record.resourceCompilerSha256
            args = $argsText
            argsSha256 = $argsHash
            windowsSdk = $lock.host.windowsSdk.version; sha256 = $hashes } |
            ConvertTo-Json -Depth 5 | Set-Content (Join-Path $dest 'angle.json') -Encoding utf8NoBOM
        Write-Step "ANGLE DLLs staged as $Arch; rendering requires host probes"
    } finally {
        foreach ($name in $savedEnv.Keys) {
            [Environment]::SetEnvironmentVariable($name, $savedEnv[$name], 'Process')
        }
    }
}

<# Ensures pinned ANGLE headers exist for Host/AngleProbe builds, falling back to GitHub google/angle when googlesource times out. #>
function Ensure-AngleHeaders {
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $commit = $lock.host.angle.commit
    $angleDir = Join-Path $out 'deps\angle'
    $header = Join-Path $angleDir 'include\EGL\eglext_angle.h'
    if (Test-Path $header) { return }
    Write-Step "Fetching pinned ANGLE headers ($commit)"
    New-Item -ItemType Directory -Force $angleDir | Out-Null
    if (-not (Test-Path (Join-Path $angleDir '.git'))) {
        Invoke-Checked 'git' @('-C', $angleDir, 'init', '-q')
    }
    & git -C $angleDir -c http.connectTimeout=8 fetch --depth 1 $lock.host.angle.source $commit 2>$null
    if ($LASTEXITCODE -ne 0) {
        Write-Step 'chromium.googlesource.com timed out; fetching pinned ANGLE commit via GitHub google/angle'
        Invoke-Checked 'git' @('-C', $angleDir, 'fetch', '--depth', '1', 'https://github.com/google/angle', $commit)
    }
    Invoke-Checked 'git' @('-C', $angleDir, 'checkout', '-q', '--detach', 'FETCH_HEAD')
    if (-not (Test-Path $header)) { throw "Pinned ANGLE checkout missing $header" }
}

<# Builds winapk.exe, native-probe.exe and the Java probe into $out\bin (all targets, or only $Target). #>
function Build-Host([string]$Target = '') {
    Ensure-AngleHeaders
    $vs = Find-VisualStudio $Arch
    $jdk = Find-Jdk $Arch
    $native = Join-Path $out "native\$Configuration"
    $bin = if ($Configuration -eq 'Release') { Join-Path $native 'bin' } else { Join-Path $out 'bin' }
    New-Item -ItemType Directory -Force $bin, $native | Out-Null

    Write-Step 'Compiling the Java probe (winapk-probe.jar)'
    $probeSrc = Join-Path $rt 'platform\windows\java'
    $probeClasses = Join-Path $out 'probe-classes'
    Reset-Dir $probeClasses
    $files = Get-ChildItem $probeSrc -Recurse -Filter *.java | ForEach-Object FullName
    Invoke-Checked (Join-Path $jdk 'bin\javac.exe') (@('-d', $probeClasses, '--release', '21', '-encoding', 'UTF-8') + $files)
    Invoke-Checked (Join-Path $jdk 'bin\jar.exe') @('--create', '--file', (Join-Path $bin 'winapk-probe.jar'), '-C', $probeClasses, '.')

    Write-Step "Configuring the native host ($Configuration, $Arch, clang-cl)"
    $cmake = Join-Path $vs.CMakeDir 'cmake.exe'
    $toolchain = Join-Path $vs.Root 'VC\vcpkg\scripts\buildsystems\vcpkg.cmake'
    if (-not (Test-Path $toolchain) -and $env:VCPKG_INSTALLATION_ROOT) {
        $toolchain = Join-Path $env:VCPKG_INSTALLATION_ROOT 'scripts\buildsystems\vcpkg.cmake'
    }
    $env:VCPKG_ROOT = $null
    Invoke-InDevShell $vs @(
        $cmake, '-S', $rt, '-B', $native, '-G', 'Ninja',
        "-DCMAKE_MAKE_PROGRAM=$(Join-Path $vs.NinjaDir 'ninja.exe')",
        "-DCMAKE_BUILD_TYPE=$Configuration",
        '-DCMAKE_C_COMPILER=clang-cl', '-DCMAKE_CXX_COMPILER=clang-cl',
        "-DCMAKE_TOOLCHAIN_FILE=$toolchain",
        "-DVCPKG_MANIFEST_DIR=$(Join-Path $rt 'platform\windows')",
        "-DVCPKG_INSTALLED_DIR=$(Join-Path $out 'vcpkg_installed')",
        "-DVCPKG_TARGET_TRIPLET=$Arch-windows",
        "-DWINAPK_HOST_ARCH=$Arch",
        "-DWINAPK_ANGLE_HEADERS=$(Join-Path $out 'deps\angle\include')",
        "-DJAVA_HOME=$jdk",
        "-DWINAPK_BIN_DIR=$bin"
    )
    Write-Step "Building $(if ($Target) { "$Target.exe" } else { "$Arch host targets" })"
    Invoke-InDevShell $vs (@($cmake, '--build', $native) + $(if ($Target) { @('--target', $Target) } else { @() }))
    $angleStaged = Join-Path $out 'bin\angle'
    if ($Configuration -eq 'Release' -and (Test-Path (Join-Path $angleStaged 'libEGL.dll'))) {
        $relAngle = Join-Path $bin 'angle'
        New-Item -ItemType Directory -Force $relAngle | Out-Null
        foreach ($af in Get-ChildItem $angleStaged -File) {
            Copy-Item -LiteralPath $af.FullName -Destination (Join-Path $relAngle $af.Name) -Force
        }
    }
    $guestStaged = Join-Path $out 'bin\guest'
    if ($Configuration -eq 'Release' -and (Test-Path (Join-Path $guestStaged 'libwinapk-bionic.so'))) {
        $relGuest = Join-Path $bin 'guest'
        New-Item -ItemType Directory -Force $relGuest | Out-Null
        foreach ($gf in Get-ChildItem $guestStaged -File) {
            Copy-Item -LiteralPath $gf.FullName -Destination (Join-Path $relGuest $gf.Name) -Force
        }
    }
    $skiaStaged = Join-Path $out 'bin\skia'
    if ($Configuration -eq 'Release' -and (Test-Path (Join-Path $skiaStaged "skiko-windows-$Arch.dll"))) {
        $relSkia = Join-Path $bin 'skia'
        New-Item -ItemType Directory -Force $relSkia | Out-Null
        foreach ($sf in Get-ChildItem $skiaStaged -File) {
            Copy-Item -LiteralPath $sf.FullName -Destination (Join-Path $relSkia $sf.Name) -Force
        }
    }
    $artStaged = Join-Path $out 'bin\art'
    if ($Configuration -eq 'Release' -and (Test-Path (Join-Path $artStaged 'libart-link-probe.dll'))) {
        $relArt = Join-Path $bin 'art'
        if (Test-Path -LiteralPath $relArt) { Remove-Item -LiteralPath $relArt -Recurse -Force }
        Copy-Item -LiteralPath $artStaged -Destination $relArt -Recurse -Force
    }
    foreach ($f in Get-ChildItem $bin -Include *.exe, *.dll -Recurse) {
        $m = Get-PeMachine $f.FullName
        if ($m -ne $Arch) { throw "$($f.Name) is $m, not $Arch" }
        Write-Step "$($f.Name): $m"
    }
    if ($Target -eq 'angle-probe') {
        $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
        $source = 'macapk/runtime/platform/windows/src/angle_probe.cpp'
        [ordered]@{
            fixture = 'T10.host'; source = $source
            sourceSha256 = (Get-FileHash (Join-Path $repo $source) -Algorithm SHA256).Hash.ToLower()
            compiler = $lock.host.'clang-cl'.version; configuration = $Configuration
            cmake = "macapk/runtime/platform/windows/windows.cmake; angle-probe target, C++20, $Arch"
            sha256 = (Get-FileHash (Join-Path $bin 'angle-probe.exe') -Algorithm SHA256).Hash.ToLower()
            expected = 'vulkan/d3d11: exit 0, four RGBA 64/128/191/255 reads (tolerance 1), resize and teardown; unavailable Vulkan: exit 2, no fallback'
        } | ConvertTo-Json | Set-Content (Join-Path $bin 'angle-probe.json') -Encoding utf8NoBOM
    }
}

<# Stages the locked Skiko/Skia Direct3D 12 DLL with SHA-256 and target PE verification. #>
function Build-Skia {
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $skia = if ($Arch -eq 'x64') { $lock.x64.skia } else { $lock.host.skia }
    $destDir = Join-Path $out 'bin\skia'
    $dllDest = Join-Path $destDir "skiko-windows-$Arch.dll"
    $cacheDir = Join-Path $out 'deps\skia'
    New-Item -ItemType Directory -Force $destDir, $cacheDir | Out-Null
    $jarPath = Join-Path $cacheDir "skiko-awt-runtime-windows-$Arch-$($skia.version).jar"
    if (-not (Test-Path $jarPath) -or (Get-FileHash $jarPath -Algorithm SHA256).Hash.ToLower() -ne $skia.sha256) {
        Write-Step "Fetching locked Skiko Windows $Arch $($skia.version)"
        Invoke-WebRequest -Uri $skia.url -OutFile "$jarPath.tmp" -TimeoutSec 60
        $got = (Get-FileHash "$jarPath.tmp" -Algorithm SHA256).Hash.ToLower()
        if ($got -ne $skia.sha256) {
            Remove-Item "$jarPath.tmp" -Force -ErrorAction SilentlyContinue
            throw "Skiko JAR SHA-256 mismatch: expected $($skia.sha256), got $got"
        }
        Move-Item "$jarPath.tmp" $jarPath -Force
    }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [IO.Compression.ZipFile]::OpenRead($jarPath)
    try {
        foreach ($entry in $zip.Entries) {
            if ($entry.FullName -in @("skiko-windows-$Arch.dll", 'icudtl.dat')) {
                [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $destDir $entry.FullName), $true)
            }
        }
    } finally { $zip.Dispose() }
    if ((Get-PeMachine $dllDest) -ne $Arch) {
        Remove-Item $dllDest -Force -ErrorAction SilentlyContinue
        throw "$dllDest is not a $Arch PE"
    }
    Write-Step "skiko-windows-$Arch.dll ($($skia.version)): $Arch staged at $destDir"
}

<# Computes a deterministic SHA-256 over all native ART build inputs, lock entries and compiler metadata. #>
function Get-ArtSourceHash($Lock) {
    $artSrc = Join-Path $repo 'tests\windows-arm64\art'
    $buildScripts = @('CMakeLists.txt', 'build_release.ps1', 'check_runtime_headers.ps1', 'link_runtime_probe.ps1', 'start_linked_e0.ps1', 'run_art_e0.ps1')
    $buildExts = @('.h', '.c', '.cc', '.cpp', '.S', '.cmake', '.def', '.inc', '.patch', '.json')
    $files = @(Get-ChildItem -LiteralPath $artSrc -File -Recurse | Where-Object {
        ($_.Extension -in $buildExts) -or ($_.Name -in $buildScripts)
    } | Sort-Object FullName)
    $sb = [Text.StringBuilder]::new()
    $lockChunk = ([ordered]@{
        art        = $Lock.host.art
        target     = $Arch
        boot       = if ($Arch -eq 'x64') { $Lock.x64.art } else { $Lock.host.art.sdk33Sha256 }
        clangCl    = $Lock.host.'clang-cl'
        msvc       = $Lock.host.msvc
        windowsSdk = $Lock.host.windowsSdk
    } | ConvertTo-Json -Depth 10 -Compress)
    [void]$sb.AppendLine("LOCK=$lockChunk")
    foreach ($f in $files) {
        $rel = [IO.Path]::GetRelativePath($artSrc, $f.FullName).Replace('\', '/')
        $bytes = [IO.File]::ReadAllBytes($f.FullName)
        # Normalize CRLF -> LF so checkouts with different line endings share one cache key.
        $text = [Text.Encoding]::UTF8.GetString($bytes).Replace("`r`n", "`n")
        $h = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($text))).ToLowerInvariant()
        [void]$sb.AppendLine("$rel=$h")
    }
    return [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($sb.ToString()))).ToLowerInvariant()
}

<#
Builds and verifies the bundled Windows ART runtime into build\windows-<arch>\bin\art\.
Inputs come from build-lock.json (host.art) and are fetched/extracted on demand via tools/artprep
into git-ignored build\windows-<arch>\deps\art\ (never committed). Reuses cached native DLLs and
SDK 33 inputs when hashes match, and always rebuilds framework.jar via D8 when Mac.apk's Java JARs change.
#>
function Build-Art {
    $lock = Get-Content (Join-Path $repo 'build-lock.json') -Raw | ConvertFrom-Json
    $artLock = $lock.host.art
    $boot = if ($Arch -eq 'x64') { $lock.x64.art } else { $artLock }
    $jdk = Find-Jdk $Arch
    $sdk = Find-AndroidSdk
    $d8 = Join-Path $sdk.BuildTools 'lib\d8.jar'
    if (-not (Test-Path -LiteralPath $d8)) { throw "Missing d8.jar at $d8" }

    $fwJar = Join-Path $out 'lib\android-framework.jar'
    $loaderJar = Join-Path $out 'lib\macapk-loader.jar'
    if (-not (Test-Path -LiteralPath $fwJar) -or -not (Test-Path -LiteralPath $loaderJar)) {
        throw 'Missing android-framework.jar or macapk-loader.jar: run build.ps1 -Component Java first'
    }

    $artDeps = Join-Path $out 'deps\art'
    $inputsDir = Join-Path $artDeps 'inputs'
    $artBinCache = Join-Path $artDeps 'art-bin'
    $dllNames = @('libart-link-probe.dll', 'libicu_jni.dll', 'libjavacore.dll', 'libopenjdk.dll', 'libjavacrypto.dll')
    $sdk33LockPath = Join-Path $repo $artLock.sdk33Lock
    $sdk33Lock = Get-Content -LiteralPath $sdk33LockPath -Raw | ConvertFrom-Json -AsHashtable
    $sourceHash = Get-ArtSourceHash $lock

    # 1. Ensure verified SDK 33 APEX boot JARs and ICU/tzdata inputs (pure Go, zero WSL/debugfs).
    $sdkArgs = @(
        'run', './tools/artprep', 'sdk33',
        '-url', $boot.sdk33Url,
        '-zip-sha256', $boot.sdk33Sha256,
        '-zip-cache', (Join-Path $artDeps "downloads\$([IO.Path]::GetFileName($boot.sdk33Url))"),
        '-lock', $sdk33LockPath,
        '-out', $inputsDir
    )
    $legacyZip = Join-Path $repo 'build\art-study\android-33-default-arm64-r02.zip'
    if ($Arch -eq 'arm64' -and (Test-Path -LiteralPath $legacyZip)) { $sdkArgs += @('-extra-zip', $legacyZip) }
    if ($env:GITHUB_ACTIONS) { $sdkArgs += '-delete-zip' }
    Push-Location $repo
    try { Invoke-Checked 'go' $sdkArgs } finally { Pop-Location }

    # 2. Ensure compiled Release ART native DLLs (reused when sourceHash + PE hashes match).
    $nativeMetaPath = Join-Path $artBinCache 'art-native.json'
    $nativeReady = $false
    $dllHashes = [ordered]@{}
    if (Test-Path -LiteralPath $nativeMetaPath) {
        try {
            $meta = Get-Content -LiteralPath $nativeMetaPath -Raw | ConvertFrom-Json
            $ok = ($meta.sourceHash -eq $sourceHash)
            if ($ok) {
                foreach ($dll in $dllNames) {
                    $p = Join-Path $artBinCache $dll
                    if (-not (Test-Path -LiteralPath $p) -or (Get-PeMachine $p) -ne $Arch -or
                        (Get-FileHash -LiteralPath $p -Algorithm SHA256).Hash.ToLowerInvariant() -ne $meta.sha256.$dll) {
                        $ok = $false; break
                    }
                    $dllHashes[$dll] = $meta.sha256.$dll
                }
            }
            $nativeReady = $ok
        } catch {
            $nativeReady = $false
        }
    }

    if ($nativeReady) {
        Write-Step "ART native DLLs already built and verified: $artBinCache"
    } else {
        Write-Step "Preparing patched Android 13 r84 AOSP tree for Windows $Arch ART"
        $upstreamOut = Join-Path $artDeps 'art-darwin'
        $aospOut = Join-Path $artDeps 'aosp'
        $aospArgs = @(
            'run', './tools/artprep', 'aosp',
            '-upstream-commit', $artLock.upstreamCommit,
            '-upstream-url', $artLock.upstreamUrl,
            '-upstream-out', $upstreamOut,
            '-archives', (Join-Path $artDeps 'archives'),
            '-tree-lock', (Join-Path $repo $artLock.aospTreeLock),
            '-win-patch', (Join-Path $repo $artLock.windowsPatch),
            '-out', $aospOut
        )
        $legacyArchives = Join-Path $repo 'build\art-study\aosp-archives'
        if (Test-Path -LiteralPath $legacyArchives) { $aospArgs += @('-extra-archives', $legacyArchives) }
        Push-Location $repo
        try { Invoke-Checked 'go' $aospArgs } finally { Pop-Location }

        $vs = Find-VisualStudio $Arch
        $artBuildOut = Join-Path $artDeps 'build-release'
        if (Test-Path -LiteralPath $artBuildOut) { Remove-Item -LiteralPath $artBuildOut -Recurse -Force }
        $jobs = [Math]::Max(2, [Math]::Min(12, [Environment]::ProcessorCount))
        Write-Step "Building Release $Arch ART DLLs, 23 host CTests and E0 moving-GC probe (-Jobs $jobs)"
        $savedPath = $env:PATH
        try {
            $env:PATH = "$($vs.CMakeDir);$($vs.NinjaDir);$savedPath"
            Invoke-InDevShell $vs @(
                'pwsh', '-NoProfile', '-File', (Join-Path $repo 'tests\windows-arm64\art\build_release.ps1'),
                '-Arch', $Arch,
                '-AospRoot', $aospOut,
                '-UpstreamRoot', $upstreamOut,
                '-RuntimeInputs', $inputsDir,
                '-JdkRoot', $jdk,
                '-D8', $d8,
                '-Output', $artBuildOut,
                '-Jobs', "$jobs"
            )
        } finally {
            $env:PATH = $savedPath
        }

        $readobj = Join-Path (Split-Path (Find-AndroidNdk)) 'llvm-readobj.exe'
        New-Item -ItemType Directory -Force $artBinCache | Out-Null
        $dllHashes = [ordered]@{}
        foreach ($dll in $dllNames) {
            $srcDll = Join-Path $artBuildOut "bin\$dll"
            if (-not (Test-Path -LiteralPath $srcDll)) { throw "Missing compiled ART DLL: $srcDll" }
            if ((Get-PeMachine $srcDll) -ne $Arch) { throw "ART DLL is not $Arch PE: $dll" }
            $imports = & $readobj --coff-imports $srcDll
            if ($LASTEXITCODE -or $imports -match '(?i)Name: (?:ucrtbased|(?:msvcp|vcruntime)\d+(?:_\d+)?d)\.dll') {
                throw "Debug CRT import detected in ART DLL: $dll"
            }
            $dstDll = Join-Path $artBinCache $dll
            Copy-Item -LiteralPath $srcDll -Destination $dstDll -Force
            $dllHashes[$dll] = (Get-FileHash -LiteralPath $dstDll -Algorithm SHA256).Hash.ToLowerInvariant()
        }
        [ordered]@{
            schemaVersion  = 1
            aospBase       = $artLock.aospBase
            upstreamCommit = $artLock.upstreamCommit
            compiler       = $lock.host.'clang-cl'.version
            windowsSdk     = $lock.host.windowsSdk.version
            sourceHash     = $sourceHash
            sha256         = $dllHashes
        } | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $nativeMetaPath -Encoding utf8NoBOM

        if ($env:GITHUB_ACTIONS) {
            foreach ($tmpDir in $artBuildOut, $aospOut, (Join-Path $artDeps 'archives')) {
                if (Test-Path -LiteralPath $tmpDir) { Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue }
            }
        }
        Write-Step "Built and verified 5 $Arch Release ART DLLs: $artBinCache"
    }

    # 3. Assemble bin\art\ (rebuilding framework.jar via D8 whenever Java JARs change).
    $fwJarSha = (Get-FileHash -LiteralPath $fwJar -Algorithm SHA256).Hash.ToLowerInvariant()
    $loaderJarSha = (Get-FileHash -LiteralPath $loaderJar -Algorithm SHA256).Hash.ToLowerInvariant()
    $sdk33LockSha = (Get-FileHash -LiteralPath $sdk33LockPath -Algorithm SHA256).Hash.ToLowerInvariant()
    $fwInputsHash = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData(
        [Text.Encoding]::UTF8.GetBytes("$fwJarSha|$loaderJarSha|$sdk33LockSha"))).ToLowerInvariant()

    $dest = Join-Path $out 'bin\art'
    $destMetaPath = Join-Path $dest 'art.json'
    $stagedOk = $false
    if (Test-Path -LiteralPath $destMetaPath) {
        try {
            $sm = Get-Content -LiteralPath $destMetaPath -Raw | ConvertFrom-Json
            $ok = ($sm.sourceHash -eq $sourceHash) -and ($sm.frameworkInputsHash -eq $fwInputsHash) -and
                  (Test-Path -LiteralPath (Join-Path $dest 'framework.jar')) -and
                  ((Get-FileHash -LiteralPath (Join-Path $dest 'framework.jar') -Algorithm SHA256).Hash.ToLowerInvariant() -eq $sm.frameworkJarSha256)
            if ($ok) {
                foreach ($dll in $dllNames) {
                    $p = Join-Path $dest $dll
                    if (-not (Test-Path -LiteralPath $p) -or (Get-FileHash -LiteralPath $p -Algorithm SHA256).Hash.ToLowerInvariant() -ne $dllHashes[$dll]) {
                        $ok = $false; break
                    }
                }
            }
            if ($ok) {
                foreach ($name in $sdk33Lock.Keys) {
                    $p = Join-Path $dest "inputs\$name"
                    if (-not (Test-Path -LiteralPath $p) -or (Get-FileHash -LiteralPath $p -Algorithm SHA256).Hash.ToLowerInvariant() -ne $sdk33Lock[$name].sha256) {
                        $ok = $false; break
                    }
                }
            }
            $stagedOk = $ok
        } catch {
            $stagedOk = $false
        }
    }
    if ($stagedOk) {
        Write-Step "ART runtime already staged and verified: $dest"
        return
    }

    $binRoot = Join-Path $out 'bin'
    New-Item -ItemType Directory -Force $binRoot | Out-Null
    $temp = Join-Path $binRoot ('.art-stage-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force $temp | Out-Null
    try {
        foreach ($dll in $dllNames) {
            Copy-Item -LiteralPath (Join-Path $artBinCache $dll) -Destination (Join-Path $temp $dll) -Force
        }
        $bootLibArgs = [System.Collections.Generic.List[string]]::new()
        foreach ($name in ($sdk33Lock.Keys | Sort-Object)) {
            $srcInput = Join-Path $inputsDir $name
            $dstInput = Join-Path $temp "inputs\$name"
            New-Item -ItemType Directory -Force (Split-Path -Parent $dstInput) | Out-Null
            Copy-Item -LiteralPath $srcInput -Destination $dstInput -Force
            if ((Get-FileHash -LiteralPath $dstInput -Algorithm SHA256).Hash.ToLowerInvariant() -ne $sdk33Lock[$name].sha256) {
                throw "SDK 33 ART input hash mismatch: $name"
            }
            if ($name.EndsWith('.jar')) {
                $bootLibArgs.Add('--lib')
                $bootLibArgs.Add($dstInput)
            }
        }
        Write-Step 'Converting Mac.apk Framework and loader JARs to ART DEX (framework.jar)'
        $fwDexOut = Join-Path $temp 'framework.jar'
        Invoke-Checked (Join-Path $jdk 'bin\java.exe') (
            @('-Xmx2048m', '-cp', $d8, 'com.android.tools.r8.D8', '--release', '--min-api', '33') +
            @($bootLibArgs) +
            @('--output', $fwDexOut, $fwJar, $loaderJar)
        )
        $fwDexSha = (Get-FileHash -LiteralPath $fwDexOut -Algorithm SHA256).Hash.ToLowerInvariant()
        [ordered]@{
            schemaVersion       = 1
            aospBase            = $artLock.aospBase
            upstreamCommit      = $artLock.upstreamCommit
            sourceHash          = $sourceHash
            frameworkInputsHash = $fwInputsHash
            frameworkJarSha256  = $fwDexSha
            sdk33LockSha256     = $sdk33LockSha
            dllSha256           = $dllHashes
        } | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $temp 'art.json') -Encoding utf8NoBOM

        if (Test-Path -LiteralPath $dest) { Remove-Item -LiteralPath $dest -Recurse -Force }
        Rename-Item -LiteralPath $temp -NewName 'art'
        Write-Step "ART runtime staged at $dest (5 $Arch DLLs, framework.jar, 13 verified SDK 33 inputs)"
    } finally {
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue }
    }
}

switch ($Component) {
    'Java' { Build-Java }
    'FrameworkRes' { Build-FrameworkRes }
    'Fixtures' { Build-Fixtures }
    'ElfFixtures' { Build-ElfFixtures }
    'Host' { Build-Host }
    'NativeProbe' { Build-Host 'native-probe'; Build-GuestBionic; Build-ElfFixtures }
    'JniProbe' { Build-Host 'jni-probe'; Build-GuestBionic; Build-GuestJni; Build-ElfFixtures }
    'Angle' { Build-Angle }
    'AngleProbe' { Build-Host 'angle-probe' }
    'Skia' { Build-Skia }
    'Art' { Build-Art }
    'All' { Build-Java; Build-FrameworkRes; Build-Fixtures; Build-Angle; Build-Skia; Build-Art; Build-Host; Build-GuestBionic; Build-GuestJni; Build-ElfFixtures }
}
