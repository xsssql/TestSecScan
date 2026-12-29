@echo off
rem Restore Medium integrity label on the whole workspace tree (Q:\code\go\TestSecScan).
rem Why: an exe started from a Low-labelled tree runs at Low integrity, so it cannot
rem write anywhere outside that tree (EPERM "permission denied" on every save).
rem Seen twice: WebView2 creation fails with 0x800700AA; GUI (electron.exe under
rem TestSecScanGui\node_modules) cannot save files (2026-12-26).
rem Run as Administrator if access is denied. Takes a few minutes (node_modules included).
icacls "%~dp0..\.." /setintegritylevel "(OI)(CI)M" /T /C
pause
