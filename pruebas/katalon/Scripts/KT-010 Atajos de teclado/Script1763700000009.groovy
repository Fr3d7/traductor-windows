import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Ctrl + Enter traduce y Alt + N empieza una traducción nueva.
A.abrirListo()
WebUI.click(A.css('#newBtn'))
WebUI.setText(A.css('#src'), "I'm looking forward to it")
WebUI.sendKeys(A.css('#src'), Keys.chord(Keys.CONTROL, Keys.ENTER))
A.esperar("const t = document.querySelector('.trans'); return !!t && !t.querySelector('.caret') && t.textContent.includes('ganas')", 20)
WebUI.sendKeys(A.css('#src'), Keys.chord(Keys.ALT, 'n'))
A.esperar("return document.querySelector('#src').value === '' && !document.querySelector('#list .item.cur')", 5)
WebUI.closeBrowser()
