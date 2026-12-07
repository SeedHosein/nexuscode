# nexuscode installer (Windows) - PowerShell edition
# Requires Windows PowerShell 5.1 (built into Windows 10/11) or PowerShell 7+.
# This is the PowerShell counterpart of install.cmd (which is pure cmd.exe).
#
# Environment overrides:
#   NEXUSCODE_VERSION       release tag to install (default: latest)
#   NEXUSCODE_INSTALL_DIR   install directory
#   NEXUSCODE_REPO          GitHub slug (default: SeedHosein/nexuscode)

$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$Repo = if ($env:NEXUSCODE_REPO) { $env:NEXUSCODE_REPO } else { 'SeedHosein/nexuscode' }
$InstallDir = if ($env:NEXUSCODE_INSTALL_DIR) { $env:NEXUSCODE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\nexuscode' }

Write-Host '==> checking prerequisites'
$arch = $env:PROCESSOR_ARCHITECTURE
$goarch = switch ($arch) {
  'AMD64' { 'amd64' }
  'ARM64' { 'arm64' }
  default { $null }
}
if (-not $goarch) {
  Write-Host "error: unsupported CPU architecture '$arch'."
  Write-Host '       Release builds are published for Windows amd64 and arm64 only.'
  Write-Host "       All assets: https://github.com/$Repo/releases"
  exit 1
}

$Version = $env:NEXUSCODE_VERSION
if (-not $Version) {
  Write-Host '==> resolving the latest release from GitHub'
  try { $Version = (Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest").tag_name } catch { $Version = $null }
}
if (-not $Version) {
  Write-Host 'error: could not resolve the latest release from the GitHub API.'
  Write-Host '       Possible causes: no network, a proxy blocks GitHub, or rate limiting.'
  Write-Host '       Fix: pin a version explicitly:'
  Write-Host '         $env:NEXUSCODE_VERSION = "v1.6.1"'
  Write-Host '         .\install.ps1'
  exit 1
}

# --- existing installation: confirm before updating (compatible with 1.6) ----
$Target = $Version.TrimStart('v')
$AssumeYes = ($env:NEXUSCODE_ASSUME_YES -eq '1')
$Force = ($env:NEXUSCODE_FORCE -eq '1')
$Existing = $null
$candidate = Join-Path $InstallDir 'nexuscode.exe'
if (Test-Path $candidate) { $Existing = $candidate }
if (-not $Existing) {
  $cmd = Get-Command nexuscode -ErrorAction SilentlyContinue
  if ($cmd) { $Existing = $cmd.Source }
}
$WasUpdate = $false
if ($Existing) {
  $installed = $null
  try {
    $out = & $Existing version 2>$null | Select-Object -First 1
    if ($out -match 'nexuscode ([0-9][0-9.]*)') { $installed = $Matches[1] }
  } catch { }
  if (-not $installed) { $installed = 'unknown' }
  Write-Host "==> existing install found: nexuscode $installed ($Existing)"
  if ($installed -eq 'unknown') {
    # cannot tell what this build is — treat it as an update candidate
  } elseif ([version]$installed -eq [version]$Target -and -not $Force) {
    Write-Host "==> nexuscode $installed is already installed — up to date, nothing to do"
    Write-Host '       (to reinstall anyway: $env:NEXUSCODE_FORCE = "1", or update in place: nexuscode update)'
    exit 0
  } elseif ([version]$installed -gt [version]$Target -and -not $Force) {
    Write-Host "warning: installed nexuscode $installed is NEWER than the requested release $Target — leaving it untouched"
    Write-Host '         (to downgrade anyway: $env:NEXUSCODE_FORCE = "1")'
    exit 0
  }
  if ($AssumeYes -or $Force) {
    Write-Host "==> updating nexuscode $installed -> $Target (assumed yes)"
  } else {
    $answer = Read-Host "update nexuscode $installed -> $Target? [y/N]"
    if ($answer -notmatch '^(y|yes)$') {
      Write-Host "update skipped — nexuscode $installed stays installed"
      exit 0
    }
  }
  $WasUpdate = $true
}

$Asset = "nexuscode-$Version-windows-$goarch.exe"
$Url = "https://github.com/$Repo/releases/download/$Version/$Asset"
$TmpBin = Join-Path $env:TEMP $Asset
$TmpSums = Join-Path $env:TEMP 'nexuscode-SHA256SUMS.txt'

Write-Host "==> downloading $Asset"
try {
  Invoke-WebRequest $Url -OutFile $TmpBin -UseBasicParsing
} catch {
  Write-Host "error: download failed: $Url"
  Write-Host "       Does this release exist? https://github.com/$Repo/releases"
  Remove-Item $TmpBin -ErrorAction SilentlyContinue
  exit 1
}

Write-Host '==> verifying checksum'
try {
  Invoke-WebRequest "https://github.com/$Repo/releases/download/$Version/SHA256SUMS" -OutFile $TmpSums -UseBasicParsing
} catch { }
$want = Select-String -Path $TmpSums -SimpleMatch $Asset | Select-Object -First 1
if ($want) {
  # NOTE: use .Line (raw line text); the MatchInfo string form would include
  # "path:linenum:" which once produced false checksum mismatches
  $expected = ($want.Line -split '\s+')[0]
  $got = (Get-FileHash $TmpBin -Algorithm SHA256).Hash.ToLower()
  if ($expected.ToLower() -ne $got) {
    Write-Host "expected: $expected"
    Write-Host "actual:   $got"
    Write-Host 'error: SHA-256 checksum mismatch - the download is corrupted or tampered with. Aborting.'
    Remove-Item $TmpBin, $TmpSums -ErrorAction SilentlyContinue
    exit 1
  }
  Write-Host "checksum verified ($got)"
}
Remove-Item $TmpSums -ErrorAction SilentlyContinue

Write-Host "==> installing to $InstallDir"
try {
  New-Item $InstallDir -ItemType Directory -Force -ErrorAction SilentlyContinue | Out-Null
  Move-Item $TmpBin (Join-Path $InstallDir 'nexuscode.exe') -Force
} catch {
  Write-Host "error: cannot write $InstallDir\nexuscode.exe - $($_.Exception.Message)"
  Remove-Item $TmpBin -ErrorAction SilentlyContinue
  exit 1
}

$verOut = & (Join-Path $InstallDir 'nexuscode.exe') version 2>$null
if ($LASTEXITCODE -ne 0 -or -not $verOut) {
  Write-Host "error: $InstallDir\nexuscode.exe does not run on this machine."
  Write-Host '       The asset may not match your CPU. All assets for this release:'
  Write-Host "       https://github.com/$Repo/releases/tag/$Version"
  exit 1
}

# --- after an update: refresh installed UI surfaces and hub plugins ----------
# The web/GUI dashboards are assets embedded in the binary, so a binary update
# re-writes them; origin-registered hub plugins get the same treatment.
if ($WasUpdate) {
  $uiStatus = & (Join-Path $InstallDir 'nexuscode.exe') ui status 2>$null
  foreach ($kind in @('web', 'gui')) {
    if ($uiStatus -match "^\s+$kind\s+installed") {
      try {
        & (Join-Path $InstallDir 'nexuscode.exe') installui $kind | Out-Null
        Write-Host "refreshed the installed $kind UI assets for the new version"
      } catch { }
    }
  }
  $outdated = & (Join-Path $InstallDir 'nexuscode.exe') plugin outdated 2>$null
  if ($outdated -and ($outdated -notmatch 'all plugins up to date')) {
    try {
      & (Join-Path $InstallDir 'nexuscode.exe') plugin update | Out-Null
      Write-Host 'updated outdated hub plugins'
    } catch { }
  }
}

$sessionPath = $env:Path
if (($sessionPath -split ';') -notcontains $InstallDir) {
  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (-not $userPath) { $userPath = '' }
  if (($userPath -split ';') -notcontains $InstallDir) {
    [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ';' + $InstallDir), 'User')
    Write-Host "added $InstallDir to your user PATH"
  }
  Write-Host 'note: open a NEW terminal window so the updated PATH takes effect.'
}

Write-Host "installed: $verOut -> $InstallDir\nexuscode.exe"
Write-Host 'next steps:'
Write-Host '    nexuscode                    interactive TUI (built-in default)'
Write-Host '    nexuscode tui --fullscreen   fullscreen TUI  (built-in default)'
Write-Host '    nexuscode installui web      web UI          (then: nexuscode web)'
Write-Host '    nexuscode installui gui      GUI             (then: nexuscode gui)'
