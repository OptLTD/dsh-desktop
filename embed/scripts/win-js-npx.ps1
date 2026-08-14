# User-local Node.js install for DSH Desktop (no admin required).
# Usage:
#   .\win-js-npx.ps1
#   .\win-js-npx.ps1 -mode standard

param(
    [string]$mode = "mainland"
)

$ErrorActionPreference = "Stop"

$NodeVersion = "22.19.0"
$Arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") {
    "arm64"
} elseif ([System.Environment]::Is64BitOperatingSystem) {
    "x64"
} else {
    "x86"
}

$ZipFile = "node-v$NodeVersion-win-$Arch.zip"
if ($env:DSH_NODE_HOME) {
    $PortableHome = $env:DSH_NODE_HOME
} elseif ($env:APPDATA) {
    $PortableHome = Join-Path $env:APPDATA "DSH Desktop\runtime\node"
} else {
    $PortableHome = Join-Path $env:USERPROFILE "AppData\Roaming\DSH Desktop\runtime\node"
}

$TempDir = New-Item -ItemType Directory -Path ([System.IO.Path]::GetTempPath() + [System.Guid]::NewGuid().ToString())

$zip_mainland = @(
    "https://mirrors.huaweicloud.com/nodejs/release/v$NodeVersion/$ZipFile",
    "https://npmmirror.com/mirrors/node/v$NodeVersion/$ZipFile",
    "https://nodejs.org/dist/v$NodeVersion/$ZipFile"
)
$zip_standard = @(
    "https://nodejs.org/dist/v$NodeVersion/$ZipFile",
    "https://npmmirror.com/mirrors/node/v$NodeVersion/$ZipFile",
    "https://mirrors.huaweicloud.com/nodejs/release/v$NodeVersion/$ZipFile"
)

if ($mode -eq "standard") {
    $ZipUrls = $zip_standard
    $npmMirror = $false
} else {
    $ZipUrls = $zip_mainland
    $npmMirror = $true
}

function Write-Color($Text, $Color) {
    Write-Host $Text -ForegroundColor $Color
}

function Refresh-Path {
    $machine = [System.Environment]::GetEnvironmentVariable("Path", "Machine")
    $user = [System.Environment]::GetEnvironmentVariable("Path", "User")
    $env:Path = (@($PortableHome, $machine, $user) | Where-Object { $_ }) -join ";"
}

function Test-NodeReady {
    Refresh-Path
    $node = Get-Command node -ErrorAction SilentlyContinue
    if (-not $node) { return $false }
    $cli = Join-Path (Split-Path $node.Source) "node_modules\npm\bin\npm-cli.js"
    return (Test-Path $cli)
}

function Download-File([string[]]$Urls, [string]$OutFile) {
    foreach ($url in $Urls) {
        Write-Color "Trying: $url" Cyan
        try {
            Invoke-WebRequest -Uri $url -OutFile $OutFile -UseBasicParsing -ErrorAction Stop
            Write-Color "Download succeeded" Green
            return $true
        } catch {
            Write-Color "Download failed for this mirror" Red
        }
    }
    return $false
}

try {
    Write-Color "DSH Desktop: installing Node.js $NodeVersion ($Arch) to $PortableHome" Cyan
    if (Test-NodeReady) {
        Write-Color ("Existing node: " + (node --version)) Yellow
    }

    $zipPath = Join-Path $TempDir.FullName $ZipFile
    if (-not (Download-File $ZipUrls $zipPath)) {
        Write-Color "All downloads failed. Install Node.js 22.19+ from https://nodejs.org/en/download" Red
        exit 1
    }

    $extractRoot = Join-Path $TempDir.FullName "extract"
    New-Item -ItemType Directory -Path $extractRoot -Force | Out-Null
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [System.IO.Compression.ZipFile]::ExtractToDirectory($zipPath, $extractRoot)

    $inner = Get-ChildItem -Path $extractRoot -Directory | Select-Object -First 1
    if (-not $inner) {
        $inner = Get-Item $extractRoot
    }

    if (Test-Path $PortableHome) {
        Remove-Item -LiteralPath $PortableHome -Recurse -Force
    }
    New-Item -ItemType Directory -Path $PortableHome -Force | Out-Null
    Copy-Item -Path (Join-Path $inner.FullName "*") -Destination $PortableHome -Recurse -Force

    if (-not (Test-Path (Join-Path $PortableHome "node.exe"))) {
        Write-Color "Install failed: node.exe missing under $PortableHome" Red
        exit 1
    }

    $envPath = [System.Environment]::GetEnvironmentVariable("Path", "User")
    if ([string]::IsNullOrEmpty($envPath)) { $envPath = "" }
    $parts = @($envPath -split ";" | Where-Object { $_ -and ($_ -ne $PortableHome) })
    $newPath = (@($PortableHome) + $parts) -join ";"
    [System.Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    Refresh-Path

    if (-not (Test-NodeReady)) {
        Write-Color "Portable install finished but node/npm not on PATH." Red
        exit 1
    }

    $npmCmd = Join-Path $PortableHome "npm.cmd"
    $nodeExe = Join-Path $PortableHome "node.exe"
    if ($npmMirror) {
        Write-Color "Configuring npm registry to Huawei Cloud..." Cyan
        & $npmCmd config set registry https://mirrors.huaweicloud.com/repository/npm
    }

    Write-Color "Node.js ready" Green
    & $nodeExe -v
    & $npmCmd -v
    $npxCmd = Join-Path $PortableHome "npx.cmd"
    if (Test-Path $npxCmd) { & $npxCmd -v }
} finally {
    if (Test-Path $TempDir) {
        Remove-Item -Recurse -Force $TempDir -ErrorAction SilentlyContinue
    }
}
