param(
    [ValidateSet('arm64','x64')][string] $Arch = 'arm64',
    [Parameter(Mandatory)][string] $AospRoot,
    [Parameter(Mandatory)][string] $UpstreamRoot,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [Parameter(Mandatory)][string] $JdkRoot,
    [Parameter(Mandatory)][string] $D8,
    [Parameter(Mandatory)][string] $Output,
    [ValidateRange(1,32)][int] $Jobs = 6
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$AospRoot = (Resolve-Path -LiteralPath $AospRoot).ProviderPath
$UpstreamRoot = (Resolve-Path -LiteralPath $UpstreamRoot).ProviderPath
$RuntimeInputs = (Resolve-Path -LiteralPath $RuntimeInputs).ProviderPath
$JdkRoot = (Resolve-Path -LiteralPath $JdkRoot).ProviderPath
$D8 = (Resolve-Path -LiteralPath $D8).ProviderPath
$source = $PSScriptRoot
$generated = Join-Path $source 'generated'
New-Item -ItemType Directory -Path $Output | Out-Null
$outputRoot = (Resolve-Path -LiteralPath $Output).ProviderPath
$hostBuild = Join-Path $outputRoot 'host'
$coff = Join-Path $outputRoot 'coff'
$e0 = Join-Path $outputRoot 'e0'
New-Item -ItemType Directory -Path $coff, "$e0/classes", "$e0/dex" | Out-Null

$e0SourceHashes = @{
    'E0Probe.java' = '76509aee6f65eee9c0e09acafa224af9f2b1fd5522d0b10fcc2dc108c1ff5b75'
    'E0Probe.cc' = '9c09910761d8c82c7fc2de9c9cc701c52f595347063e669a39421518b3bfb423'
}
foreach ($name in $e0SourceHashes.Keys) {
    $text = [IO.File]::ReadAllText("$UpstreamRoot/tests/shared/$name").Replace("`r`n", "`n")
    $hash = [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($text)))
    if ($hash -ine $e0SourceHashes[$name]) { throw "Unexpected art-darwin E0 source: $name" }
}

$actualInputs = Get-Content -LiteralPath "$RuntimeInputs/receipt.json" -Raw | ConvertFrom-Json -AsHashtable
$lockedInputs = Get-Content -LiteralPath "$source/sdk33-runtime.sha256.json" -Raw | ConvertFrom-Json -AsHashtable
if ($actualInputs.Count -ne $lockedInputs.Count) { throw 'Unexpected boot input count' }
$bootJars = foreach ($name in $lockedInputs.Keys) {
    $expected = $lockedInputs[$name].sha256
    $path = Join-Path $RuntimeInputs $name
    if ($actualInputs[$name].sha256 -cne $expected -or (Get-FileHash -LiteralPath $path).Hash -ine $expected) {
        throw "Boot input does not match the lock: $name"
    }
    if ($name.EndsWith('.jar')) { $path }
}
& "$JdkRoot/bin/javac.exe" --release 8 -Xlint:-options -d "$e0/classes" "$UpstreamRoot/tests/shared/E0Probe.java"
$classes = @(Get-ChildItem -LiteralPath "$e0/classes" -Filter '*.class' | Sort-Object Name | ForEach-Object FullName)
$libraries = foreach ($jar in $bootJars) { '--lib'; $jar }
& "$JdkRoot/bin/java.exe" -cp $D8 com.android.tools.r8.D8 --release --min-api 33 @libraries --output "$e0/dex" @classes
$dex = Join-Path $e0 'dex/classes.dex'
if ((Get-FileHash -LiteralPath $dex).Hash -ine 'b1cd2189f5a4c9f67e7b2be8fbb23ad1e314f9641fe23401546ba1ffc46cbd57') {
    throw 'Rebuilt E0 DEX differs from the public fixture lock'
}

$sources = "$source/runtime-release-sources.json"
if ($Arch -eq 'x64') {
    $machine = 'AMD64'
    $dllTarget = 'i386:x86-64'
    $memcmp = "$coff/strings.obj"
    $indexof = ''
    & clang-cl /nologo /std:c++17 /O2 /MD /guard:cf /c "/I$generated" "$source/art_string_x64.cpp" "/Fo$memcmp"
    # Keep the Windows-only JNI lookup definitions, never use Android's GS setup.
    $units = Get-Content $sources -Raw | ConvertFrom-Json
    $sources = "$outputRoot/sources.json"
    $units | Where-Object { $_ -ne 'arch/arm64/thread_arm64.cc' } |
        ForEach-Object { $_.Replace('arch/arm64/context_arm64.cc','arch/x86_64/context_x86_64.cc') } |
        ConvertTo-Json | Set-Content $sources
} else {
    $machine = 'ARM64'
    $dllTarget = 'arm64'
    $memcmp = "$coff/memcmp16_arm64.obj"
    $indexof = "$coff/art_quick_indexof.obj"
    foreach ($leaf in 'memcmp16_arm64', 'art_quick_indexof') {
        & clang --target=aarch64-pc-windows-msvc -c "$generated/$leaf.coff.S" -o "$coff/$leaf.obj"
    }
}
$definition = Join-Path $source 'openjdk_vm.def'
$import = Join-Path $outputRoot 'art-jvm.lib'
& llvm-dlltool -m $dllTarget -d $definition -l $import

