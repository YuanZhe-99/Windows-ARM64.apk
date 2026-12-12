# Helpers shared by the scripts in scripts/windows. Dot-source it.
Set-StrictMode -Version Latest

<# Returns the repository's root. #>
function Get-RepoRoot { (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path }

<# Prints a step of a script. #>
function Write-Step([string]$Message) { Write-Host "[winapk] $Message" }

<#
Runs an external program and stops the script when it fails.
Inputs: the program and its arguments, passed as an array (never a string
a shell would split).
#>
function Invoke-Checked([string]$Program, [string[]]$Arguments) {
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$([IO.Path]::GetFileName($Program)) exited with $LASTEXITCODE" }
}

<#
Empties a directory under build/ and makes it again.
Notes: refuses any path outside the repository's build/ folder, so a wrong
argument can never delete source or user data (PLAN.md §18).
#>
function Reset-Dir([string]$Path) {
    $build = Join-Path (Get-RepoRoot) 'build'
    $full = [IO.Path]::GetFullPath($Path)
    if (-not $full.StartsWith($build + [IO.Path]::DirectorySeparatorChar, [StringComparison]::OrdinalIgnoreCase)) {
        throw "refusing to clear ${full}: not under ${build}"
    }
    if (Test-Path -LiteralPath $full) { Remove-Item -LiteralPath $full -Recurse -Force }
    New-Item -ItemType Directory -Force $full | Out-Null
}

<# Quotes a path for a javac/jar @argfile: forward slashes, in quotes. #>
function Quote-ArgFile([string]$Path) { '"' + $Path.Replace('\', '/') + '"' }

<#
Returns the machine type of a PE file: ARM64, ARM64EC/ARM64X (hybrid), x64,
x86 or the raw value.
#>
function Get-PeMachine([string]$Path) {
    $b = [IO.File]::ReadAllBytes($Path)
    if ($b.Length -lt 64 -or [BitConverter]::ToUInt16($b,0) -ne 0x5a4d) { return 'invalid' }
    $pe = [BitConverter]::ToInt32($b, 0x3c)
    if ($pe -lt 64 -or $pe -gt $b.Length-26 -or [BitConverter]::ToUInt32($b,$pe) -ne 0x4550) { return 'invalid' }
    switch ([BitConverter]::ToUInt16($b, $pe + 4)) {
        0xAA64 { 'ARM64' }
        0xA641 { 'ARM64EC' }
        0xA64E { 'ARM64X' }
        0x8664 { 'x64' }
        0x014C { 'x86' }
        default { '0x{0:X4}' -f $_ }
    }
}

<#
Finds the JDK to build and run with: WINAPK_JAVA_HOME, else JAVA_HOME.
Returns: its folder. JDK 21 must match the target PE. Build-time tools may run emulated;
the native host suites separately check the OS and process architecture.
#>
function Find-Jdk([ValidateSet('arm64','x64')]$Arch = 'arm64') {
    foreach ($jh in @($env:WINAPK_JAVA_HOME, $env:JAVA_HOME, [Environment]::GetEnvironmentVariable('JAVA_HOME', 'Machine'))) {
        if (-not $jh) { continue }
        $jh = $jh.TrimEnd('\')
        $jvm = Join-Path $jh 'bin\server\jvm.dll'
        $release = Join-Path $jh 'release'
        if (-not ((Test-Path $jvm) -and (Test-Path $release) -and (Test-Path (Join-Path $jh 'bin\javac.exe')))) { continue }
        $version = (Select-String -Path $release -Pattern '^JAVA_VERSION="(\d+)' | Select-Object -First 1).Matches.Groups[1].Value
        if ($version -ne '21') { throw "$jh is JDK $version; the build needs JDK 21 (build-lock.json)" }
        if ((Get-PeMachine $jvm) -ne $Arch) { throw "$jvm is not $Arch" }
        return $jh
    }
    throw 'No JDK 21 found: set WINAPK_JAVA_HOME or JAVA_HOME (see scripts/windows/check-requirements.ps1)'
}

<#
Finds the Android SDK: ANDROID_HOME, ANDROID_SDK_ROOT, else Android Studio's
default %LOCALAPPDATA%\Android\Sdk.
Returns: its folder and the paths of the build-tools and platform that
build-lock.json chooses. Notes: build-time only; its tools are x64 and run
emulated, which is never reported as a native run (AGENTS.md).
#>
function Find-AndroidSdk {
    $lock = Get-Content (Join-Path (Get-RepoRoot) 'build-lock.json') -Raw | ConvertFrom-Json
    $bt = ($lock.guest.androidSdk.packages | Where-Object { $_ -like 'build-tools;*' }) -replace '^build-tools;', ''
    $platform = ($lock.guest.androidSdk.packages | Where-Object { $_ -like 'platforms;*' }) -replace '^platforms;', ''
    foreach ($root in @($env:ANDROID_HOME, $env:ANDROID_SDK_ROOT, (Join-Path $env:LOCALAPPDATA 'Android\Sdk'))) {
        if (-not $root -or -not (Test-Path $root)) { continue }
        $tools = Join-Path $root "build-tools\$bt"
        $jar = Join-Path $root "platforms\$platform\android.jar"
        if (-not (Test-Path (Join-Path $tools 'aapt2.exe'))) { throw "$root has no build-tools $bt (build-lock.json)" }
        if (-not (Test-Path $jar)) { throw "$root has no platforms;$platform (build-lock.json)" }
        return [pscustomobject]@{ Root = $root; BuildTools = $tools; AndroidJar = $jar }
    }
    throw 'No Android SDK found: set ANDROID_HOME (see scripts/windows/check-requirements.ps1)'
}

<#
Finds the Android NDK that build-lock.json chooses, inside the Android SDK.
Returns: the clang.exe of its LLVM toolchain. Notes: build-time only; the NDK's
tools are x64 and run emulated (AGENTS.md).
#>
function Find-AndroidNdk {
    $lock = Get-Content (Join-Path (Get-RepoRoot) 'build-lock.json') -Raw | ConvertFrom-Json
    $version = $lock.guest.androidNdk.version -replace '.*\((.*)\).*', '$1'
    $ndk = Join-Path (Find-AndroidSdk).Root "ndk\$version"
    $clang = Join-Path $ndk 'toolchains\llvm\prebuilt\windows-x86_64\bin\clang.exe'
    if (-not (Test-Path $clang)) { throw "no NDK $version at $ndk (build-lock.json)" }
    $clang
}

<#
Finds the Kotlin compiler that build-lock.json chooses: KOTLIN_HOME, else the one
bundled with Android Studio (plugins\Kotlin\kotlinc).
Returns: its folder (bin\kotlinc.bat, lib\kotlin-stdlib.jar). Notes: build-time only, for
the Kotlin fixture T04; it runs on the build JDK.
#>
function Find-Kotlinc {
    $lock = Get-Content (Join-Path (Get-RepoRoot) 'build-lock.json') -Raw | ConvertFrom-Json
    $want = $lock.guest.kotlinc.version -replace '.*\((.*)\).*', '$1'
    $reg = Get-ItemProperty 'HKLM:\SOFTWARE\Android Studio' -Name Path -ErrorAction SilentlyContinue
    $studio = if ($reg -and $reg.PSObject.Properties['Path']) { $reg.Path } else { Join-Path $env:ProgramFiles 'Android\Android Studio' }
    foreach ($k in @($env:KOTLIN_HOME, (Join-Path $studio 'plugins\Kotlin\kotlinc'))) {
        if (-not $k -or -not (Test-Path (Join-Path $k 'bin\kotlinc.bat'))) { continue }
        $have = (Get-Content (Join-Path $k 'build.txt') -ErrorAction SilentlyContinue | Select-Object -First 1)
        $majorVer = $lock.guest.kotlinc.version -replace '\s*\(.*\)$', ''
        if ($have -ne $want -and $have -ne $majorVer) { throw "$k is kotlinc $have; the fixtures need $want (build-lock.json)" }
        return $k
    }
    throw 'No Kotlin compiler found: install Android Studio or set KOTLIN_HOME (see scripts/windows/check-requirements.ps1)'
}

<#
Finds Visual Studio with the requested C++ tools.
Returns: its root and the folders of its CMake and Ninja.
#>
function Find-VisualStudio([ValidateSet('arm64','x64')]$Arch = 'arm64') {
    $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
    if (-not (Test-Path $vswhere)) { throw 'Visual Studio Installer (vswhere.exe) not found' }
    $component = if ($Arch -eq 'x64') { 'x86.x64' } else { 'ARM64' }
    $root = & $vswhere -latest -products * -requires "Microsoft.VisualStudio.Component.VC.Tools.$component" -property installationPath
    if (-not $root) { throw "No Visual Studio with the $Arch C++ tools (VC.Tools.$component)" }
    $cm = Join-Path $root 'Common7\IDE\CommonExtensions\Microsoft\CMake'
    [pscustomobject]@{ Root = $root; Arch = $Arch; CMakeDir = (Join-Path $cm 'CMake\bin'); NinjaDir = (Join-Path $cm 'Ninja') }
}

<#
Runs a program in Visual Studio's target developer environment with matching LLVM first on PATH.
Side effects: the environment changes for the program only; this shell's is
put back afterwards, and the system environment is never touched.
#>
function Invoke-InDevShell($Vs, [string[]]$Command) {
    if (-not (Get-Variable -Scope Script -Name devEnvVars -ErrorAction SilentlyContinue) -or $script:devArch -ne $Vs.Arch) {
        $before = [System.Collections.Generic.Dictionary[string, string]]::new([StringComparer]::OrdinalIgnoreCase)
        foreach ($e in [Environment]::GetEnvironmentVariables().GetEnumerator()) {
            $before[[string]$e.Key] = [string]$e.Value
        }
        $beforePathSet = [System.Collections.Generic.HashSet[string]]::new([StringComparer]::OrdinalIgnoreCase)
        if ($before.ContainsKey('PATH')) {
            foreach ($p in ($before['PATH'] -split ';')) { if ($p) { [void]$beforePathSet.Add($p.TrimEnd('\')) } }
        }
        $vcvars = Join-Path $Vs.Root 'VC\Auxiliary\Build\vcvarsall.bat'
        $lines = & cmd.exe /d /c "`"$vcvars`" $($Vs.Arch) >nul && set"
        if ($LASTEXITCODE -ne 0) { throw "vcvarsall.bat $($Vs.Arch) failed" }
        $script:devArch = $Vs.Arch
        $script:devEnvVars = @{}
        $afterPath = ''
        foreach ($l in $lines) {
            if ($l -match '^([^=]+)=(.*)$') {
                $k = $Matches[1]; $v = $Matches[2]
                if ($k -ieq 'PATH') { $afterPath = $v; continue }
                if ($k -ieq '__VSCMD_PREINIT_PATH') { continue }
                if (-not $before.ContainsKey($k) -or $before[$k] -ne $v) {
                    $script:devEnvVars[$k] = $v
                }
            }
        }
        $llvmDirs = @(
            (Join-Path $Vs.Root "VC\Tools\Llvm\$($Vs.Arch)\bin"),
            (Join-Path $env:ProgramFiles 'LLVM\bin')
        ) | Where-Object { Test-Path $_ }
        $vcvarsAdded = @($afterPath -split ';' | Where-Object { $_ -and -not $beforePathSet.Contains($_.TrimEnd('\')) })
        $script:devEnvPathPrefix = (@($llvmDirs) + @($vcvarsAdded)) -join ';'
    }
    $saved = @{}
    foreach ($k in $script:devEnvVars.Keys) {
        $saved[$k] = [Environment]::GetEnvironmentVariable($k)
        [Environment]::SetEnvironmentVariable($k, $script:devEnvVars[$k])
    }
    $savedPath = [Environment]::GetEnvironmentVariable('PATH')
    if ($script:devEnvPathPrefix) {
        [Environment]::SetEnvironmentVariable('PATH', "$($script:devEnvPathPrefix);$savedPath")
    }
    try {
        $program, $rest = $Command
        & $program @rest
        if ($LASTEXITCODE -ne 0) { throw "$([IO.Path]::GetFileName($program)) exited with $LASTEXITCODE" }
    } finally {
        [Environment]::SetEnvironmentVariable('PATH', $savedPath)
        foreach ($k in $saved.Keys) { [Environment]::SetEnvironmentVariable($k, $saved[$k]) }
    }
}
