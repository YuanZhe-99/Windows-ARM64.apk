param(
    [ValidateSet('arm64','x64')][string] $Arch = 'arm64',
    [string] $ReplacementRoot,
    [string] $CompileRoot = 'runtime-compile-native-05',
    [string] $SelectedSources = 'runtime-windows-source-list.json',
    [string] $HostBuild = 'host-icu',
    [string] $ExportDefinitions,
    [string] $E0Object,
    [string] $CoffRoot = 'art-coff',
    [string] $RuntimeInputs = 'sdk33-runtime-01',
    [string] $Dex = 'e0-public-01/classes.dex',
    [Parameter(Mandatory)][string] $LinkOutput,
    [Parameter(Mandatory)][string] $RunOutput
)

$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    $objects = @("$HostBuild/art_switch_windows.obj")
    if ($Arch -eq 'x64') { $objects += "$CoffRoot/strings.obj" }
    else { $objects += @("$CoffRoot/memcmp16_arm64.obj", "$CoffRoot/art_quick_indexof.obj") }
    $compiled = @(Get-Content (Join-Path $CompileRoot 'compile.json') -Raw | ConvertFrom-Json |
        Where-Object exit -eq 0 | ForEach-Object source)
    $optionalObjects = [ordered]@{
        'interpreter/mterp/nterp_stub.cc' = 'nterp_stub.obj'
        'oat_file.cc' = 'oat_file.obj'
        'hprof/hprof.cc' = 'hprof.obj'
        'vdex_file.cc' = 'vdex_file.obj'
    }
    foreach ($source in $optionalObjects.Keys) {
        if ($source -notin $compiled) { $objects += Join-Path $HostBuild $optionalObjects[$source] }
    }
    $libraries = @("$HostBuild/art_boot_loader.lib", "$HostBuild/art_runtime_support.lib")
    if ($ExportDefinitions) { $objects += "$HostBuild/openjdk_vm.obj" }
    if ($E0Object) { $objects += $E0Object }
    & ./link_runtime_probe.ps1 -Arch $Arch -CompileRoot $CompileRoot -ReplacementRoot $ReplacementRoot `
        -HostBuild $HostBuild -Output $LinkOutput -SelectedSources $SelectedSources `
        -SupportLibraries $libraries -AdditionalObjects $objects -ExportDefinitions $ExportDefinitions -E0Object $E0Object `
        -RequireComplete:(!$ReplacementRoot)
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    if ($E0Object) {
        $symbols = @(llvm-nm --defined-only --extern-only $E0Object | ForEach-Object {
            if ($_ -match '\bT (Java_E0Probe_[A-Za-z0-9_]+)$') { $Matches[1] }
        })
        if ($LASTEXITCODE -ne 0 -or $symbols.Count -ne 8) { throw 'Incomplete E0 JNI symbol list' }
        $dll = Join-Path $LinkOutput 'libe0probe.dll'
        $exports = $symbols | ForEach-Object { "/EXPORT:$_=libart-link-probe.$_" }
        $forwarder = Join-Path $LinkOutput 'e0_forwarder.obj'
        & clang-cl /nologo /c /MD "/Fo$forwarder" e0_forwarder.c
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        & lld-link /DLL /NOENTRY "/MACHINE:$Arch" "/OUT:$dll" @exports $forwarder
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
    Copy-Item "$HostBuild/libicu_jni.dll" $LinkOutput
    foreach ($name in 'libjavacore.dll', 'libopenjdk.dll', 'libe0probe.dll', 'libjavacrypto.dll') {
        $path = Join-Path $HostBuild $name
        if ((!$E0Object -or $name -ne 'libe0probe.dll') -and (Test-Path -LiteralPath $path -PathType Leaf)) {
            Copy-Item -LiteralPath $path $LinkOutput
        }
    }
    & ./run_art_e0.ps1 -Probe "$HostBuild/art_vm_probe.exe" -ArtDll (Join-Path $LinkOutput 'libart-link-probe.dll') `
        -Arch $Arch -RuntimeInputs $RuntimeInputs -Dex $Dex -Output $RunOutput
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