& cmake -S $source -B $hostBuild -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_C_COMPILER=clang-cl -DCMAKE_CXX_COMPILER=clang-cl `
    '-DCMAKE_POLICY_VERSION_MINIMUM=3.5' `
    "-DAOSP_ROOT=$AospRoot" "-DJDK_ROOT=$JdkRoot" "-DART_RUNTIME_SOURCES=$AospRoot" "-DART_BOOT_INPUTS=$RuntimeInputs" `
    "-DART_DEX_FIXTURE=$dex" "-DART_DEX_ENUM_SOURCE=$source/generated_dex_enums.cc" "-DART_ICU_ROOT=$AospRoot/external/icu" `
    -DART_ICU_JNI_OBJECTS=ON "-DART_CORE_DEPENDENCIES=$AospRoot/external" "-DART_OPENJDK_VM_IMPORT_LIBRARY=$import" `
    "-DART_ASM_HEADER_DIR=$generated" "-DART_MEMCMP_OBJECT=$memcmp" "-DART_INDEXOF_OBJECT=$indexof"

$compile = @{
    AospRoot = $AospRoot; JdkRoot = $JdkRoot; OverlayRoot = "$hostBuild/overlay"; GeneratedRoot = $generated
    Release = $true
}
& "$source/check_runtime_headers.ps1" @compile -SourceList $sources `
    -ReceiptRoot "$outputRoot/runtime" -Jobs $Jobs
if ($LASTEXITCODE) { exit $LASTEXITCODE }
& cmake --build $hostBuild --parallel $Jobs
$tests = & ctest --test-dir $hostBuild --show-only=json-v1 | ConvertFrom-Json
if ($tests.tests.Count -ne 23) { throw "Expected 23 host tests, found $($tests.tests.Count)" }
& ctest --test-dir $hostBuild --no-tests=error --output-on-failure

$e0Object = Join-Path $e0 'E0Probe.obj'
& "$source/check_runtime_headers.ps1" @compile -ExternalSource "$UpstreamRoot/tests/shared/E0Probe.cc" -EmitObject $e0Object
if ($LASTEXITCODE) { exit $LASTEXITCODE }
& "$source/check_runtime_headers.ps1" @compile -ExternalSource "$AospRoot/art/openjdkjvm/OpenjdkJvm.cc" `
    -AdditionalIncludes @("$AospRoot/art/openjdkjvm", "$AospRoot/libcore/ojluni/src/main/native") -EmitObject "$hostBuild/openjdk_vm.obj"
if ($LASTEXITCODE) { exit $LASTEXITCODE }
& "$source/start_linked_e0.ps1" -Arch $Arch -CompileRoot "$outputRoot/runtime" -SelectedSources $sources `
    -HostBuild $hostBuild -CoffRoot $coff -RuntimeInputs $RuntimeInputs -Dex $dex -ExportDefinitions $definition `
    -E0Object $e0Object -LinkOutput "$outputRoot/bin" -RunOutput "$e0/run"
if ($LASTEXITCODE) { exit $LASTEXITCODE }

$inventory = [ordered]@{}
$e0Modules = @('libart-link-probe.dll', 'libicu_jni.dll', 'libjavacore.dll', 'libopenjdk.dll', 'libe0probe.dll')
foreach ($name in ($e0Modules + 'libjavacrypto.dll')) {
    $dll = Join-Path "$outputRoot/bin" $name
    $headers = & llvm-readobj --file-headers $dll
    if (!($headers -match "\bIMAGE_FILE_MACHINE_$machine\b")) { throw "Expected $machine PE: $name" }
    $inventory[$name] = (Get-FileHash -LiteralPath $dll).Hash.ToLowerInvariant()
}
$receipt = Get-Content -LiteralPath "$e0/run/receipt.json" -Raw | ConvertFrom-Json -AsHashtable
foreach ($name in $e0Modules) {
    if ($inventory[$name] -cne $receipt.loadedRuntimeModules[$name]) {
        throw "Missing or different loaded module: $name"
    }
}
$inventory | ConvertTo-Json | Set-Content -LiteralPath "$outputRoot/$Arch-sha256.json"
