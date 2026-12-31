@echo off
setlocal
cd /d "%~dp0"
if not exist "Runtime\python.exe" (
 echo Complete Runtime is missing. Extract the full portable release first.
 pause
 exit /b 1
)
echo Close FormatWheel before proceeding.
"Runtime\python.exe" "Runtime\install_heic.py"
pause
