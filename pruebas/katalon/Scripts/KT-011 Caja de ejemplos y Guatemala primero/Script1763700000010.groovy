import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// La caja de ejemplos llega al borde de abajo y Guatemala es la primera variante del español.
A.abrirListo()
A.esperar("const r = document.querySelector('#exSec').getBoundingClientRect(); return Math.abs(r.bottom - (innerHeight - 14)) <= 2 || r.bottom > innerHeight", 10)
WebUI.click(A.css('#setBtn'))
WebUI.verifyElementText(A.css(".seg[data-pref='varEs'] button:first-child"), 'Guatemala')
WebUI.closeBrowser()
