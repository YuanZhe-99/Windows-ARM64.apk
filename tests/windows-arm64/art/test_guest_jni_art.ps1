param(
    [Parameter(Mandatory)][string] $JdkRoot,
    [Parameter(Mandatory)][string] $D8,
    [Parameter(Mandatory)][string] $AndroidJar,
    [Parameter(Mandatory)][string] $FrameworkDex,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [Parameter(Mandatory)][string] $Probe,
    [Parameter(Mandatory)][string] $ArtDll,
    [Parameter(Mandatory)][string] $HostBridge,
    [Parameter(Mandatory)][string] $JniApk,
    [Parameter(Mandatory)][string] $Output
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
New-Item -ItemType Directory $Output | Out-Null
$root = (Resolve-Path -LiteralPath $Output).ProviderPath
New-Item -ItemType Directory "$root/classes", "$root/dex", "$root/libs" | Out-Null
$apk = (Resolve-Path -LiteralPath $JniApk).ProviderPath
$zip = [IO.Compression.ZipFile]::OpenRead($apk)
$hashes = [ordered]@{ apk = (Get-FileHash -LiteralPath $apk).Hash.ToLowerInvariant() }
try {
    foreach ($name in 'libhello.so', 'libdependency.so', 'libversion.so') {
        $entry = $zip.GetEntry("lib/arm64-v8a/$name")
        if ($null -eq $entry) { throw "Missing T09 arm64-v8a library $name" }
        [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, "$root/libs/$name")
        $hashes[$name] = (Get-FileHash -LiteralPath "$root/libs/$name").Hash.ToLowerInvariant()
    }
} finally { $zip.Dispose() }
$hashes | ConvertTo-Json | Set-Content -LiteralPath "$root/fixture-sha256.json"
& "$JdkRoot/bin/javac.exe" --release 8 -Xlint:-options -d "$root/classes" "$PSScriptRoot/ArtGuestJniProbe.java"
& "$JdkRoot/bin/java.exe" -cp $D8 com.android.tools.r8.D8 --release --min-api 33 --lib $AndroidJar `
    --output "$root/dex" "$root/classes/ArtGuestJniProbe.class"
& "$PSScriptRoot/run_art_e0.ps1" -Probe $Probe -ArtDll $ArtDll -RuntimeInputs $RuntimeInputs `
    -Dex "$root/dex/classes.dex" -ClassPathFiles @($FrameworkDex) -FixtureApk $apk -HostBridge $HostBridge `
    -GuestFixtureDir "$root/libs" -Output "$root/run" -MainClass ArtGuestJniProbe `
    -ExpectedOutput "$PSScriptRoot/art-guest-jni.expected.txt"
exit $LASTEXITCODE
