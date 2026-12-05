@echo off
setlocal EnableExtensions

rem nexuscode installer (Windows 10 or newer)
rem Checks prerequisites, downloads the latest release binary for your CPU,
rem verifies its SHA-256 checksum and installs it into %LOCALAPPDATA%\Programs\nexuscode
rem (that directory is added to your user PATH).
rem
rem Environment overrides:
rem   NEXUSCODE_VERSION       release tag to install (default: latest)
rem   NEXUSCODE_INSTALL_DIR   install directory
rem   NEXUSCODE_REPO          GitHub slug (default: SeedHosein/nexuscode)

set "REPO=%NEXUSCODE_REPO%"
if "%REPO%"=="" set "REPO=SeedHosein/nexuscode"
set "INSTALL_DIR=%NEXUSCODE_INSTALL_DIR%"
if "%INSTALL_DIR%"=="" set "INSTALL_DIR=%LOCALAPPDATA%\Programs\nexuscode"
set "VERSION=%NEXUSCODE_VERSION%"

echo ==^> checking prerequisites

where powershell >nul 2>nul
if errorlevel 1 (
  echo error: Windows PowerShell is required but was not found on PATH.
  echo        PowerShell ships with every supported Windows version.
  echo        Re-run this script from a normal cmd.exe window.
  exit /b 1
)

set "ARCH=%PROCESSOR_ARCHITECTURE%"
if /i "%ARCH%"=="AMD64" (set "GOARCH=amd64") else (if /i "%ARCH%"=="ARM64" (set "GOARCH=arm64") else (
  echo error: unsupported CPU architecture "%ARCH%".
  echo        Release builds are published for Windows amd64 and arm64 only.
  echo        All assets: https://github.com/%REPO%/releases
  exit /b 1
))

if "%VERSION%"=="" (
  echo ==^> resolving the latest release from GitHub
  for /f "usebackq delims=" %%v in (`powershell -NoProfile -Command "try { (Invoke-RestMethod 'https://api.github.com/repos/%REPO%/releases/latest').tag_name } catch { exit 1 }"`) do set "VERSION=%%v"
)
if "%VERSION%"=="" (
  echo error: could not resolve the latest release from the GitHub API.
  echo        Possible causes: no network, a proxy blocks GitHub, or rate limiting.
  echo        Fix: pin a version explicitly:
  echo          set NEXUSCODE_VERSION=v1.6.0
  echo          install.cmd
  exit /b 1
)

set "ASSET=nexuscode-%VERSION%-windows-%GOARCH%.exe"
set "URL=https://github.com/%REPO%/releases/download/%VERSION%/%ASSET%"
set "TMPBIN=%TEMP%\%ASSET%"
set "TMPSUMS=%TEMP%\nexuscode-SHA256SUMS.txt"

echo ==^> downloading %ASSET%
powershell -NoProfile -Command "[Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12; try { Invoke-WebRequest '%URL%' -OutFile '%TMPBIN%' -UseBasicParsing; exit 0 } catch { Write-Host ('error: ' + $_.Exception.Message); exit 1 }"
if errorlevel 1 (
  echo error: download failed: %URL%
  echo        Does this release exist? https://github.com/%REPO%/releases
  del /q "%TMPBIN%" 2>nul
  exit /b 1
)

echo ==^> verifying checksum
powershell -NoProfile -Command "[Net.ServicePointManager]::SecurityProtocol=[Net.SecurityProtocolType]::Tls12; try { Invoke-WebRequest 'https://github.com/%REPO%/releases/download/%VERSION%/SHA256SUMS' -OutFile '%TMPSUMS%' -UseBasicParsing } catch { exit 0 }; $want=Select-String -Path '%TMPSUMS%' -Pattern '%ASSET%' | Select-Object -First 1 | ForEach-Object { ($_ -split '\s+')[0] }; if(-not $want){ exit 0 }; $got=(Get-FileHash '%TMPBIN%' -Algorithm SHA256).Hash.ToLower(); if($want.ToLower() -ne $got){ Write-Host ('expected: ' + $want); Write-Host ('actual:   ' + $got); exit 3 }; Write-Host ('checksum verified (' + $got + ')')"
if errorlevel 3 (
  echo error: SHA-256 checksum mismatch — the download is corrupted or tampered with. Aborting.
  del /q "%TMPBIN%" "%TMPSUMS%" 2>nul
  exit /b 1
)

echo ==^> installing to %INSTALL_DIR%
if not exist "%INSTALL_DIR%" mkdir "%INSTALL_DIR%" 2>nul
if not exist "%INSTALL_DIR%" (
  echo error: cannot create %INSTALL_DIR% — check permissions, or choose another location:
  echo          set NEXUSCODE_INSTALL_DIR=C:\Users\you\bin
  echo          install.cmd
  del /q "%TMPBIN%" 2>nul
  exit /b 1
)
move /y "%TMPBIN%" "%INSTALL_DIR%\nexuscode.exe" >nul
if errorlevel 1 (
  echo error: cannot write %INSTALL_DIR%\nexuscode.exe — is the file locked or the folder read-only?
  del /q "%TMPBIN%" 2>nul
  exit /b 1
)
del /q "%TMPSUMS%" 2>nul

"%INSTALL_DIR%\nexuscode.exe" version >nul 2>nul
if errorlevel 1 (
  echo error: %INSTALL_DIR%\nexuscode.exe does not run on this machine.
  echo        The asset may not match your CPU. All assets for this release:
  echo        https://github.com/%REPO%/releases/tag/%VERSION%
  exit /b 1
)

echo %PATH% | find /i "%INSTALL_DIR%" >nul
if errorlevel 1 (
  powershell -NoProfile -Command "$p=[Environment]::GetEnvironmentVariable('Path','User'); if(-not $p){$p=''}; if(($p -split ';') -notcontains '%INSTALL_DIR%'){ [Environment]::SetEnvironmentVariable('Path', ($p.TrimEnd(';') + ';%INSTALL_DIR%'), 'User'); Write-Host ('added ' + '%INSTALL_DIR%' + ' to your user PATH') }"
  echo note: open a NEW terminal window so the updated PATH takes effect.
)

for /f "usebackq delims=" %%v in (`"%INSTALL_DIR%\nexuscode.exe" version`) do set "BUILD=%%v"
echo installed: %BUILD% -^> %INSTALL_DIR%\nexuscode.exe
echo next steps:
echo     nexuscode                    interactive TUI (built-in default)
echo     nexuscode tui --fullscreen   fullscreen TUI  (built-in default)
echo     nexuscode installui web      web UI          (then: nexuscode web)
echo     nexuscode installui gui      GUI             (then: nexuscode gui)
endlocal
