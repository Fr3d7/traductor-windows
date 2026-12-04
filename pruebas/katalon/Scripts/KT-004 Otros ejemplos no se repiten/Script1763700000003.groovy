import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// «Otros ejemplos» trae una tanda nueva que no repite ninguna oración anterior.
A.abrirListo()
A.traducir("I'm looking forward to it")
A.esperarEjemplos(4)
WebUI.click(A.css('#moreBtn'))
A.esperar("return !document.querySelector('#exLoad') && document.querySelectorAll('.card.old').length >= 4", 30)
assert WebUI.executeJavaScript('''const t = s => [...document.querySelectorAll(s)].map(e => e.textContent);
  const nuevos = t('.card:not(.old) .line.en p'), viejos = t('.card.old .line.en p');
  return nuevos.length === 4 && nuevos.every(x => !viejos.includes(x))''', null)
WebUI.verifyElementPresent(A.css('.batch'), 5)
WebUI.closeBrowser()
