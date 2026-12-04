import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Cada traducción trae 4 ejemplos completos con contexto, modo y tipo de gramática.
A.abrirListo()
A.traducir("I'm looking forward to it")
A.esperarEjemplos(4)
assert WebUI.executeJavaScript("return document.querySelectorAll('.card:not(.skel):not(.old)').length", null) == 4
assert WebUI.executeJavaScript('''return [...document.querySelectorAll('.card:not(.skel):not(.old)')].every(c =>
  ['.c-ctx', '.c-mode', '.c-gram', '.line.en p', '.line.es p', '.why'].every(s => c.querySelector(s) && c.querySelector(s).textContent.trim()))''', null)
WebUI.closeBrowser()
