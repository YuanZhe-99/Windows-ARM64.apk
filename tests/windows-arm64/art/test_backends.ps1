param(
    [ValidateSet('arm64','x64')][string] $Arch = 'arm64',
    [Parameter(Mandatory)][string] $Winapk,
    [Parameter(Mandatory)][string] $JdkRoot,
    [string] $JvmRoot = $JdkRoot,
    [Parameter(Mandatory)][string] $D8,
    [Parameter(Mandatory)][string] $AndroidJar,
    [Parameter(Mandatory)][string] $Probe,
    [Parameter(Mandatory)][string] $ArtDll,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [Parameter(Mandatory)][string] $JniDll,
    [Parameter(Mandatory)][string] $Output
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$JniDll = (Resolve-Path -LiteralPath $JniDll).ProviderPath
New-Item -ItemType Directory -Path $Output | Out-Null
$Output = (Resolve-Path -LiteralPath $Output).ProviderPath

$fixtures = @(
    @{ Class = 'DexSemantics'; Expected = 'dex-semantics.expected.txt'; Native = $false },
    @{ Class = 'DexRuntimeSemantics'; Expected = 'dex-runtime-semantics.expected.txt'; Native = $false },
    @{ Class = 'DexJniSemantics'; Expected = 'jni-semantics.expected.txt'; Native = $true }
)

$failed = $false
foreach ($fixture in $fixtures) {
    $class = $fixture.Class
    $directory = Join-Path $Output $class
    $classes = Join-Path $directory 'classes'
    $dexDir = Join-Path $directory 'dex'
    New-Item -ItemType Directory -Path $classes, $dexDir | Out-Null
    & "$JdkRoot/bin/javac.exe" --release 8 -Xlint:-options -d $classes "$PSScriptRoot/$class.java"
    $classFiles = @(Get-ChildItem -LiteralPath $classes -Filter '*.class' | Sort-Object Name | ForEach-Object FullName)
    & "$JdkRoot/bin/java.exe" -cp $D8 com.android.tools.r8.D8 --release --min-api 33 --lib $AndroidJar --output $dexDir @classFiles
    $dex = Join-Path $dexDir 'classes.dex'
    $apk = Join-Path $directory 'fixture.apk'
    $jar = Join-Path $directory 'translated.jar'
    & "$JdkRoot/bin/jar.exe" --create --file $apk --no-manifest -C $dexDir classes.dex
    & $Winapk dex $apk $jar --java-home $JdkRoot

    $expectedPath = Join-Path $PSScriptRoot $fixture.Expected
    $expected = (Get-Content -LiteralPath $expectedPath) -join "`n"
    $native = @{}
    $jvmArgs = @('-Xcheck:jni', '-cp', $jar, $class)
    if ($fixture.Native) {
        $native.FixtureDll = $JniDll
        $jvmArgs += $JniDll
    }
    $start = [Diagnostics.ProcessStartInfo]::new("$JvmRoot/bin/java.exe")
    $start.UseShellExecute = $false
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    foreach ($arg in $jvmArgs) { $start.ArgumentList.Add($arg) }
    $jvm = [Diagnostics.Process]::Start($start)
    try {
        $stdout = $jvm.StandardOutput.ReadToEndAsync()
        $stderr = $jvm.StandardError.ReadToEndAsync()
        $timedOut = !$jvm.WaitForExit(30000)
        if ($timedOut) { $jvm.Kill($true); $jvm.WaitForExit() }
        $actual = ($stdout.GetAwaiter().GetResult() -replace "`r", '').TrimEnd("`n")
        $errors = $stderr.GetAwaiter().GetResult()
        $actual | Set-Content -LiteralPath (Join-Path $directory 'jvm.txt')
        $errors | Set-Content -LiteralPath (Join-Path $directory 'jvm.stderr.txt')
        $jvmPassed = !$timedOut -and $jvm.ExitCode -eq 0 -and $actual -ceq $expected -and !$errors.Trim()
    } finally {
        $jvm.Dispose()
    }

    $artOutput = Join-Path $directory 'art'
    # Let the probe return its status so both backend receipts survive a discrepancy.
    $PSNativeCommandUseErrorActionPreference = $false
    & "$PSScriptRoot/run_art_e0.ps1" -Arch $Arch -Probe $Probe -ArtDll $ArtDll -RuntimeInputs $RuntimeInputs `
        -Dex $dex -Output $artOutput -MainClass $class -ExpectedOutput $expectedPath @native
    $artExit = $LASTEXITCODE
    $PSNativeCommandUseErrorActionPreference = $true
    $art = Get-Content -LiteralPath (Join-Path $artOutput 'receipt.json') -Raw | ConvertFrom-Json
    $hash = (Get-FileHash -LiteralPath $dex).Hash.ToLowerInvariant()
    $fixtureDllHash = if ($fixture.Native) { (Get-FileHash -LiteralPath $JniDll).Hash.ToLowerInvariant() }
    $artPassed = $artExit -eq 0 -and $art.passed -and $art.dexSha256 -ceq $hash -and
        (!$fixture.Native -or $art.loadedFixtureSha256 -ceq $fixtureDllHash)
    [ordered]@{
        fixture = $class
        dexSha256 = $hash
        fixtureDllSha256 = $fixtureDllHash
        artPassed = $artPassed
        jvmPassed = $jvmPassed
    } | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $directory 'comparison.json')
    if (!$artPassed -or !$jvmPassed) {
        $failed = $true
        Write-Warning "$class differed from the expected output. See $directory"
    } else {
        Write-Host "$class PASS ($hash)"
    }
}
if ($failed) { exit 1 }
