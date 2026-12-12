param(
    [ValidateSet('arm64','x64')][string] $Arch = 'arm64',
    [Parameter(Mandatory)][string] $JdkRoot,
    [Parameter(Mandatory)][string] $D8,
    [Parameter(Mandatory)][string] $AndroidJar,
    [Parameter(Mandatory)][string] $FrameworkJar,
    [Parameter(Mandatory)][string] $FrameworkDex,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [Parameter(Mandatory)][string] $Probe,
    [Parameter(Mandatory)][string] $ArtDll,
    [Parameter(Mandatory)][string] $SkikoDll,
    [Parameter(Mandatory)][string] $Output
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
New-Item -ItemType Directory $Output | Out-Null
$root = (Resolve-Path -LiteralPath $Output).ProviderPath
New-Item -ItemType Directory "$root/classes", "$root/dex" | Out-Null
& "$JdkRoot/bin/javac.exe" --release 8 -Xlint:-options -classpath $FrameworkJar `
    -d "$root/classes" "$PSScriptRoot/SkiaRasterProbe.java"
& "$JdkRoot/bin/java.exe" -cp $D8 com.android.tools.r8.D8 --release --min-api 33 --lib $AndroidJar `
    --output "$root/dex" "$root/classes/SkiaRasterProbe.class"
& "$PSScriptRoot/run_art_e0.ps1" -Arch $Arch -Probe $Probe -ArtDll $ArtDll -RuntimeInputs $RuntimeInputs `
    -Dex "$root/dex/classes.dex" -ClassPathFiles @($FrameworkDex) -Output "$root/run" -MainClass SkiaRasterProbe `
    -FixtureArgument (Resolve-Path -LiteralPath $SkikoDll).ProviderPath -ExpectedOutput "$PSScriptRoot/skia-raster.expected.txt"
exit $LASTEXITCODE
