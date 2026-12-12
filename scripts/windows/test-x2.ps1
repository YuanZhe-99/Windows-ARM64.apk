<# Checks the translated T05 subset and every T06 refusal. Emulation is smoke evidence only. #>
[CmdletBinding()]
param([switch]$EmulatedSmoke, [switch]$WithJvm)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. "$PSScriptRoot\common.ps1"
$repo = Get-RepoRoot
$probe = "$repo\build\windows-x64\x2\x2-probe.exe"
$os = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
if ($os -ne 'x64' -and !($EmulatedSmoke -and $os -eq 'Arm64')) {
    throw 'BLOCKED: X2 requires native Windows AMD64'
}
if ((Get-PeMachine $probe) -ne 'x64') { throw 'X2 requires an AMD64 probe' }
$dir = "$repo\tests\fixtures\elf"
$records = (Get-Content "$dir\fixtures.json" -Raw | ConvertFrom-Json).fixtures
$table = Import-PowerShellDataFile "$repo\tests\windows-arm64\guest-elf\fixtures.psd1"
$cases = @($table.Fixtures | Where-Object Id -in 'T05','T06')
if (!($cases.Id -contains 'T05') -or !($cases.Id -contains 'T06')) { throw 'Incomplete X2 fixture table' }
$failed = 0
foreach ($case in $cases) {
    $path = Join-Path $dir $case.Name
    $record = @($records | Where-Object name -eq $case.Name)
    if ($record.Count -ne 1 -or $record[0].sha256 -ne (Get-FileHash $path).Hash) {
        throw "Unverified fixture $path"
    }
    $text = (& $probe $path 2>&1) -join "`n"
    $rc = $LASTEXITCODE
    $ok = if ($case.Id -eq 'T05') {
        $rc -eq 0 -and $text.Contains('X2 T05 PASS') -and $text.Contains('invalidations=1')
    } else {
        $rc -eq 2 -and $text.StartsWith("reject $($case.Expect) ") -and $text.Contains($case.Reason)
    }
    if (!$ok) { $failed++ }
    Write-Host "$os $($case.Id) $($case.Name) ok=$ok exit=$rc $text"
}
if ($failed) { throw "$failed X2 fixture failures" }
$fixture = "$repo\build\windows-x64\x2\libx2"
$meta = Get-Content "$fixture.json" -Raw | ConvertFrom-Json
if ((Get-FileHash "$fixture.so").Hash -ne $meta.sha256 -or
    (Get-FileHash "$repo\$($meta.source)").Hash -ne $meta.sourceSha256) { throw 'Stale X2 atomic fixture' }
$refusal = & $probe "$fixture.so" 2>&1
if ($LASTEXITCODE -ne 2 -or ($refusal -join "`n") -notmatch 'GUEST_ABI_UNSUPPORTED.*TPIDR_EL0') {
    throw 'X2: virtual TLS must require explicit admission'
}
& $probe "$fixture.so" --virtual-tls
if ($LASTEXITCODE) { throw "X2 atomic/NEON failure: exit=$LASTEXITCODE" }
if ($WithJvm) {
    if ($os -ne 'x64') { throw 'BLOCKED: HotSpot coexistence requires native AMD64 Windows' }
    $jdk = Find-Jdk x64
    $native = Split-Path $probe
    if ((Get-PeMachine "$native\x2-jni.dll") -ne 'x64') { throw 'Wrong X2 JNI machine' }
    Invoke-Checked "$jdk\bin\java.exe" @('-Xcheck:jni','-cp',$native,'X2Reentry',"$native\x2-jni.dll","$dir\libn0abi.so")
}
if ($os -ne 'x64') { Write-Host 'Emulated smoke only; native X2 NOT_RUN' }
