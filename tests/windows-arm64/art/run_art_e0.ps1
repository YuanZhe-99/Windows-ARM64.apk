param(
    [ValidateSet('arm64','x64')][string] $Arch = 'arm64',
    [Parameter(Mandatory)][string] $Probe,
    [Parameter(Mandatory)][string] $ArtDll,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [Parameter(Mandatory)][string] $Dex,
    [Parameter(Mandatory)][string] $Output,
    [string] $Debugger,
    [string] $MainClass = 'E0Probe',
    [string] $FixtureArgument,
    [string[]] $ClassPathFiles = @(),
    [string] $FixtureApk,
    [string] $HostBridge,
    [string] $GuestFixtureDir,
    [string] $EmbedToken,
    [string] $FrameworkResourceApk,
    [switch] $ProbeBoot,
    [switch] $ProbeRaster,
    [string] $FixtureDll,
    [string] $ExpectedOutput
)

$ErrorActionPreference = 'Stop'

function Assert-HostPe([string] $File) {
    $machine = if ($Arch -eq 'x64') { 0x8664 } else { 0xAA64 }
    $stream = [IO.File]::OpenRead($File)
    $reader = [IO.BinaryReader]::new($stream)
    try {
        if ($stream.Length -lt 64 -or $reader.ReadUInt16() -ne 0x5A4D) { throw "Invalid PE header: $File" }
        $stream.Position = 0x3C
        $header = $reader.ReadUInt32()
        if ($header -gt $stream.Length - 6) { throw "Truncated PE header: $File" }
        $stream.Position = $header
        if ($reader.ReadUInt32() -ne 0x00004550 -or $reader.ReadUInt16() -ne $machine) {
            throw "Expected $Arch PE: $File"
        }
    } finally {
        $reader.Dispose()
    }
}

$Probe = (Resolve-Path -LiteralPath $Probe).Path
$ArtDll = (Resolve-Path -LiteralPath $ArtDll).Path
Assert-HostPe $Probe
Assert-HostPe $ArtDll
$RuntimeInputs = (Resolve-Path -LiteralPath $RuntimeInputs).Path
$Dex = (Resolve-Path -LiteralPath $Dex).Path
$content = Get-Content -LiteralPath (Join-Path $RuntimeInputs 'receipt.json') -Raw | ConvertFrom-Json -AsHashtable
$verified = [ordered]@{}
foreach ($entry in $content.GetEnumerator()) {
    $name = $entry.Key
    if ($name -notmatch '^apex/com\.android\.(art|i18n|conscrypt|tzdata)/(javalib|etc)/[a-zA-Z0-9._/-]+$' -or
        $name.Contains('..')) { throw "Invalid input manifest path $name" }
    $file = Join-Path $RuntimeInputs $name
    $hash = (Get-FileHash -LiteralPath $file).Hash.ToLowerInvariant()
    if ($hash -cne $entry.Value.sha256) { throw "Input hash mismatch for $name" }
    $verified[$name] = $hash
}
$order = @('art/core-oj', 'art/core-libart', 'art/okhttp', 'art/bouncycastle', 'art/apache-xml',
    'i18n/core-icu4j', 'conscrypt/conscrypt')
