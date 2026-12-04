import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Traduce una frase en inglés, detecta el idioma y muestra la traducción natural en español.
A.abrirListo()
A.traducir("I'm looking forward to it")
A.textoEs('.trans', 'Tengo muchas ganas de que llegue.')
WebUI.verifyElementText(A.css('#srcLangTx'), 'Inglés · detectado')
WebUI.verifyElementText(A.css('#tgtLangTx'), 'Español')
WebUI.closeBrowser()
