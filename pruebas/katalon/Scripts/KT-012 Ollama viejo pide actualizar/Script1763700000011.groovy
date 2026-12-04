import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Con un Ollama demasiado viejo para el modelo, avisa antes de descargar y ofrece bajar Ollama nuevo.
A.abrirListo([setupDone: false], [installed: [:], ollama_version: '0.5.7'])
A.esperar("const b = document.querySelector('#olQuick'); return !!b && b.offsetParent !== null", 15)
WebUI.click(A.css('#olQuick'))
A.esperar("const e = document.querySelector('#pullErr'); return !!e && !e.hidden", 10)
WebUI.verifyElementText(A.css('#pullErrTit'), 'Tu Ollama necesita actualizarse')
A.esperar("return document.querySelector('#pullErrBtns').textContent.includes('Descargar Ollama nuevo')", 5)
A.estadoMock([ollama_version: '0.40.14'])
WebUI.closeBrowser()
