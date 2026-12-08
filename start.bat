@echo off
setlocal
title BobTorrent
cd /d "%~dp0"

REM BobTorrent launcher.
REM
REM The repo is a cmd/ layout (there is NO root Go package), so this builds the
REM real binaries and starts the two runtime pieces the dashboard needs:
REM   1) lattice-go   - the chain/economy backend. The supernode's reverse proxy
REM                     (/proposals /nfts /swaps /anchors /blocks /peers
REM                     /persistence/* ...) forwards here, so without it the
REM                     dashboard's Lattice State panels render empty.
REM   2) supernode-go - dashboard + tracker + torrent + HTTP API.
REM
REM Ports (override before running): on this machine :8000/:8001 are owned by
REM bobcoin and :4000 is held by an unrelated python service, so defaults are
REM supernode :8002 and lattice :4002. Set SUPERNODE_PORT / LATTICE_PORT to change.

where go >nul 2>nul
if errorlevel 1 (
    echo [BobTorrent] go not found. Please install it.
    pause
    exit /b 1
)

if not defined SUPERNODE_PORT set SUPERNODE_PORT=8002
if not defined LATTICE_PORT  set LATTICE_PORT=4002

REM Build (idempotent) when the binaries are missing.
if not exist build\lattice-go.exe   call build.bat
if not exist build\supernode-go.exe call build.bat

echo [BobTorrent] Starting lattice-go on :%LATTICE_PORT% (backend) ...
start "bobtorrent-lattice" /min cmd /c "build\lattice-go.exe -port %LATTICE_PORT%"

REM Point the supernode's reverse proxy + chain/economy routes at the lattice.
set BOBTORRENT_LATTICE_URL=http://localhost:%LATTICE_PORT%

echo [BobTorrent] Starting supernode-go on :%SUPERNODE_PORT% (dashboard: http://localhost:%SUPERNODE_PORT%) ...
echo [BobTorrent] Close this window (or Ctrl+C) to stop the supernode; close the
echo [BobTorrent] "bobtorrent-lattice" window to stop the backend.
build\supernode-go.exe -port %SUPERNODE_PORT%

endlocal
