@echo off
rem ============================================================
rem TssLauncher build script (HTTP + WebSocket, browser UI)
rem Steps: npm install -> vite build -> verify dist -> go build
rem        -> deploy. Frontend source: frontend/src (Vue3+Vite).
rem The web page header shows the injected build timestamp.
rem ============================================================
setlocal enabledelayedexpansion
cd /d "%~dp0"
set GOWORK=off

for /f %%i in ('powershell -NoProfile -Command "Get-Date -Format yyyy-MM-dd_HH-mm-ss"') do set STAMP=%%i
set LDFLAGS=-X main.buildTime=%STAMP%
echo [build %STAMP%]

where go >nul 2>nul || (echo [FAIL] go not on PATH & goto :fail)

echo [1/5] npm install (frontend deps) ...
pushd frontend
where npm >nul 2>nul || set "PATH=%PATH%;C:\Program Files\nodejs"
call npm install --no-audit --no-fund
if errorlevel 1 (popd & echo [FAIL] npm install & goto :fail)

echo [2/5] vite build (Vue3 compile) ...
call npm run build
if errorlevel 1 (popd & echo [FAIL] vite build & goto :fail)
popd

echo [3/5] verify dist ...
if not exist "frontend\dist\index.html" (echo [FAIL] dist\index.html missing & goto :fail)
dir /b "frontend\dist\assets\*.js" 2>nul | findstr /r ".*" >nul || (
  echo [FAIL] dist assets empty & goto :fail)

echo [4/5] go build ...
go build -ldflags "%LDFLAGS%" -o build\bin\TssLauncher.exe .
if errorlevel 1 goto :fail
go build -tags "desktop,production" -o TssLauncherConsole.exe .
if errorlevel 1 goto :fail
if not exist "build\bin\TssLauncher.exe" (echo [FAIL] exe missing & goto :fail)

echo [5/5] deploy ...
copy /Y "build\bin\TssLauncher.exe" "TssLauncher.exe" >nul || goto :fail
copy /Y "build\bin\TssLauncher.exe" "%LOCALAPPDATA%\TssLauncher\TssLauncher.exe" >nul 2>nul
copy /Y "build\bin\TssLauncher.exe" "Q:\TssLauncherTest\TssLauncher.exe" >nul 2>nul
copy /Y "build\windows\icon.ico" "%LOCALAPPDATA%\TssLauncher\icon.ico" >nul 2>nul

echo.
echo BUILD OK  -  build %STAMP%
goto :eof

:fail
echo.
echo BUILD FAILED - see output above.
exit /b 1
