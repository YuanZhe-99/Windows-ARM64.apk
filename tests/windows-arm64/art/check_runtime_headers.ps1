param(
    [Parameter(Mandatory)][string] $AospRoot,
    [Parameter(Mandatory)][string] $JdkRoot,
    [string] $Source = 'runtime.cc',
    [string] $ExternalSource,
    [string] $EmitAssembly,
    [string] $EmitObject,
    [string] $SourceList,
    [string] $ReceiptRoot,
    [string] $OverlayRoot = "$PSScriptRoot/host-build/overlay",
    [string] $GeneratedRoot = "$PSScriptRoot/host-build/generated",
    [string[]] $AdditionalIncludes = @(),
    [ValidateRange(1,32)][int] $Jobs = 1,
    [switch] $Release
)

$ErrorActionPreference = 'Stop'
$options = @('/nologo', '/W0', '/MD', '/guard:cf', '/std:c++17', '/FIoptional', '/FIalgorithm', '/FInumeric',
    '/FIsys/mman.h', '/FIsys/time.h', '/FIart_file_compat.h', '/FIart_build_abi.h', '/DNOMINMAX', '/DWIN32_LEAN_AND_MEAN',
    '/D_CRT_SECURE_NO_WARNINGS', '/DART_HEAP_BASE_RELATIVE', '/DART_STATIC_LIBARTBASE',
    '/DART_DEFAULT_GC_TYPE_IS_SS', '/DUSE_D8_DESUGAR', '/DART_STACK_OVERFLOW_GAP_arm=16384',
    '/DART_STACK_OVERFLOW_GAP_arm64=16384', '/DART_STACK_OVERFLOW_GAP_x86=16384',
    '/DART_STACK_OVERFLOW_GAP_x86_64=16384', '/DART_DEFAULT_COMPACT_DEX_LEVEL=none',
    '/DART_BASE_ADDRESS=0x70000000', '/DART_BASE_ADDRESS_MIN_DELTA=-0x1000000',
    '/DART_BASE_ADDRESS_MAX_DELTA=0x1000000')
if ($env:VSCMD_ARG_TGT_ARCH -eq 'x64') {
    # Emit CMPXCHG16B directly for aligned DexCache pairs rather than libatomic.
    $options += '/clang:-mcx16'
}
$directories = @($PSScriptRoot, "$PSScriptRoot/win_compat", $OverlayRoot, $GeneratedRoot,
    "$AospRoot/art/runtime", "$AospRoot/art/libartbase", "$AospRoot/art/libdexfile",
    "$AospRoot/art/libnativebridge/include", "$AospRoot/art/libnativeloader/include",
    "$AospRoot/art/libartpalette/include", "$AospRoot/art/sigchainlib", "$AospRoot/art", "$AospRoot/art/libelffile",
    "$AospRoot/art/libprofile", "$AospRoot/art/cmdline", "$AospRoot/art/odrefresh/include",
    "$AospRoot/art/tools/cpp-define-generator", "$AospRoot/system/libbase/include",
    "$AospRoot/libnativehelper/include_jni", "$AospRoot/libnativehelper/header_only_include", "$AospRoot/libnativehelper/include",
    "$AospRoot/libnativehelper/include_platform_header_only",
    "$AospRoot/system/logging/liblog/include", "$AospRoot/system/core/libcutils/include",
    "$AospRoot/system/unwinding/libbacktrace/include", "$AospRoot/system/libziparchive/include",
    "$AospRoot/external/googletest/googletest/include", "$AospRoot/external/cpu_features/include",
    "$AospRoot/external/zlib", "$AospRoot/external/lz4/lib",
    "$JdkRoot/include", "$JdkRoot/include/win32") + $AdditionalIncludes
$includes = $directories | ForEach-Object { '/I' + $_ }
if ($Release) { $options += @('/DNDEBUG', '/O2') }
$translationUnit = if ($ExternalSource) { (Resolve-Path -LiteralPath $ExternalSource).ProviderPath } else { "$AospRoot/art/runtime/$Source" }
if ($SourceList) {
    if (!$ReceiptRoot) { throw 'A source list requires a receipt directory.' }
    New-Item -ItemType Directory -Path $ReceiptRoot -ErrorAction Stop | Out-Null
    $sources = @(Get-Content -LiteralPath $SourceList -Raw | ConvertFrom-Json)
    if (!$sources -or ($sources | Where-Object { $_ -notmatch '^[A-Za-z0-9_./-]+\.cc$' -or $_.Contains('..') })) {
        throw 'Runtime source list is empty or contains an invalid path.'
    }
    $result = $sources | ForEach-Object -ThrottleLimit $Jobs -Parallel {
            $name = $_
            $destination = $using:ReceiptRoot
            $root = $using:AospRoot
            $arguments = $using:options
            $headers = $using:includes
            $stem = $name.Replace('/', '_')
            $object = Join-Path $destination "$stem.obj"
            $messages = & clang-cl @arguments @headers /c "/Fo$object" "$root/art/runtime/$name" 2>&1
            $code = $LASTEXITCODE
            $entry = [pscustomobject]@{ source = $name; exit = $code; diagnostics = @($messages | ForEach-Object ToString) }
            $entry | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $destination "$stem.json")
            $entry
        }
    $result | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $ReceiptRoot 'compile.json')
    $result | Group-Object exit | ForEach-Object { Write-Host "exit=$($_.Name) sources=$($_.Count)" }
    if ($result | Where-Object exit -ne 0) { exit 1 }
    exit 0
}
if ($EmitAssembly) {
    & clang-cl @options @includes /clang:-S /clang:-o "/clang:$EmitAssembly" $translationUnit
} elseif ($EmitObject) {
    & clang-cl @options @includes /c "/Fo$EmitObject" $translationUnit
} else {
    & clang-cl @options @includes /Zs $translationUnit
}
exit $LASTEXITCODE
