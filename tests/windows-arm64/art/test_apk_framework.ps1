param(
    [ValidateSet('arm64','x64')][string] $Arch = 'arm64',
    [Parameter(Mandatory)][string] $JdkRoot,
    [Parameter(Mandatory)][string] $D8,
    [Parameter(Mandatory)][string] $FrameworkJar,
    [Parameter(Mandatory)][string] $LoaderJar,
    [Parameter(Mandatory)][string] $RuntimeInputs,
    [Parameter(Mandatory)][string] $Probe,
    [Parameter(Mandatory)][string] $ArtDll,
    [Parameter(Mandatory)][string] $Apk,
    [Parameter(Mandatory)][string] $HostBridge,
    [Parameter(Mandatory)][string] $FrameworkResourceApk,
    [Parameter(Mandatory)][string] $Output,
    [switch] $ProbeBoot
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$Apk = (Resolve-Path -LiteralPath $Apk).ProviderPath
New-Item -ItemType Directory -Path $Output | Out-Null
$root = (Resolve-Path -LiteralPath $Output).ProviderPath
$framework = Join-Path $root 'framework.dex.zip'
$fixture = Join-Path $root 'APK 测试.apk'
Copy-Item -LiteralPath $Apk -Destination $fixture
$classes = Join-Path $root 'classes'
$probeDex = Join-Path $root 'dex'
New-Item -ItemType Directory -Path $classes, $probeDex | Out-Null
$libraries = @(
    Get-ChildItem -LiteralPath "$RuntimeInputs/apex" -Filter '*.jar' -File -Recurse |
        Sort-Object FullName | ForEach-Object { '--lib'; $_.FullName }
)
& "$JdkRoot/bin/java.exe" -Xmx2048m -cp $D8 com.android.tools.r8.D8 --release --min-api 33 `
    @libraries --output $framework $FrameworkJar $LoaderJar
& "$JdkRoot/bin/javac.exe" --release 8 -Xlint:-options -d $classes "$PSScriptRoot/ApkFrameworkProbe.java"
& "$JdkRoot/bin/java.exe" -cp $D8 com.android.tools.r8.D8 --release --min-api 33 `
    @libraries --output $probeDex "$classes/ApkFrameworkProbe.class"

& "$PSScriptRoot/run_art_e0.ps1" -Arch $Arch -Probe $Probe -ArtDll $ArtDll -RuntimeInputs $RuntimeInputs `
    -Dex "$probeDex/classes.dex" -ClassPathFiles @($framework) -FixtureApk $fixture -HostBridge $HostBridge `
    -FrameworkResourceApk $FrameworkResourceApk -Output "$root/run" -MainClass ApkFrameworkProbe `
    -FixtureArgument $fixture -ExpectedOutput "$PSScriptRoot/apk-framework.expected.txt" -ProbeBoot:$ProbeBoot
exit $LASTEXITCODE
