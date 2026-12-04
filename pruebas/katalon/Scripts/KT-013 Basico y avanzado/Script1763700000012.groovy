import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Al traducir, muestra la forma de libro y cómo lo dicen los nativos de EE. UU.
A.abrirListo()
A.traducir('Tengo muchas ganas de verte este fin de semana')
A.esperar("return !!document.querySelector('.niv-t .niv-c.a p') && !document.querySelector('#nivBody [role=status]')", 25)
WebUI.verifyElementText(A.css('.niv-c.b p'), 'I really want to see you this weekend.')
A.esperar("return document.querySelector('.niv-c.a p').textContent.includes('wait to see you')", 5)
A.esperar("return document.querySelector('#nivSec .niv-h.a').textContent.includes('EE. UU.')", 5)
WebUI.closeBrowser()
