<#
.SYNOPSIS
Checks this machine against build-lock.json. Installs nothing and changes no
setting (PLAN.md §18).

.DESCRIPTION
Each requirement prints OK, MISSING or DIFFERENT with what was found. A
locked requirement that is missing or different makes the script exit 1; a
chosen one not installed yet is reported as LATER and does not. How to
install each is in doc/en-us/development.md.
#>
[CmdletBinding()]
param([ValidateSet('arm64','x64')][string]$Arch = 'arm64')
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot\common.ps1"

$lock = Get-Content (Join-Path (Get-RepoRoot) 'build-lock.json') -Raw | ConvertFrom-Json
$script:bad = 0

<# Prints one requirement's result; a failed locked one counts against the exit code. #>
function Report([string]$Name, [string]$State, [string]$Found) {
    Write-Host ('{0,-10} {1,-16} {2}' -f $State, $Name, $Found)
    if ($State -in 'MISSING', 'DIFFERENT') { $script:bad++ }
}

$os = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
$process = [Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture.ToString()
Report 'Windows' ($(if ($os -eq $Arch -and $process -eq $Arch) { 'OK' } else { 'DIFFERENT' })) "$([Environment]::OSVersion.Version) OS=$os process=$process target=$Arch"

try {
    $jdk = Find-Jdk $Arch
    $v = (Select-String -Path (Join-Path $jdk 'release') -Pattern '^JAVA_VERSION="([^"]+)"').Matches.Groups[1].Value
    $want = ($lock.host.jdk.version -split ' ')[0]
    Report 'JDK' ($(if ($v.StartsWith($want)) { 'OK' } else { 'DIFFERENT' })) "$v $Arch at $jdk (locked $want)"
} catch { Report 'JDK' 'MISSING' $_.Exception.Message }

try {
    $vs = Find-VisualStudio $Arch
    Report 'VisualStudio' 'OK' $vs.Root
    $clang = Join-Path $vs.Root "VC\Tools\Llvm\$Arch\bin\clang-cl.exe"
    if (Test-Path $clang) {
        $cv = ((& $clang --version) | Select-Object -First 1) -replace '^clang version (\S+).*', '$1'
        Report 'clang-cl' ($(if ($cv -eq $lock.host.'clang-cl'.version) { 'OK' } else { 'DIFFERENT' })) "$cv (locked $($lock.host.'clang-cl'.version))"
    } else { Report 'clang-cl' 'MISSING' 'VS component VC.Llvm.Clang' }
    $msvc = Get-ChildItem (Join-Path $vs.Root 'VC\Tools\MSVC') -Directory | Sort-Object Name | Select-Object -Last 1
    Report 'MSVC' ($(if ($msvc -and $msvc.Name -eq $lock.host.msvc.version) { 'OK' } else { 'DIFFERENT' })) "$($msvc.Name) (locked $($lock.host.msvc.version))"
    $cmakeV = ((& (Join-Path $vs.CMakeDir 'cmake.exe') --version) | Select-Object -First 1) -replace '^cmake version ', ''
    Report 'CMake' ($(if ($cmakeV -eq $lock.host.cmake.version) { 'OK' } else { 'DIFFERENT' })) "$cmakeV (locked $($lock.host.cmake.version))"
    $ninjaV = & (Join-Path $vs.NinjaDir 'ninja.exe') --version
    Report 'Ninja' ($(if ($ninjaV -eq $lock.host.ninja.version) { 'OK' } else { 'DIFFERENT' })) "$ninjaV (locked $($lock.host.ninja.version))"
    $vcpkg = Join-Path $vs.Root 'VC\vcpkg\vcpkg.exe'
    if (Test-Path $vcpkg) {
        $kv = ((& $vcpkg version) | Select-Object -First 1) -replace '.*version (\d{4}-\d{2}-\d{2}).*', '$1'
        Report 'vcpkg' ($(if ($kv -eq $lock.host.vcpkg.version) { 'OK' } else { 'DIFFERENT' })) "$kv (locked $($lock.host.vcpkg.version))"
    } else { Report 'vcpkg' 'MISSING' 'VS component Vcpkg' }
} catch { Report 'VisualStudio' 'MISSING' $_.Exception.Message }

$sdk = 'C:\Program Files (x86)\Windows Kits\10\Include\' + $lock.host.windowsSdk.version
Report 'WindowsSDK' ($(if (Test-Path $sdk) { 'OK' } else { 'MISSING' })) $sdk

$vk = Join-Path $env:SystemRoot 'System32\vulkan-1.dll'
if (Test-Path $vk) { Report 'VulkanLoader' 'OK' "$((Get-Item $vk).VersionInfo.FileVersion) $(Get-PeMachine $vk) (system; winapk doctor reports devices)" }
else { Report 'VulkanLoader' 'LATER' 'no vulkan-1.dll: graphics gates cannot run here' }

<# Maps a failed requirement to LATER when chosen, else MISSING or DIFFERENT. #>
function MissState($Entry, [string]$Message = '') {
    if ($Entry.status -ne 'locked') { return 'LATER' }
    if ($Message -match ' is ') { return 'DIFFERENT' }
    'MISSING'
}

try {
    $asdk = Find-AndroidSdk
    Report 'AndroidSDK' 'OK' "$($asdk.Root) ($(Split-Path $asdk.BuildTools -Leaf), $(Split-Path (Split-Path $asdk.AndroidJar) -Leaf))"
} catch { Report 'AndroidSDK' (MissState $lock.guest.androidSdk $_.Exception.Message) $_.Exception.Message }

try {
    $ndk = [IO.Path]::GetFullPath((Join-Path (Find-AndroidNdk) '..\..\..\..\..\..'))
    Report 'AndroidNDK' 'OK' "$ndk ($($lock.guest.androidNdk.version))"
} catch { Report 'AndroidNDK' (MissState $lock.guest.androidNdk $_.Exception.Message) $_.Exception.Message }

try { Report 'kotlinc' 'OK' "$(Find-Kotlinc) ($($lock.guest.kotlinc.version))" }
catch { Report 'kotlinc' (MissState $lock.guest.kotlinc $_.Exception.Message) $_.Exception.Message }

if ($script:bad -gt 0) { Write-Host "$script:bad requirement(s) missing or different"; exit 1 }
Write-Host 'all locked requirements met'
