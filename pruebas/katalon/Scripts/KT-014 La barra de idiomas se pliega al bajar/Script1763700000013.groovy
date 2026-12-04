import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Al bajar, la barra de idiomas se pliega para no tapar lo que lees; al subir, vuelve.
A.abrirListo()
WebUI.setViewPortSize(1180, 720)
A.traducir('Tengo muchas ganas de verte este fin de semana')
A.esperar("return !!document.querySelector('.niv-t .niv-c.a p') && !document.querySelector('#nivBody [role=status]')", 25)
A.esperarEjemplos()
WebUI.executeJavaScript("const m = document.querySelector('#main'); m.dispatchEvent(new WheelEvent('wheel', {bubbles: true, deltaY: 400})); m.scrollTop += 400", null)
A.esperar("return getComputedStyle(document.querySelector('#topBar')).visibility === 'hidden'", 5)
WebUI.executeJavaScript("const m = document.querySelector('#main'); m.dispatchEvent(new WheelEvent('wheel', {bubbles: true, deltaY: -120})); m.scrollTop -= 120", null)
A.esperar("return getComputedStyle(document.querySelector('#topBar')).visibility === 'visible'", 5)
WebUI.closeBrowser()
