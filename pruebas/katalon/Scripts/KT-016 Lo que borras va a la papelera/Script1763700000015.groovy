import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Borrar una traducción la manda a la papelera; desde ahí se restaura.
def tok = (A.http(GlobalVariable.URL) =~ /name="app-token" content="([^"]+)"/)[0][1]
A.http(GlobalVariable.URL + 'api/sesiones', 'DELETE', null, tok)     // empieza sin traducciones guardadas
A.abrirListo()
A.traducir("I'm looking forward to it")
A.traducir('Tengo muchas ganas de verte este fin de semana')
A.esperar("return document.querySelectorAll('#list .item').length >= 2", 10)
WebUI.executeJavaScript("document.querySelector('#list .item .del').click()", null)
A.esperar("return !document.querySelector('#papN').hidden", 5)
WebUI.click(A.css('#papBtn'))
A.esperar("return document.querySelectorAll('.pap-item').length >= 1", 5)
WebUI.click(A.css('.pap-item'))
A.esperar("return document.querySelector('#papSelTx').textContent === '1 seleccionada'", 5)
WebUI.click(A.css('#papRest'))
A.esperar("return document.querySelector('#papN').hidden", 5)
WebUI.closeBrowser()
