@echo off
rem Corre todas las suites que tengas instaladas y arma el reporte: pruebas\reporte\reporte.html
rem Necesitas Python 3 con:  pip install -r pruebas\requisitos.txt   y   python -m playwright install msedge
rem Opcional: Go 1.24 y Node 20 (caja blanca), Cypress (npm install en pruebas\cypress), Katalon (katalonc).
rem Appium va aparte porque maneja la ventana real: pruebas\ejecutar_appium.bat
setlocal
set "P=%~dp0"
set "SRC=%~dp0.."
set "R=%~dp0resultados"
if not exist "%R%" mkdir "%R%"

where go >nul 2>nul
if errorlevel 1 (echo [omitido] Go no esta instalado: sin caja blanca de Go.) else (pushd "%SRC%" & go test -count=1 -json . > "%R%\go.json" & popd)
where node >nul 2>nul
if errorlevel 1 (echo [omitido] Node no esta instalado: sin caja blanca de JavaScript.) else (node --test --test-reporter=junit --test-reporter-destination="%R%\js.xml" "%P%caja_blanca\js\core.test.mjs" >nul)
python -m pytest "%P%caja_gris" -q --junitxml="%R%\api.xml"
python -m pytest "%P%caja_negra\playwright" -q --junitxml="%R%\playwright.xml"

rem Selenium, Cypress y Katalon usan el entorno de pruebas sin ventana (puerto 47900)
call "%P%windows\iniciar_entorno_pruebas.bat" || goto :reporte
python -c "import selenium" 2>nul
if errorlevel 1 (echo [omitido] Selenium no esta instalado.) else (python -m pytest "%P%selenium" -q --junitxml="%R%\selenium.xml")
if exist "%P%cypress\node_modules\.bin\cypress.cmd" (
  pushd "%P%cypress"
  call npx cypress run --browser edge --reporter junit --reporter-options "mochaFile=%R%\cypress-[hash].xml"
  popd
) else echo [omitido] Cypress: corre "npm install" en pruebas\cypress
where katalonc >nul 2>nul
if not errorlevel 1 (
  katalonc -noSplash -runMode=console -projectPath="%P%katalon\Traductor.prj" -testSuitePath="Test Suites/Suite Traductor" -browserType="Edge Chromium" -retry=0
  python -c "import glob,os,shutil; f=sorted(glob.glob(r'%P%katalon\Reports\**\JUnit_Report.xml',recursive=True),key=os.path.getmtime); f and shutil.copy(f[-1], r'%R%\katalon.xml')"
) else echo [omitido] Katalon: abre pruebas\katalon en Katalon Studio o instala katalonc.
call "%P%windows\detener_entorno_pruebas.bat"

:reporte
python "%P%reporte\generar_reporte.py" --resultados "%R%" --entorno "Windows"
start "" "%P%reporte\reporte.html"
endlocal
