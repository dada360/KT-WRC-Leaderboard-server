@echo off
setlocal

set "ROOT_DIR=%~dp0"
set "OUTPUT=%ROOT_DIR%wrclushu.exe"

if "%GOPROXY%"=="" (
    set "GOPROXY=https://goproxy.cn,direct"
)

echo Building wrclushu...
pushd "%ROOT_DIR%"
go build -o "%OUTPUT%" .\cmd\wrclushu
if errorlevel 1 (
    popd
    echo.
    echo Build failed.
    exit /b 1
)
popd

echo.
echo Build finished: %OUTPUT%
endlocal
