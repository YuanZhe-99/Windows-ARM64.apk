<# Builds the standalone A64-only x64 experiment, optionally adding a HotSpot reentry test. #>
[CmdletBinding()]
param([switch]$WithJvm)
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot\common.ps1"
$repo = Get-RepoRoot
$out = Join-Path $repo 'build\windows-x64'
$lock = (Get-Content "$repo\build-lock.json" -Raw | ConvertFrom-Json -AsHashtable).x64
$vs = Find-VisualStudio x64
$cmake = Join-Path $vs.CMakeDir 'cmake.exe'
$src = "$out\deps\dynarmic"
$cache = "$out\downloads"
New-Item -ItemType Directory -Force $cache | Out-Null

<# Verifies archives before extraction, including cached copies. #>
function Fetch([string]$Url, [string]$Path, [string]$Sha) {
    if (!(Test-Path $Path)) {
        Invoke-WebRequest $Url -OutFile "$Path.tmp" -TimeoutSec 240
        if ((Get-FileHash "$Path.tmp").Hash -ne $Sha) { throw "SHA-256 mismatch: $Url" }
        Move-Item "$Path.tmp" $Path
    } elseif ((Get-FileHash $Path).Hash -ne $Sha) { throw "SHA-256 mismatch: $Path" }
}

$cap = "$cache\capstone.tar.gz"
Fetch $lock.probeCapstone.url $cap $lock.probeCapstone.sha256
if (!(Test-Path "$out\deps\capstone\.ready") -or
    (Get-Content "$out\deps\capstone\.ready") -ne $lock.probeCapstone.sha256) {
    Reset-Dir "$out\deps\capstone"
    Invoke-Checked tar @('-xzf',$cap,'-C',"$out\deps\capstone",'--strip-components=1')
    Set-Content "$out\deps\capstone\.ready" $lock.probeCapstone.sha256
}
$boost = "$cache\boost.tar.bz2"
Fetch $lock.boost.url $boost $lock.boost.sha256
if (!(Test-Path "$out\boost_1_88_0\.ready") -or (Get-Content "$out\boost_1_88_0\.ready") -ne $lock.boost.sha256) {
    Invoke-Checked tar @('-xjf',$boost,'-C',$out,'boost_1_88_0/boost','boost_1_88_0/LICENSE_1_0.txt')
    Set-Content "$out\boost_1_88_0\.ready" $lock.boost.sha256
}
$patch = "$PSScriptRoot\dynarmic-windows.patch"
$stamp = (Get-FileHash $patch).Hash + ($lock.probeSources | ConvertTo-Json -Compress)
if (!(Test-Path "$src\.ready") -or (Get-Content "$src\.ready" -Raw).Trim() -ne $stamp) {
    Reset-Dir $src
    foreach ($name in $lock.probeSources.Keys) {
        $project,$commit,$sha = $lock.probeSources[$name]
        $path = "$cache\$commit.tar.gz"
        Fetch "https://codeload.github.com/$project/tar.gz/$commit" $path $sha
        $dest = if ($name -eq 'dynarmic') { $src } else { "$src\externals\$name" }
        New-Item -ItemType Directory -Force $dest | Out-Null
        Invoke-Checked tar @('-xzf',$path,'-C',$dest,'--strip-components=1')
    }
    Invoke-Checked git @('-C',$repo,'apply','--no-index','-p1','--directory=build/windows-x64/deps/dynarmic',$patch)
    Set-Content "$src\.ready" $stamp
}
$native = "$out\x2"
New-Item -ItemType Directory -Force $native | Out-Null
$source = 'tests/windows-x64/atomics.S'
$flags = @('--target=aarch64-linux-android30','-march=armv8.1-a+lse','-shared','-nostdlib','-Wl,-soname,libx2.so')
Invoke-Checked (Find-AndroidNdk) ($flags + @('-o',"$native\libx2.so","$repo\$source"))
$elf = [IO.File]::ReadAllBytes("$native\libx2.so")
if ($elf[4] -ne 2 -or [BitConverter]::ToUInt16($elf,18) -ne 183) { throw 'Expected ELF64 AArch64' }
@{ source=$source; flags=$flags; sha256=(Get-FileHash "$native\libx2.so").Hash
   sourceSha256=(Get-FileHash "$repo\$source").Hash; expect='NEON=56; LL/SC + LDADDAL + host=3000; LDADDAL=1; TLS=2 isolated words; RW and RX observed' } |
   ConvertTo-Json | Set-Content "$native\libx2.json"
$jdk = ''
if ($WithJvm) {
    $jdk = Find-Jdk x64
    Invoke-Checked "$jdk\bin\javac.exe" @('--release','21','-d',$native,"$repo\tests\windows-x64\X2Reentry.java")
}
Invoke-InDevShell $vs @($cmake,'-S',"$repo\tests\windows-x64",'-B',$native,'-G','Ninja',
    "-DCMAKE_MAKE_PROGRAM=$($vs.NinjaDir)\ninja.exe",'-DCMAKE_BUILD_TYPE=Release',
    '-DCMAKE_C_COMPILER=clang-cl','-DCMAKE_CXX_COMPILER=clang-cl','-DCMAKE_POLICY_VERSION_MINIMUM=3.10',
    "-DX64_ROOT=$out","-DX2_JDK=$jdk","-DENGINE_COMMIT=$($lock.probeSources.dynarmic[1])")
Invoke-InDevShell $vs @($cmake,'--build',$native,'--parallel','6')
foreach ($pe in Get-ChildItem $native -File -Include *.exe,*.dll -Recurse) {
    if ((Get-PeMachine $pe.FullName) -ne 'x64') { throw "Wrong PE: $pe" }
}
