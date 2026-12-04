@echo off
rem Pruebas de Appium sobre la ventana real del Traductor.
rem Antes: Modo de desarrollador activo, WinAppDriver 1.2.1 instalado y "appium" corriendo en otra ventana.
setlocal
set "P=%~dp0"
set "R=%~dp0resultados"
if not exist "%R%" mkdir "%R%"
call "%P%windows\iniciar_entorno_pruebas.bat" ventana || exit /b 1
python -m pytest "%P%appium" -v --junitxml="%R%\appium.xml"
call "%P%windows\detener_entorno_pruebas.bat"
python "%P%reporte\generar_reporte.py" --resultados "%R%" --entorno "Windows"
endlocal
