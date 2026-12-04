import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// El fondo es la foto del día de la NASA y su explicación se puede traducir.
A.abrirListo()
A.esperar("return document.querySelector('#wall').classList.contains('on')", 20)
assert WebUI.executeJavaScript("return getComputedStyle(document.querySelector('#wallImg')).backgroundImage", null).contains('/api/nasa/imagen')
WebUI.verifyElementText(A.css('#nasaTitle'), 'Nebulosa de prueba')
WebUI.click(A.css('#nasaCap'))
WebUI.waitForElementVisible(A.css('#nasaDlg'), 5)
WebUI.verifyElementVisible(A.css('#nasaDlg'))
WebUI.verifyMatch(WebUI.getText(A.css('#nasaMeta')), '.*© Observatorio de Prueba.*', true)
WebUI.click(A.css('#nasaTr'))
A.esperar("return document.querySelector('#src').value.startsWith('This colorful nebula')", 20)
WebUI.closeBrowser()
