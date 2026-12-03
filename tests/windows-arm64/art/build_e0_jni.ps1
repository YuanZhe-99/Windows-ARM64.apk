param(
    [Parameter(Mandatory)][string] $Object,
    [Parameter(Mandatory)][string] $RuntimeMap,
    [Parameter(Mandatory)][string] $Definitions,
    [Parameter(Mandatory)][string] $Receipt,
    [string] $ImportLibrary,
    [string] $DllOutput
)

$ErrorActionPreference = 'Stop'
$public = [Collections.Generic.HashSet[string]]::new([StringComparer]::Ordinal)
foreach ($line in [IO.File]::ReadLines((Resolve-Path $RuntimeMap).ProviderPath)) {
    if ($line -match '^\s+[0-9A-Fa-f]+:[0-9A-Fa-f]+\s+(\S+)\s+[0-9A-Fa-f]+\s') {
        [void]$public.Add($Matches[1])
    }
}
$raw = llvm-nm --undefined-only $Object
if ($LASTEXITCODE -ne 0) { throw 'Could not inspect the E0 JNI object' }
$required = @($raw | ForEach-Object {
    if ($_ -match '\bU\s+(\S+)$' -and $public.Contains($Matches[1])) { $Matches[1] }
} | Sort-Object -Unique)
if (!$required) { throw 'No shared runtime ABI symbols for E0' }
$current = @(Get-Content $Definitions)
$required | Set-Content -Encoding ascii $Receipt
if ($ImportLibrary -or $DllOutput) {
    if (!$ImportLibrary -or !$DllOutput) { throw 'Provide both import library and DLL output.' }
    if ($required | Where-Object { $_ -notin $current }) { throw 'Relink ART with the generated E0 exports first.' }
    $exports = @(llvm-nm --defined-only --extern-only $Object | ForEach-Object {
        if ($_ -match '\bT (Java_E0Probe_[A-Za-z0-9_]+)$') { '/EXPORT:' + $Matches[1] }
    })
    if ($exports.Count -ne 8) { throw "Unexpected E0 native export count $($exports.Count)" }
    & lld-link /DLL /MACHINE:ARM64 /GUARD:CF /OPT:REF "/OUT:$DllOutput" @exports $Object $ImportLibrary kernel32.lib
    exit $LASTEXITCODE
}
($current + $required | Select-Object -Unique) | Set-Content -Encoding ascii $Definitions
"Added $($required.Count) fixture ABI exports"
