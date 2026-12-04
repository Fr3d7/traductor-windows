import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Cada traducción queda en el panel izquierdo y se puede buscar.
A.abrirListo()
A.traducir("I'm looking forward to it")
A.traducir('Tengo muchas ganas de verte este fin de semana')
assert WebUI.executeJavaScript("return document.querySelectorAll('#list .item').length", null) >= 2
WebUI.setText(A.css('#q'), 'fin de semana')
assert WebUI.executeJavaScript("return [...document.querySelectorAll('#list .item .tx')].every(e => e.textContent.includes('fin de semana'))", null)
WebUI.setText(A.css('#q'), 'zzzz-nada')
WebUI.verifyElementText(A.css('#list .none'), 'Sin resultados')
WebUI.closeBrowser()