$boot = foreach ($item in $order) {
    $module, $jar = $item -split '/'
    $name = "apex/com.android.$module/javalib/$jar.jar"
    if (!$verified.Contains($name)) { throw "Missing verified boot JAR $name" }
    Join-Path $RuntimeInputs $name
}
$dexHash = (Get-FileHash -LiteralPath $Dex).Hash.ToLowerInvariant()
if ($MainClass -eq 'E0Probe' -and $dexHash -cne 'b1cd2189f5a4c9f67e7b2be8fbb23ad1e314f9641fe23401546ba1ffc46cbd57') {
    throw 'The E0 DEX differs from the reproducible public-input fixture.'
}
if ($MainClass -ne 'E0Probe' -and !$ExpectedOutput) { throw 'Specify expected output for a standalone fixture.' }
New-Item -ItemType Directory -Path $Output | Out-Null
$Output = (Resolve-Path -LiteralPath $Output).Path
foreach ($directory in 'android-root', 'android-data') {
    New-Item -ItemType Directory -Path (Join-Path $Output $directory) | Out-Null
}
Copy-Item -LiteralPath $Dex -Destination (Join-Path $Output 'E0Probe.dex')
$fixtureApkHash = $null
if ($FixtureApk) {
    Copy-Item -LiteralPath $FixtureApk -Destination (Join-Path $Output 'fixture.apk')
    $fixtureApkHash = (Get-FileHash -LiteralPath (Join-Path $Output 'fixture.apk')).Hash.ToLowerInvariant()
}
$classPath = @('E0Probe.dex')
$verifiedClassPath = [ordered]@{}
foreach ($file in $ClassPathFiles) {
    $source = (Resolve-Path -LiteralPath $file).ProviderPath
    $name = 'fixture-classpath-{0:D2}.jar' -f $classPath.Count
    $target = Join-Path $Output $name
    Copy-Item -LiteralPath $source -Destination $target
    $classPath += $name
    $verifiedClassPath[$name] = (Get-FileHash -LiteralPath $target).Hash.ToLowerInvariant()
}
$start = [Diagnostics.ProcessStartInfo]::new($Probe)
if ($Debugger) {
    $start.FileName = (Resolve-Path -LiteralPath $Debugger).ProviderPath
    Assert-HostPe $start.FileName
    $start.ArgumentList.Add($Probe)
}
$start.WorkingDirectory = $Output
$start.UseShellExecute = $false
$start.RedirectStandardOutput = $true
$start.RedirectStandardError = $true
$start.StandardOutputEncoding = [Text.Encoding]::UTF8
$start.Environment['ANDROID_ROOT'] = Join-Path $Output 'android-root'
$start.Environment['ANDROID_DATA'] = Join-Path $Output 'android-data'
[void]$start.Environment.Remove('WINART_FIXTURE_CLASS')
[void]$start.Environment.Remove('WINART_FIXTURE_ARG')
[void]$start.Environment.Remove('WINART_FIXTURE_DLL')
[void]$start.Environment.Remove('WINART_HOST_BRIDGE')
[void]$start.Environment.Remove('WINART_FIXTURE_GUEST')
[void]$start.Environment.Remove('WINART_FIXTURE_EMBED')
if ($MainClass -ne 'E0Probe') { $start.Environment['WINART_FIXTURE_CLASS'] = $MainClass }
if ($FixtureArgument) { $start.Environment['WINART_FIXTURE_ARG'] = $FixtureArgument }
if ($FrameworkResourceApk) {
    $start.Environment['MACAPK_FW_RES_APK'] = (Resolve-Path -LiteralPath $FrameworkResourceApk).ProviderPath
    $start.Environment['MACAPK_APK_PATH'] = (Resolve-Path -LiteralPath $FixtureArgument).ProviderPath
}
if ($HostBridge) {
    $HostBridge = (Resolve-Path -LiteralPath $HostBridge).ProviderPath
    Assert-HostPe $HostBridge
    $start.Environment['WINART_HOST_BRIDGE'] = $HostBridge
}
if ($GuestFixtureDir) {
    if (!$HostBridge) { throw 'The ELF fixture requires the product host bridge' }
    $start.Environment['WINART_FIXTURE_GUEST'] = (Resolve-Path -LiteralPath $GuestFixtureDir).ProviderPath
}
if ($EmbedToken) {
    if (!$HostBridge -or $EmbedToken -notmatch '^[a-f0-9]{24}$') { throw 'Invalid bridge embed token' }
    $start.Environment['WINART_FIXTURE_EMBED'] = $EmbedToken
}
if ($FixtureDll) {
    $FixtureDll = (Resolve-Path -LiteralPath $FixtureDll).ProviderPath
    Assert-HostPe $FixtureDll
    $start.Environment['WINART_FIXTURE_DLL'] = $FixtureDll
}
foreach ($module in 'art', 'i18n', 'tzdata') {
    $start.Environment["ANDROID_$($module.ToUpperInvariant())_ROOT"] = Join-Path $RuntimeInputs "apex/com.android.$module"
}
# Android's Java class loader splits this property on ':'. All entries are relative to the probe directory.
$args = @($ArtDll, "-Xbootclasspath:$($boot -join ';')",
    '-Xnoimage-dex2oat', '-Xint', '-Xusejit:false', '-Xuseprofiledjit:false', '-Xgc:SS',
    '-Xcheck:jni', '-Djava.library.path=.', "-Djava.class.path=$($classPath -join ':')")
