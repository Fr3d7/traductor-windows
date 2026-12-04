import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// La esquina superior derecha muestra la hora atómica y explica qué tan desfasada está la PC.
A.abrirListo()
A.esperar('''return /^\\d{2}:\\d{2}:\\d{2}$/.test(document.querySelector('#clkTime').textContent) && document.querySelector('#clkDot').classList.contains('ok')''', 20)
WebUI.click(A.css('#clockBtn'))
WebUI.waitForElementVisible(A.css('#clockPop'), 5)
WebUI.verifyElementVisible(A.css('#clockPop'))
WebUI.verifyMatch(WebUI.getText(A.css('#cpPrec')), '^Excelente.*', true)
WebUI.verifyElementText(A.css('#cpOff'), 'va 1.500 s atrasado')
WebUI.verifyMatch(WebUI.getText(A.css('#cpMs')), '^\\.\\d{3}$', true)
WebUI.closeBrowser()
