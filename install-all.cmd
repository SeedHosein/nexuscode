@echo off
setlocal EnableExtensions

rem nexuscode web+GUI installer (Windows) - pure cmd.exe (curl.exe required)
rem Downloads and runs the base installer (install.cmd), then registers both
rem optional surfaces with `nexuscode installui web gui`.

set "REPO=%NEXUSCODE_REPO%"
if "%REPO%"=="" set "REPO=SeedHosein/nexuscode"
set "BASE=%NEXUSCODE_INSTALL_BASE%"
if "%BASE%"=="" set "BASE=https://raw.githubusercontent.com/%REPO%/main"
set "UI_KINDS=web gui"

where curl >nul 2>nul
if errorlevel 1 (
  echo error: curl.exe is required but was not found on PATH.
  echo        curl ships with Windows 10 1803+ and Windows 11.
  exit /b 1
)

set "TMPINSTALL=%TEMP%\nexuscode-base-install.cmd"
echo ==^> downloading the base installer
curl -fsSL --retry 3 -o "%TMPINSTALL%" "%BASE%/install.cmd"
if errorlevel 1 (
  echo error: could not download %BASE%/install.cmd
  echo        Check your network, or run the base install manually first:
  echo          install.cmd
  echo          nexuscode installui %UI_KINDS%
  exit /b 1
)

echo ==^> running the base installer (prerequisite checks + binary install)
call "%TMPINSTALL%"
if errorlevel 1 (
  echo error: the base installer failed - fix the issue above and re-run.
  exit /b 1
)

set "BINDIR=%NEXUSCODE_INSTALL_DIR%"
if "%BINDIR%"=="" set "BINDIR=%LOCALAPPDATA%\Programs\nexuscode"
set "BIN=%BINDIR%\nexuscode.exe"
if not exist "%BIN%" (
  echo error: the base installer finished but %BIN% was not found.
  echo        If you installed somewhere else, set NEXUSCODE_INSTALL_DIR and re-run.
  exit /b 1
)

echo ==^> installing the %UI_KINDS% UIs
"%BIN%" installui %UI_KINDS%
if errorlevel 1 (
  echo error: installui %UI_KINDS% failed - see the message above.
  exit /b 1
)

echo done - open a NEW terminal window, then launch:
echo     nexuscode web
echo     nexuscode gui
echo note: the GUI window needs a Chromium-family browser (Chrome, Edge, Chromium,
echo       Brave or Vivaldi); without one it falls back to the default browser.
echo remove anytime with: nexuscode uninstallui %UI_KINDS%
endlocal
exit /b 0
