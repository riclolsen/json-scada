@echo off
rem Starts the optional n8n runtime (install or update it with update_n8n_runtime.ps1) for the
rem JSON-SCADA /n8n/ proxy. Run it under the Windows account that owns the workflows (%USERPROFILE%\.n8n).
setlocal EnableExtensions DisableDelayedExpansion
set "NODE_DIR=%~dp0nodejs-runtime"
set "CLI=%~dp0n8n-runtime\node_modules\n8n\bin\n8n"
set "PATH=%NODE_DIR%;%PATH%"

if not exist "%NODE_DIR%\node.exe" (
  echo The bundled Node.js runtime is required in "%NODE_DIR%".
  exit /b 1
)
if not exist "%CLI%" (
  echo Install n8n first: powershell -ExecutionPolicy Bypass -File "%~dp0update_n8n_runtime.ps1"
  exit /b 1
)
set "N8N_LISTEN_ADDRESS=127.0.0.1"
set "N8N_PORT=5678"
set "N8N_PATH=/n8n/"
if not defined N8N_EDITOR_BASE_URL set "N8N_EDITOR_BASE_URL=http://localhost/n8n/"
echo Open /n8n/ in the JSON-SCADA web UI.
"%NODE_DIR%\node.exe" "%CLI%" start
exit /b %errorlevel%