if ($MainClass -eq 'DexJniSemantics') { $args += '-XX:AlwaysLogExplicitGcs:true' }
if ($Arch -eq 'x64') {
    $args += @('-Dwinapk.hostArch=x64', '-Dwinapk.guestAbi=x86_64')
}
$timeoutSeconds = 30
if ($ProbeBoot) {
    New-Item -ItemType Directory -Path (Join-Path $Output '.macapk-code') | Out-Null
    # The build already supplies the platform resource APK. Keep all data written by Boot under Output.
    $args += '-Dwinart.probe.boot=true', '-Dmacapk.android.root=android-data', '-Xms128m', '-Xmx512m'
    $timeoutSeconds = if ($ProbeRaster) { 240 } else { 120 }
} else {
    $args += '-Xms16m', '-Xmx128m'
}
if ($ProbeRaster) { $args += '-Dwinapk.art.raster=true' }
foreach ($arg in $args) { $start.ArgumentList.Add($arg) }
$watch = [Diagnostics.Stopwatch]::StartNew()
$process = [Diagnostics.Process]::Start($start)
$process.Id | Set-Content -LiteralPath (Join-Path $Output 'pid.txt')
$stdout = $process.StandardOutput.ReadToEndAsync()
$stderrPath = Join-Path $Output 'stderr.log'
$stderrLog = [IO.File]::Open($stderrPath, 'CreateNew', 'Write', 'ReadWrite')
$stderr = $process.StandardError.BaseStream.CopyToAsync($stderrLog)
$peakWorkingSet = 0L
while (!$process.WaitForExit(20) -and $watch.Elapsed.TotalSeconds -lt $timeoutSeconds) {
    $process.Refresh()
    try { $peakWorkingSet = [Math]::Max($peakWorkingSet, $process.PeakWorkingSet64) } catch [InvalidOperationException] {}
}
$timeout = !$process.HasExited
if ($timeout) { $process.Kill($true); $process.WaitForExit() }
$watch.Stop()
$outText = $stdout.GetAwaiter().GetResult()
try { [void]$stderr.GetAwaiter().GetResult() } finally { $stderrLog.Dispose() }
$errText = Get-Content -LiteralPath $stderrPath -Raw
$outText | Set-Content (Join-Path $Output 'stdout.log')
$gc = [regex]::Match($outText, '(?m)^E0_MOVING_GC before=0x([0-9a-f]+) after=0x([0-9a-f]+) count=(\d+)->(\d+)')
$modules = [ordered]@{}
$loadedFixtureHash = $null
$dllDirectory = Split-Path -Parent $ArtDll
foreach ($match in [regex]::Matches($outText, '(?m)^ART_WINDOWS_LOADED_MODULE (.+?)\r?$')) {
    $file = $match.Groups[1].Value
    if ((Split-Path -Parent $file) -ieq $dllDirectory -and (Test-Path -LiteralPath $file -PathType Leaf)) {
        $modules[(Split-Path -Leaf $file)] = (Get-FileHash -LiteralPath $file).Hash.ToLowerInvariant()
    }
    if ($FixtureDll -and $file -ieq $FixtureDll) {
        $loadedFixtureHash = (Get-FileHash -LiteralPath $file).Hash.ToLowerInvariant()
    }
}
$moving = $false
$explicitSemiSpace = $errText -match '\bExplicit semispace GC freed\b'
if ($gc.Success) {
    $before = [Convert]::ToUInt64($gc.Groups[1].Value, 16)
    $after = [Convert]::ToUInt64($gc.Groups[2].Value, 16)
    $moving = $before -gt [uint32]::MaxValue -and $after -gt [uint32]::MaxValue -and $before -ne $after -and
        [uint64]$gc.Groups[4].Value -gt [uint64]$gc.Groups[3].Value
}
$fixturePassed = if ($MainClass -eq 'E0Probe') {
    $moving -and $outText.Contains('E0_PROBE_PASS mode=high')
} else {
    $actual = @($outText -split '\r?\n' | Where-Object { $_ -and !$_.StartsWith('ART_WINDOWS_') })
    (($actual -join "`n") -ceq ((Get-Content -LiteralPath $ExpectedOutput) -join "`n")) -and
        ($MainClass -ne 'DexJniSemantics' -or $explicitSemiSpace)
}
$markedExit = $outText.Contains('ART_WINDOWS_PROBE_PROCESS_PASS')
if ($MainClass -eq 'Win32FrameProbe' -and $outText.Contains('ART_WINDOWS_HOST_BRIDGE_REGISTER_OK')) {
    # The bridge fixture asserts the native loop returned; E0 independently asserts VM teardown.
    $markedExit = $fixturePassed
}
if ($ProbeBoot -and $ProbeRaster -and $outText.Contains('ART_WINDOWS_HOST_BRIDGE_REGISTER_OK')) {
    $markedExit = $outText.Contains('ART_WINDOWS_FIXTURE_RETURNED')
}
$passed = !$timeout -and $process.ExitCode -eq 0 -and $fixturePassed -and $outText.Contains('ART_WINDOWS_VM_CREATE_OK') -and $markedExit
[ordered]@{
    passed = $passed; timeout = $timeout; movingGcObserved = $moving; explicitSemiSpaceGc = $explicitSemiSpace
    exitCode = $process.ExitCode; options = $args
    elapsedMilliseconds = $watch.ElapsedMilliseconds
    peakWorkingSetBytes = $peakWorkingSet
    dexSha256 = $dexHash; artSha256 = (Get-FileHash -LiteralPath $ArtDll).Hash.ToLowerInvariant(); inputs = $verified
    classPathInputs = $verifiedClassPath
    fixtureApkSha256 = $fixtureApkHash
    loadedFixtureSha256 = $loadedFixtureHash
    loadedRuntimeModules = $modules
} | ConvertTo-Json -Depth 4 | Set-Content (Join-Path $Output 'receipt.json')
$process.Dispose()
if (!$passed) { exit 1 }
