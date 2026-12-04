param(
    [Parameter(Mandatory)][string] $JdkRoot,
    [Parameter(Mandatory)][string] $D8,
    [Parameter(Mandatory)][string] $AndroidJar,
    [Parameter(Mandatory)][string] $LoaderJar,
    [Parameter(Mandatory)][string] $FrameworkDex,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [Parameter(Mandatory)][string] $Probe,
    [Parameter(Mandatory)][string] $ArtDll,
    [Parameter(Mandatory)][string] $HostBridge,
    [Parameter(Mandatory)][string] $Output,
    [string] $ViewApk,
    [string] $ApkBootDex,
    [string] $FrameworkResourceApk,
    [switch] $Standalone
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
New-Item -ItemType Directory $Output | Out-Null
$root = (Resolve-Path -LiteralPath $Output).ProviderPath
if ($ViewApk) {
    if ($Standalone) { throw 'The APK frame test uses the embedded control pipe' }
    $ViewApk = (Resolve-Path -LiteralPath $ViewApk).ProviderPath
    $ApkBootDex = (Resolve-Path -LiteralPath $ApkBootDex).ProviderPath
} else {
    New-Item -ItemType Directory "$root/classes", "$root/dex" | Out-Null
    & "$JdkRoot/bin/javac.exe" --release 8 -Xlint:-options -classpath $LoaderJar -d "$root/classes" "$PSScriptRoot/Win32FrameProbe.java"
    & "$JdkRoot/bin/java.exe" -cp $D8 com.android.tools.r8.D8 --release --min-api 33 --lib $AndroidJar `
        --output "$root/dex" "$root/classes/Win32FrameProbe.class"
}

$options = @{
    Probe = (Resolve-Path -LiteralPath $Probe).ProviderPath
    ArtDll = (Resolve-Path -LiteralPath $ArtDll).ProviderPath
    RuntimeInputs = (Resolve-Path -LiteralPath $RuntimeInputs).ProviderPath
    Dex = "$root/dex/classes.dex"
    ClassPathFiles = @((Resolve-Path -LiteralPath $FrameworkDex).ProviderPath)
    HostBridge = (Resolve-Path -LiteralPath $HostBridge).ProviderPath
    Output = "$root/run"
    MainClass = 'Win32FrameProbe'
    FixtureArgument = 'ART frame fixture ' + [guid]::NewGuid().ToString('N')
    ExpectedOutput = "$PSScriptRoot/win32-frame.expected.txt"
}
if ($ViewApk) {
    $options.Dex = $ApkBootDex
    $options.MainClass = 'ApkFrameworkProbe'
    $options.FixtureArgument = $ViewApk
    $options.FixtureApk = $ViewApk
    $options.ExpectedOutput = "$PSScriptRoot/art-view.expected.txt"
    $options.FrameworkResourceApk = (Resolve-Path -LiteralPath $FrameworkResourceApk).ProviderPath
    $options.ProbeBoot = $true
    $options.ProbeRaster = $true
}
if ($Standalone) {
    Add-Type -AssemblyName System.Drawing
    Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ArtFrameWindow {
    [StructLayout(LayoutKind.Sequential)] public struct Rect { public int l, t, r, b; }
    [DllImport("user32.dll")] public static extern bool GetClientRect(IntPtr window, out Rect rect);
    [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr window, IntPtr dc, uint flags);
}
'@
} else {
    $token = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(12)).ToLowerInvariant()
    $options.EmbedToken = $token
    $maxPixels = 2560 * 1600
    $mapping = [IO.MemoryMappedFiles.MemoryMappedFile]::CreateNew("Local\winapk-frame-$token", 64 + 8L * $maxPixels)
    $view = $mapping.CreateViewAccessor()
    $view.Write(0, [uint32]0x5741504B)
    $view.Write(4, [uint32]1)
    $view.Write(32, [uint32]$maxPixels)
    $pipe = [IO.Pipes.NamedPipeServerStream]::new("winapk-$token", 'InOut', 1, 'Byte', 'Asynchronous')
    $connection = $pipe.WaitForConnectionAsync()
}
$job = Start-ThreadJob -ArgumentList "$PSScriptRoot/run_art_e0.ps1", $options -ScriptBlock {
    param($Script, $Options)
    $ErrorActionPreference = 'Stop'
    & $Script @Options
    $receipt = Get-Content -LiteralPath (Join-Path $Options.Output 'receipt.json') -Raw | ConvertFrom-Json
    if (!$receipt.passed) { throw "ART probe failed with exit $($receipt.exitCode)" }
}

try {
    if ($Standalone) {
        $timer = [Diagnostics.Stopwatch]::StartNew()
        $painted = $false
        while (!$painted -and $timer.Elapsed.TotalSeconds -lt 15 -and
               $job.State -notin 'Completed', 'Failed', 'Stopped') {
            $window = Get-Process -Name art_vm_probe -ErrorAction SilentlyContinue |
                Where-Object MainWindowTitle -eq $options.FixtureArgument | Select-Object -First 1
            if ($window) {
                $rect = [ArtFrameWindow+Rect]::new()
                if ([ArtFrameWindow]::GetClientRect($window.MainWindowHandle, [ref]$rect) -and $rect.r -gt 8 -and $rect.b -gt 8) {
                    $image = [Drawing.Bitmap]::new($rect.r, $rect.b)
                    $graphics = [Drawing.Graphics]::FromImage($image)
                    try {
                        $dc = $graphics.GetHdc()
                        try { $printed = [ArtFrameWindow]::PrintWindow($window.MainWindowHandle, $dc, 3) }
                        finally { $graphics.ReleaseHdc($dc) }
                        $painted = $printed -and ($image.GetPixel(8, 8).ToArgb() -band 0xffffff) -eq 0x2468ac
                    } finally {
                        $graphics.Dispose()
                        $image.Dispose()
                    }
                }
            }
            if (!$painted) { Start-Sleep -Milliseconds 50 }
        }
        if (!$painted -or !$window.CloseMainWindow()) { throw 'Standalone window did not show its expected pixel or accept close' }
        if (!(Wait-Job -Job $job -Timeout 10) -or $job.State -ne 'Completed') { throw 'Standalone probe did not stop cleanly' }
        Receive-Job $job
        @{ passed = $true; clientRgb = '2468ac' } | ConvertTo-Json | Set-Content "$root/frame.json"
        return
    }
    if (!$connection.Wait(10000)) { throw 'ART process did not connect to the embed pipe' }
    $reader = [IO.StreamReader]::new($pipe)
    $writer = [IO.StreamWriter]::new($pipe, [Text.UTF8Encoding]::new($false))
    $writer.AutoFlush = $true
    $initialWidth = 0
    $initialHeight = 0
    $changed = !$ViewApk
    $resized = $false
    $timer = [Diagnostics.Stopwatch]::StartNew()
    $frameTimeout = if ($ViewApk) { 215 } else { 15 }
    $observedColors = [Collections.Generic.HashSet[uint32]]::new()
    while (!$resized -and $timer.Elapsed.TotalSeconds -lt $frameTimeout) {
        $line = $reader.ReadLineAsync()
        if (!$line.Wait($frameTimeout * 1000) -or $null -eq $line.Result) { throw 'No embed frame event' }
        if ($line.Result -notmatch '^frame (\d+) (\d+) (\d+)$') { continue }
        $sequence = $view.ReadInt32(12)
        $slot = $view.ReadInt32(8)
        if ($slot -lt 0 -or $slot -gt 1) { throw "Invalid shared frame slot: $slot" }
        $width = $view.ReadInt32(16 + 4 * $slot)
        $height = $view.ReadInt32(24 + 4 * $slot)
        if ($width -le 0 -or $height -le 0 -or [long]$width * $height -gt $maxPixels) { continue }
        $offset = 64 + 4L * $slot * $maxPixels
        $first = $view.ReadUInt32($offset)
        $last = $view.ReadUInt32($offset + 4L * ($width * $height - 1))
        $center = $view.ReadUInt32($offset + 4L * (([int][Math]::Floor($height / 2) * $width) + [int][Math]::Floor($width / 2)))
        if ($sequence -ne $view.ReadInt32(12)) { continue }
        if ($ViewApk) {
            if ($observedColors.Add($center)) {
                '{0}x{1} center=0x{2:x8}' -f $width, $height, $center | Add-Content "$root/pixels.log"
            }
            if (!$initialWidth -and $center -eq 0xff2468acu) {
                $initialWidth = $width
                $initialHeight = $height
                $writer.WriteLine('pointer 0 80 80')
                $writer.WriteLine('pointer 1 80 80')
            } elseif (!$changed -and $initialWidth -and $center -eq 0xff339911u) {
                $changed = $true
                $writer.WriteLine('resize 480 620')
            } elseif ($changed -and $center -eq 0xff339911u) {
                $resized = $width -ne $initialWidth -and $height -ne $initialHeight
            }
            continue
        }
        if ($first -ne 0xffac6824u -or $last -ne 0xff2468acu) { throw "Unexpected RGBA8 pixels: $first / $last" }
        if (!$initialWidth) {
            $initialWidth = $width
            $initialHeight = $height
            $writer.WriteLine('resize 240 180')
        } else {
            $resized = $width -gt $initialWidth -and $height -gt $initialHeight
        }
    }
    if (!$resized) { throw "Timed out waiting for the requested frame (initial=$initialWidth x $initialHeight; input=$changed)" }
    $writer.WriteLine('stop')
    $stopTimeout = if ($ViewApk) { 30 } else { 10 }
    if (!(Wait-Job -Job $job -Timeout $stopTimeout)) { throw "ART did not stop within $stopTimeout seconds" }
    Receive-Job $job
    if ($job.State -ne 'Completed') { throw 'ART did not stop cleanly' }
    $receipt = [ordered]@{ passed = $true; initialWidth = $initialWidth; initialHeight = $initialHeight; width = $width; height = $height }
    if ($ViewApk) { $receipt.pointerChangedCenterRgba = '119933ff' }
    else { $receipt.firstRgba = '2468acff'; $receipt.lastRgba = 'ac6824ff' }
    $receipt | ConvertTo-Json | Set-Content "$root/frame.json"
} finally {
    if (!$Standalone) {
        $pipe.Dispose()
        $view.Dispose()
        $mapping.Dispose()
    }
    if ($job.State -eq 'Running') { Wait-Job -Job $job -Timeout 30 | Out-Null }
    Remove-Job -Job $job -Force
}
