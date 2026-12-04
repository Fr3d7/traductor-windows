@echo off
rem Arranca los servicios simulados y una copia del Traductor en modo de pruebas (puerto 47900).
rem   iniciar_entorno_pruebas.bat            sin ventana: Selenium, Cypress y Katalon abren su propio navegador
rem   iniciar_entorno_pruebas.bat ventana    con la ventana de la app: Appium la maneja como lo haria una persona
rem Tu Traductor normal y tus datos no se tocan: las pruebas usan otra carpeta, otra copia y otro puerto.
setlocal
set "RAIZ=%~dp0..\.."
if not exist "%RAIZ%\Traductor.exe" if exist "%RAIZ%\..\Traductor.exe" set "RAIZ=%RAIZ%\.."
set "TRADUCTOR_HOME=%TEMP%\traductor-pruebas"
call "%~dp0detener_entorno_pruebas.bat" >nul
if exist "%TRADUCTOR_HOME%" rmdir /s /q "%TRADUCTOR_HOME%"
mkdir "%TRADUCTOR_HOME%" 2>nul
copy /y "%RAIZ%\Traductor.exe" "%TRADUCTOR_HOME%\Traductor-pruebas.exe" >nul || (echo No encontre Traductor.exe en %RAIZ% & exit /b 1)

set TRADUCTOR_PORT=47900
set TRADUCTOR_API_BASE=http://127.0.0.1:9911
set TRADUCTOR_NASA_BASE=http://127.0.0.1:9911
set TRADUCTOR_GITHUB_BASE=http://127.0.0.1:9911
set TRADUCTOR_REGISTRY_BASE=http://127.0.0.1:9911
set TRADUCTOR_TIME_HTTP=http://127.0.0.1:9911/cdn-cgi/trace
set TRADUCTOR_NTP_SERVERS=127.0.0.1:12300
rem el Ollama real de tu PC no se toca: las pruebas usan el simulado
set TRADUCTOR_BUSCAR_OLLAMA=0
set TRADUCTOR_DISCO_LIBRE=500000000000
set OLLAMA_HOST=127.0.0.1:9912
set TRADUCTOR_OLLAMA_NUBE=http://127.0.0.1:9913
set OLLAMA_API_KEY=

set "PY=python"
where python >nul 2>nul || set "PY=py -3"
start "Servicios simulados" /min %PY% "%~dp0..\comun\mock_servicios.py"
powershell -NoProfile -Command "for($i=0;$i -lt 60;$i++){try{Invoke-WebRequest -UseBasicParsing http://127.0.0.1:9911/_control/estado | Out-Null; exit 0}catch{Start-Sleep -Milliseconds 250}}; exit 1"
if errorlevel 1 (echo No arrancaron los servicios simulados. Instala Python 3 desde python.org y vuelve a intentar. & exit /b 1)

if /i "%~1"=="ventana" (
  start "" "%TRADUCTOR_HOME%\Traductor-pruebas.exe"
) else (
  set TRADUCTOR_NO_BROWSER=1
  set TRADUCTOR_NO_EXIT=1
  start "" "%TRADUCTOR_HOME%\Traductor-pruebas.exe"
)
powershell -NoProfile -Command "for($i=0;$i -lt 60;$i++){try{Invoke-WebRequest -UseBasicParsing http://127.0.0.1:47900/api/ping | Out-Null; exit 0}catch{Start-Sleep -Milliseconds 250}}; exit 1"
if errorlevel 1 (echo El Traductor de pruebas no respondio en el puerto 47900. & exit /b 1)
echo Entorno de pruebas listo: http://127.0.0.1:47900/
endlocal
