param(
    [ValidateSet('arm64','x64')][string] $Arch = 'arm64',
    [Parameter(Mandatory)][string] $CompileRoot,
    [Parameter(Mandatory)][string] $HostBuild,
    [Parameter(Mandatory)][string] $Output,
    [string[]] $SupportLibraries = @(),
    [string[]] $AdditionalObjects = @(),
    [string] $ExportDefinitions,
    [string] $E0Object,
    [string] $SelectedSources,
    [string] $ReplacementRoot,
    [switch] $RequireComplete
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath $CompileRoot).Path
$hostRoot = (Resolve-Path -LiteralPath $HostBuild).Path
New-Item -ItemType Directory -Path $Output | Out-Null
$Output = (Resolve-Path -LiteralPath $Output).Path
$records = Get-Content -LiteralPath (Join-Path $root 'compile.json') -Raw | ConvertFrom-Json
$passed = @($records | Where-Object exit -eq 0)
if ($SelectedSources) {
    $names = Get-Content -LiteralPath $SelectedSources -Raw | ConvertFrom-Json
    $passed = @($passed | Where-Object { $_.source -in $names })
    if ($RequireComplete) {
        $missing = @($names | Where-Object { $_ -notin $passed.source })
        if ($missing) { throw "Runtime objects missing: $($missing -join ', ')" }
    }
}
$replacementObjects = @()
if ($ReplacementRoot) {
    $replacement = (Resolve-Path -LiteralPath $ReplacementRoot).ProviderPath
    $recompiled = @(Get-Content -LiteralPath (Join-Path $replacement 'compile.json') -Raw | ConvertFrom-Json |
        Where-Object exit -eq 0)
    $replacedNames = @($recompiled | ForEach-Object source)
    $passed = @($passed | Where-Object { $_.source -notin $replacedNames })
    $replacementObjects = @($recompiled | ForEach-Object { Join-Path $replacement ($_.source.Replace('/', '_') + '.obj') })
}
if (!$passed) { throw 'No ART runtime objects passed compilation.' }
$quote = { param([string] $path) '"' + $path + '"' }
$objects = foreach ($record in $passed) {
    & $quote (Join-Path $root ($record.source.Replace('/', '_') + '.obj'))
}
$arguments = @('/nologo', '/DLL', "/MACHINE:$Arch", '/EXPORT:JNI_CreateJavaVM', '/GUARD:CF', '/OPT:REF', '/ERRORLIMIT:0',
    ('/MAP:' + (& $quote (Join-Path $Output 'libart-link-probe.map'))),
    ('/OUT:' + (& $quote (Join-Path $Output 'libart-link-probe.dll')))) + $objects
$arguments += & $quote (Join-Path $hostRoot 'art_mem_map.lib')
$arguments += & $quote (Join-Path $hostRoot 'art_dex_core.lib')
$arguments += & $quote (Join-Path $hostRoot 'art_jni_call_windows.obj')
if ($ExportDefinitions) { $arguments += '/DEF:' + (& $quote (Resolve-Path -LiteralPath $ExportDefinitions).ProviderPath) }
if ($E0Object) {
    $arguments += @(llvm-nm --defined-only --extern-only $E0Object | ForEach-Object {
        if ($_ -match '\bT (Java_E0Probe_[A-Za-z0-9_]+)$') { "/EXPORT:$($Matches[1])" }
    })
}
foreach ($library in $SupportLibraries) {
    $arguments += & $quote (Resolve-Path -LiteralPath $library).ProviderPath
}
foreach ($object in ($AdditionalObjects + $replacementObjects)) {
    $arguments += & $quote (Resolve-Path -LiteralPath $object).ProviderPath
}
$arguments += @('kernel32.lib', 'advapi32.lib', 'ws2_32.lib', 'dbghelp.lib')
$rsp = Join-Path $Output 'link.rsp'
$arguments | Set-Content -Encoding utf8 $rsp
$messages = & lld-link "@$rsp" 2>&1
$code = $LASTEXITCODE
$undefined = @($messages | ForEach-Object ToString | Where-Object {$_ -match 'undefined symbol:'})
$summary = "Link exit=$code compiledObjects=$($passed.Count + $replacementObjects.Count) missingSymbols=$($undefined.Count)"
@($summary) + @($messages | ForEach-Object ToString) | Set-Content (Join-Path $Output 'link.log')
Write-Host $summary
$undefined | Select-Object -First 10 | Write-Host
exit $code
