@echo off
setlocal EnableExtensions

rem nexuscode installer (Windows 10 1803 or newer) - pure cmd.exe
rem No PowerShell needed: downloads with curl.exe, verifies with certutil.exe.
rem Both ship with Windows 10 (1803+) and Windows 11.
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

where curl >nul 2>nul
if errorlevel 1 (
  echo error: curl.exe is required but was not found on PATH.
  echo        curl ships with Windows 10 1803+ and Windows 11.
  echo        On older systems use the PowerShell installer instead:
  echo          powershell -NoProfile -ExecutionPolicy Bypass -File install.ps1
  exit /b 1
)
where certutil >nul 2>nul
if errorlevel 1 (
  echo error: certutil.exe is required but was not found on PATH.
  echo        certutil ships with every supported Windows version.
  exit /b 1
)

set "ARCH=%PROCESSOR_ARCHITECTURE%"
if /i "%ARCH%"=="AMD64" (set "GOARCH=amd64") else (if /i "%ARCH%"=="ARM64" (set "GOARCH=arm64") else (
  echo error: unsupported CPU architecture "%ARCH%".
  echo        Release builds are published for Windows amd64 and arm64 only.
  echo        All assets: https://github.com/%REPO%/releases
  exit /b 1
))

if not "%VERSION%"=="" goto :have_version

echo ==^> resolving the latest release from GitHub
rem /releases/latest redirects to .../releases/tag/<tag>; read the destination
for /f "usebackq delims=" %%L in (`curl -fsS -o NUL -w "%%{redirect_url}" https://github.com/%REPO%/releases/latest`) do set "LOC=%%L"
set "VERSION=%LOC:*/tag/=%"

:have_version
if "%VERSION%"=="" (
  echo error: could not resolve the latest release tag.
  echo        Possible causes: no network, a proxy blocks GitHub, or no releases yet.
  echo        Fix: pin a version explicitly:
  echo          set NEXUSCODE_VERSION=v1.7.3
  echo          install.cmd
  exit /b 1
)

rem --- existing installation: confirm before updating (compatible with 1.6) ---
set "TARGET=%VERSION%"
if "%TARGET:~0,1%"=="v" set "TARGET=%TARGET:~1%"
set "EXISTING="
if exist "%INSTALL_DIR%\nexuscode.exe" set "EXISTING=%INSTALL_DIR%\nexuscode.exe"
if not defined EXISTING (
  for /f "usebackq delims=" %%B in (`where nexuscode 2^>nul`) do if not defined EXISTING set "EXISTING=%%B"
)
if not defined EXISTING goto :install_now
set "INSTALLED="
for /f "usebackq tokens=2" %%V in (`"%EXISTING%" version 2^>nul`) do if not defined INSTALLED set "INSTALLED=%%V"
if defined INSTALLED if "%INSTALLED:~0,1%"=="v" set "INSTALLED=%INSTALLED:~1%"
if defined INSTALLED if /i "%INSTALLED%"=="%TARGET%" if not "%NEXUSCODE_FORCE%"=="1" (
  echo ==^> nexuscode %INSTALLED% is already installed - up to date, nothing to do
  echo     (to reinstall anyway: set NEXUSCODE_FORCE=1, or update in place: nexuscode update^)
  exit /b 0
)
echo ==^> existing install found: nexuscode %INSTALLED% (%EXISTING%)
rem NOTE: the confirm prompt must NOT sit inside a parenthesized block —
rem %ANSWER% would expand at parse time (before set /p runs) and every answer
rem would read as "no". Goto labels keep each line parsed on its own.
if "%NEXUSCODE_FORCE%"=="1" goto :confirmed
if "%NEXUSCODE_ASSUME_YES%"=="1" (
  echo ==^> updating nexuscode %INSTALLED% -^> %TARGET% (assumed yes^)
  goto :confirmed
)
echo update nexuscode %INSTALLED% -^> %TARGET%? [y/N]
set "ANSWER="
set /p ANSWER=
if /i "%ANSWER%"=="y" goto :confirmed
if /i "%ANSWER%"=="yes" goto :confirmed
echo update skipped - nexuscode %INSTALLED% stays installed
exit /b 0
:confirmed
set "WAS_UPDATE=1"

:install_now
set "ASSET=nexuscode-%VERSION%-windows-%GOARCH%.exe"
set "URL=https://github.com/%REPO%/releases/download/%VERSION%/%ASSET%"
set "TMPBIN=%TEMP%\%ASSET%"
set "TMPSUMS=%TEMP%\nexuscode-SHA256SUMS.txt"

echo ==^> downloading %ASSET%
curl -fsSL --retry 3 -o "%TMPBIN%" "%URL%"
if errorlevel 1 (
  echo error: download failed: %URL%
  echo        Does this release exist? https://github.com/%REPO%/releases
  del /q "%TMPBIN%" 2>nul
  exit /b 1
)

