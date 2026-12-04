import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Con servicios externos nuevos (foto y modelo), el botón Actualizar los aplica sin pasos extra.
A.abrirListo()
A.estadoMock([nasa_dia: 2, registry: ['gemma3:4b': 'e' * 64]])
WebUI.click(A.css('#updBtn'))
A.esperarActualizacion()
assert WebUI.executeJavaScript("return [...document.querySelectorAll('#updList li')].some(li => li.textContent.includes('Nueva: Cúmulo de prueba'))", null)
assert WebUI.executeJavaScript("return [...document.querySelectorAll('#updList li')].some(li => li.textContent.includes('Modelo gemma3:4b') && li.textContent.includes('Actualizado'))", null)
WebUI.verifyElementText(A.css('#nasaTitle'), 'Cúmulo de prueba')
WebUI.closeBrowser()
