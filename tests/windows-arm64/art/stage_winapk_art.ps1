param(
    [Parameter(Mandatory)][string] $ArtBin,
    [Parameter(Mandatory)][string] $FrameworkDex,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [string] $SkiaDir,
    [Parameter(Mandatory)][string] $WinapkBin
)

$ErrorActionPreference = 'Stop'
$WinapkBin = (Resolve-Path -LiteralPath $WinapkBin).ProviderPath
if (!(Test-Path -LiteralPath (Join-Path $WinapkBin 'winapk.exe') -PathType Leaf)) { throw 'Missing winapk.exe' }
$target = Join-Path $WinapkBin 'art'
if (Test-Path -LiteralPath $target) { throw "ART bundle already exists at $target" }
$temp = Join-Path $WinapkBin ('.art-stage-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $temp | Out-Null
try {
    $inputs = Get-Content -LiteralPath "$PSScriptRoot/sdk33-runtime.sha256.json" -Raw | ConvertFrom-Json -AsHashtable
    foreach ($name in $inputs.Keys) {
        $destination = Join-Path "$temp/inputs" $name
        New-Item -ItemType Directory -Force -Path (Split-Path $destination) | Out-Null
        Copy-Item -LiteralPath (Join-Path $RuntimeInputs $name) -Destination $destination
        if ((Get-FileHash -LiteralPath $destination).Hash -ine $inputs[$name].sha256) { throw "ART input hash mismatch: $name" }
    }
    foreach ($dll in 'libart-link-probe.dll', 'libicu_jni.dll', 'libjavacore.dll', 'libopenjdk.dll', 'libjavacrypto.dll') {
        Copy-Item -LiteralPath (Join-Path $ArtBin $dll) -Destination $temp
    }
    if ($SkiaDir) {
        New-Item -ItemType Directory -Path "$temp/skia" | Out-Null
        foreach ($file in 'skiko-windows-arm64.dll', 'icudtl.dat') {
            Copy-Item -LiteralPath (Join-Path $SkiaDir $file) -Destination "$temp/skia"
        }
    }
    Copy-Item -LiteralPath $FrameworkDex -Destination "$temp/framework.jar"
    Rename-Item -LiteralPath $temp -NewName 'art'
} finally {
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force }
}
