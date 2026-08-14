# User-local @deepseek-ai/dsh install / run for DSH Desktop (no admin).
# Edit this file to adapt registry, prefix, or launch flags.
#
# Usage:
#   .\win-dsh.ps1
#   .\win-dsh.ps1 -mode standard
#   .\win-dsh.ps1 -mode mainland -action web
#
# Env (set by the desktop app; overridable):
#   DSH_PKG_HOME     install prefix
#   DSH_NODE_HOME    portable Node directory (added to PATH)
#   NPM_CONFIG_CACHE npm cache directory
#   DSH_REINSTALL=1  force npm install even if already present

param(
    [string]$mode = "mainland",
    [string]$action = "install"
)

$ErrorActionPreference = "Stop"
$Pkg = "@deepseek-ai/dsh"

try {
    [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
    $OutputEncoding = [Console]::OutputEncoding
} catch {}

# Write-Host goes to the PowerShell host, which the desktop app cannot capture.
function Write-Color($Text, $Color) {
    Write-Output $Text
}

function Get-NodeExe {
    $cands = @()
    if ($env:DSH_NODE_HOME) {
        $cands += Join-Path $env:DSH_NODE_HOME "node.exe"
    }
    $cmd = Get-Command node -ErrorAction SilentlyContinue
    if ($cmd) { $cands += $cmd.Source }
    foreach ($p in $cands) {
        if (-not (Test-Path $p)) { continue }
        $cli = Join-Path (Split-Path $p) "node_modules\npm\bin\npm-cli.js"
        if (Test-Path $cli) { return $p }
    }
    foreach ($p in $cands) {
        if (Test-Path $p) { return $p }
    }
    return $null
}

function Get-NpmCli {
    $node = Get-NodeExe
    if ($node) {
        $cli = Join-Path (Split-Path $node) "node_modules\npm\bin\npm-cli.js"
        if (Test-Path $cli) { return $cli }
    }
    if ($env:DSH_NODE_HOME) {
        $cli = Join-Path $env:DSH_NODE_HOME "node_modules\npm\bin\npm-cli.js"
        if (Test-Path $cli) { return $cli }
    }
    return $null
}

function Quote-CmdArg([string]$s) {
    if ($s -match '[\s"&<>^|]') {
        return '"' + ($s -replace '"', '""') + '"'
    }
    return $s
}

function Invoke-Npm {
    param([Parameter(ValueFromRemainingArguments = $true)][string[]]$NpmArgs)
    $node = Get-NodeExe
    $cli = Get-NpmCli
    if (-not $node -or -not $cli) {
        throw "npm is incomplete: npm-cli.js not found. Reinstall Node.js from the splash page."
    }
    # cmd /c keeps stdout/stderr on the pipe the desktop app already reads.
    # Do not Start-Process+redirect: the pipe fills and npm freezes (no new logs, same node_modules count).
    $argLine = ($NpmArgs | ForEach-Object { Quote-CmdArg $_ }) -join ' '
    cmd /c "$(Quote-CmdArg $node) $(Quote-CmdArg $cli) $argLine"
    if ($LASTEXITCODE -ne 0) {
        throw "npm exited with code $LASTEXITCODE"
    }
}

if ($env:DSH_NODE_HOME) {
    $env:Path = "$($env:DSH_NODE_HOME);$env:Path"
}

$NodeExe = Get-NodeExe
$NpmCli = Get-NpmCli
if (-not $NodeExe -or -not $NpmCli) {
    Write-Color "npm is incomplete: node.exe or npm-cli.js not found. Reinstall Node.js from the splash page." Red
    exit 1
}

if ($env:DSH_PKG_HOME) {
    $Prefix = $env:DSH_PKG_HOME
} elseif ($env:APPDATA) {
    $Prefix = Join-Path $env:APPDATA "DSH Desktop\runtime\dsh"
} else {
    $Prefix = Join-Path $env:USERPROFILE "AppData\Roaming\DSH Desktop\runtime\dsh"
}

if ($env:NPM_CONFIG_CACHE) {
    $Cache = $env:NPM_CONFIG_CACHE
} else {
    $Cache = Join-Path (Split-Path (Split-Path $Prefix -Parent) -Parent) "npm-cache"
}

if ($mode -eq "standard") {
    $Registry = "https://registry.npmjs.org"
} else {
    $Registry = "https://mirrors.huaweicloud.com/repository/npm"
}

$env:npm_config_registry = $Registry
$env:NPM_CONFIG_REGISTRY = $Registry
$env:npm_config_cache = $Cache
$env:NPM_CONFIG_CACHE = $Cache
$env:npm_config_fund = "true"
$env:npm_config_audit = "false"
$env:npm_config_progress = "true"
$env:npm_config_loglevel = "http"
$env:npm_config_fetch_retries = "2"
$env:npm_config_fetch_timeout = "60000"
Remove-Item Env:CI -ErrorAction SilentlyContinue

New-Item -ItemType Directory -Path $Prefix -Force | Out-Null
New-Item -ItemType Directory -Path $Cache -Force | Out-Null

$BinCmd = Join-Path $Prefix "node_modules\.bin\dsh.cmd"
$BinJs = Join-Path $Prefix "node_modules\.bin\dsh"
function Test-DshBin {
    return (Test-Path $BinCmd) -or (Test-Path $BinJs)
}

function Install-Dsh {
    Write-Color "Installing $Pkg into $Prefix" Cyan
    $npmVer = & $NodeExe $NpmCli -v
    Write-Color ("npm " + $npmVer + "  registry: $Registry") Cyan
    Write-Color "Downloading packages, logs will keep updating..." Cyan
    Write-Color "After HTTP fetches stop, npm still unpacks node_modules; that can take a while with little output." Cyan
    Push-Location $Prefix
    try {
        if (-not (Test-Path (Join-Path $Prefix "package.json"))) {
            Invoke-Npm init -y
        }
        Invoke-Npm install --omit=dev --no-fund --no-audit --loglevel http --progress true $Pkg
    } finally {
        Pop-Location
    }
    if (-not (Test-DshBin)) {
        Write-Color "install failed: dsh binary missing under $Prefix\node_modules\.bin" Red
        exit 1
    }
    Write-Color "Installed $Pkg" Green
}

if ((-not (Test-DshBin)) -or ($env:DSH_REINSTALL -eq "1")) {
    Install-Dsh
} else {
    Write-Color "Using existing install in $Prefix" Yellow
}

if ($action -ne "web") {
    Write-Color "Done." Green
    exit 0
}

$bin = $BinCmd
if (-not (Test-Path $bin)) { $bin = $BinJs }
Write-Color "Starting: $bin web" Cyan
& $bin web
exit $LASTEXITCODE
