@echo off
rem Detiene la copia de pruebas del Traductor y los servicios simulados (no toca tu Traductor normal).
taskkill /im Traductor-pruebas.exe /f >nul 2>&1
for /f "tokens=5" %%p in ('netstat -ano ^| findstr /r /c:"127.0.0.1:9911 .*LISTENING"') do taskkill /pid %%p /f >nul 2>&1
echo Entorno de pruebas detenido.
