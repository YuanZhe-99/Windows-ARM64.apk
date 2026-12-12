<# Exercises the interpreter independently of APK CLI admission. Emulation is diagnostic only. #>
param([switch]$EmulatedSmoke, [string]$Arm64Jdk = $env:JAVA_HOME)
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/common.ps1"
$os = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
if ($EmulatedSmoke) {
    if ($os -ne 'Arm64') { throw 'Emulated smoke requires Windows ARM64' }
    Write-Step 'Windows x64 emulation: native AMD64 acceptance NOT_RUN'
} elseif ($os -ne 'X64' -or [Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture.ToString() -ne 'X64') {
    throw 'Native x64 PowerShell required; on ARM64 use -EmulatedSmoke'
}
$repo = Get-RepoRoot
$out = Join-Path $repo 'build/windows-x64'
$art = "$out/deps/art"
$build = "$art/build-release"
$bin = "$out/bin"
$recipe = "$repo/tests/windows-arm64/art"
$sdk = Find-AndroidSdk
$root = "$out/test-data/art-$([guid]::NewGuid().ToString('N'))"
New-Item -ItemType Directory $root | Out-Null
$base = @{
    Arch = 'x64'; JdkRoot = Find-Jdk x64; D8 = "$($sdk.BuildTools)/lib/d8.jar"
    RuntimeInputs = "$art/inputs"; Probe = "$build/host/art_vm_probe.exe"
    ArtDll = "$bin/art/libart-link-probe.dll"
}
$framework = "$out/lib/android-framework.jar"
$loader = "$out/lib/macapk-loader.jar"
$bridge = "$bin/winapk-bridge.dll"
$resource = "$bin/tools/framework-res.apk"
$skiko = "$bin/skia/skiko-windows-x64.dll"
foreach ($file in $base.Probe,$base.ArtDll,$bridge,$skiko,"$build/host/dex_jni_semantics.dll") {
    if ((Get-PeMachine $file) -ne 'x64') { throw "Wrong machine: $file" }
}
# The DEX translator is architecture-independent. Use the native CLI for conversion
# on ARM64, then compare the resulting JAR on AMD64 HotSpot with AMD64 ART.
$translator = if ($EmulatedSmoke) { "$repo/build/windows-arm64/bin/winapk.exe" } else { "$bin/winapk.exe" }
$dex = $base.Clone()
if ($EmulatedSmoke) {
    $dex.JdkRoot = (Resolve-Path -LiteralPath $Arm64Jdk).Path
    if ((Get-PeMachine "$($dex.JdkRoot)/bin/server/jvm.dll") -ne 'arm64') { throw 'Provide -Arm64Jdk for DEX conversion' }
    $dex.JvmRoot = $base.JdkRoot
}
& "$recipe/test_backends.ps1" @dex -Winapk $translator -AndroidJar $sdk.AndroidJar `
    -JniDll "$build/host/dex_jni_semantics.dll" -Output "$root/paired"
if ($LASTEXITCODE) { throw "Paired DEX failed: $root" }
& "$recipe/test_apk_framework.ps1" @base -FrameworkJar $framework -LoaderJar $loader `
    -Apk "$repo/tests/fixtures/hello-java.apk" -HostBridge $bridge -FrameworkResourceApk $resource -Output "$root/apk"
if ($LASTEXITCODE) { throw "APK Framework failed: $root" }
$base.AndroidJar = $sdk.AndroidJar
$base.FrameworkDex = "$bin/art/framework.jar"
& "$recipe/test_skia_raster.ps1" @base -FrameworkJar $framework -SkikoDll $skiko -Output "$root/skia"
if ($LASTEXITCODE) { throw "Skia raster failed: $root" }
& "$recipe/test_framework_canvas.ps1" @base -FrameworkJar $framework -Output "$root/canvas"
if ($LASTEXITCODE) { throw "Framework Canvas failed: $root" }
foreach ($mode in 'embed','standalone') {
    & "$recipe/test_win32_frames.ps1" @base -LoaderJar $loader -HostBridge $bridge `
        -ViewApk "$repo/tests/fixtures/hello-art-view.apk" -ApkBootDex "$root/apk/dex/classes.dex" `
        -FrameworkResourceApk $resource -Standalone:($mode -eq 'standalone') -Output "$root/$mode"
    if ($LASTEXITCODE) { throw "ART $mode failed: $root" }
}
Write-Step "ART x64 probes passed; emulated=$EmulatedSmoke; receipts: $root"
