# nexuscode web+GUI installer (Windows) - PowerShell edition
# Downloads and runs the base installer (install.ps1), then registers both
# optional surfaces with `nexuscode installui web gui`.

$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$Repo = if ($env:NEXUSCODE_REPO) { $env:NEXUSCODE_REPO } else { 'SeedHosein/nexuscode' }
$Base = if ($env:NEXUSCODE_INSTALL_BASE) { $env:NEXUSCODE_INSTALL_BASE } else { "https://raw.githubusercontent.com/$Repo/main" }
$UiKinds = @('web', 'gui')

$TmpInstall = Join-Path $env:TEMP 'nexuscode-base-install.ps1'
Write-Host '==> downloading the base installer'
try {
  Invoke-WebRequest "$Base/install.ps1" -OutFile $TmpInstall -UseBasicParsing
} catch {
  Write-Host "error: could not download $Base/install.ps1"
  Write-Host '       Check your network, or run the base install manually first:'
  Write-Host '         .\install.ps1'
  Write-Host '         nexuscode installui web gui'
  exit 1
}

Write-Host '==> running the base installer (prerequisite checks + binary install)'
& $TmpInstall
if ($LASTEXITCODE -ne 0) {
  Write-Host 'error: the base installer failed - fix the issue above and re-run.'
  exit 1
}

$Bindir = if ($env:NEXUSCODE_INSTALL_DIR) { $env:NEXUSCODE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\nexuscode' }
$Bin = Join-Path $Bindir 'nexuscode.exe'
if (-not (Test-Path $Bin)) {
  Write-Host "error: the base installer finished but $Bin was not found."
  Write-Host '       If you installed somewhere else, set NEXUSCODE_INSTALL_DIR and re-run.'
  exit 1
}

Write-Host "==> installing the $($UiKinds -join ' ') UIs"
& $Bin installui @UiKinds
if ($LASTEXITCODE -ne 0) {
  Write-Host "error: installui $($UiKinds -join ' ') failed - see the message above."
  exit 1
}

Write-Host 'done - open a NEW terminal window, then launch:'
Write-Host '    nexuscode web'
Write-Host '    nexuscode gui'
Write-Host 'note: the GUI window needs a Chromium-family browser (Chrome, Edge, Chromium,'
Write-Host '       Brave or Vivaldi); without one it falls back to the default browser.'
Write-Host 'remove anytime with: nexuscode uninstallui web gui'
