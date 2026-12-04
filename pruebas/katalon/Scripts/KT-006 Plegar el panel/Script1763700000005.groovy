import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// El panel izquierdo se pliega y se abre con el botón y con Ctrl + B.
A.abrirListo()
WebUI.click(A.css('#sideToggle'))
A.esperar("return document.querySelector('#side').getBoundingClientRect().width < 80", 5)
WebUI.verifyElementAttributeValue(A.css('#sideToggle'), 'aria-label', 'Abrir el panel', 5)
WebUI.sendKeys(A.css('#src'), Keys.chord(Keys.CONTROL, 'b'))
A.esperar("return document.querySelector('#side').getBoundingClientRect().width > 250", 5)
WebUI.verifyElementAttributeValue(A.css('#sideToggle'), 'aria-label', 'Plegar el panel', 5)
WebUI.closeBrowser()