echo ==^> verifying checksum
curl -fsSL --retry 3 -o "%TMPSUMS%" "https://github.com/%REPO%/releases/download/%VERSION%/SHA256SUMS"
if errorlevel 1 (
  echo error: could not download SHA256SUMS for %VERSION%.
  del /q "%TMPBIN%" 2>nul
  exit /b 1
)
set "EXPECTED="
for /f "usebackq tokens=1" %%H in (`findstr /c:"%ASSET%" "%TMPSUMS%"`) do if not defined EXPECTED set "EXPECTED=%%H"
if not defined EXPECTED (
  echo error: %ASSET% is not listed in SHA256SUMS - cannot verify the download.
  del /q "%TMPBIN%" "%TMPSUMS%" 2>nul
  exit /b 1
)
set "ACTUAL="
for /f "usebackq skip=1 delims=" %%H in (`certutil -hashfile "%TMPBIN%" SHA256`) do if not defined ACTUAL set "ACTUAL=%%H"
set "ACTUAL=%ACTUAL: =%"
if /i not "%ACTUAL%"=="%EXPECTED%" (
  echo error: SHA-256 checksum mismatch - the download is corrupted or tampered with. Aborting.
  echo        expected: %EXPECTED%
  echo        actual:   %ACTUAL%
  del /q "%TMPBIN%" "%TMPSUMS%" 2>nul
  exit /b 1
)
echo checksum verified: %ACTUAL%
del /q "%TMPSUMS%" 2>nul

echo ==^> installing to %INSTALL_DIR%
if not exist "%INSTALL_DIR%" mkdir "%INSTALL_DIR%" 2>nul
if not exist "%INSTALL_DIR%" (
  echo error: cannot create %INSTALL_DIR% - check permissions, or choose another location:
  echo          set NEXUSCODE_INSTALL_DIR=C:\Users\you\bin
  echo          install.cmd
  del /q "%TMPBIN%" 2>nul
  exit /b 1
)
move /y "%TMPBIN%" "%INSTALL_DIR%\nexuscode.exe" >nul
if errorlevel 1 (
  echo error: cannot write %INSTALL_DIR%\nexuscode.exe - is the file locked or the folder read-only?
  del /q "%TMPBIN%" 2>nul
  exit /b 1
)

"%INSTALL_DIR%\nexuscode.exe" version >nul 2>nul
if errorlevel 1 (
  echo error: %INSTALL_DIR%\nexuscode.exe does not run on this machine.
  echo        The asset may not match your CPU. All assets for this release:
  echo        https://github.com/%REPO%/releases/tag/%VERSION%
  exit /b 1
)

rem --- after an update: refresh installed UI assets and hub plugins -----------
rem The web/GUI dashboards are embedded in the binary, so an update re-writes them.
if defined WAS_UPDATE (
  "%INSTALL_DIR%\nexuscode.exe" ui status 2>nul | findstr /r /c:"^  web *installed" >nul && (
    "%INSTALL_DIR%\nexuscode.exe" installui web >nul 2>nul && echo refreshed the installed web UI assets
  )
  "%INSTALL_DIR%\nexuscode.exe" ui status 2>nul | findstr /r /c:"^  gui *installed" >nul && (
    "%INSTALL_DIR%\nexuscode.exe" installui gui >nul 2>nul && echo refreshed the installed gui UI assets
  )
  "%INSTALL_DIR%\nexuscode.exe" plugin outdated 2>nul | findstr /i /c:"all plugins up to date" >nul || (
    "%INSTALL_DIR%\nexuscode.exe" plugin update >nul 2>nul && echo updated outdated hub plugins
  )
)

echo %PATH% | find /i "%INSTALL_DIR%" >nul
if errorlevel 1 call :add_path "%INSTALL_DIR%"

for /f "usebackq delims=" %%v in (`"%INSTALL_DIR%\nexuscode.exe" version`) do set "BUILD=%%v"
echo installed: %BUILD% -^> %INSTALL_DIR%\nexuscode.exe
echo next steps:
echo     nexuscode                    interactive TUI (built-in default)
echo     nexuscode tui --fullscreen   fullscreen TUI  (built-in default)
echo     nexuscode installui web      web UI          (then: nexuscode web)
echo     nexuscode installui gui      GUI             (then: nexuscode gui)
endlocal
exit /b 0

rem --- append a folder to the user PATH via the registry (pure cmd) -----------
:add_path
set "UPPATH="
for /f "usebackq tokens=2*" %%A in (`reg query "HKCU\Environment" /v Path 2^>nul`) do set "UPPATH=%%B"
if not defined UPPATH (
  setx Path "%~1" >nul
  echo added %~1 to your user PATH
  goto :eof
)
echo %UPPATH% | find /i "%~1" >nul
if not errorlevel 1 goto :eof
rem setx truncates values at 1024 characters - refuse instead of corrupting PATH
if not "%UPPATH:~1000,1%"=="" (
  echo warning: your user PATH is longer than 1000 characters and setx would truncate it.
  echo          add %~1 to your PATH manually, or re-run with install.ps1 which has no such limit.
  goto :eof
)
setx Path "%UPPATH%;%~1" >nul
echo added %~1 to your user PATH
echo note: open a NEW terminal window so the updated PATH takes effect.
goto :eof
