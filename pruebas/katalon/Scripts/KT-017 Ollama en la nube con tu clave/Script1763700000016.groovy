import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Con la clave de ollama.com la IA corre en la nube: traduce y crea los ejemplos sin usar la PC.
def tok = (A.http(GlobalVariable.URL) =~ /name="app-token" content="([^"]+)"/)[0][1]
A.http(GlobalVariable.URL + 'api/nube/clave', 'POST', [clave: 'olm-prueba-0123456789abcdef'], tok)
A.abrirListo([prov: 'nube'])
A.esperar("return document.querySelector('#engLbl').textContent === 'Nube · gemma4:31b'", 10)
A.traducir("I'm looking forward to it")
A.esperar("return document.querySelector('.trans').textContent === 'Tengo muchas ganas de que llegue.'", 10)
A.esperarEjemplos(4)
WebUI.click(A.css('#setBtn'))
A.esperar("return document.querySelector('#provNube').getAttribute('aria-pressed') === 'true' && document.querySelector('#nubeSt').textContent.includes('23.40')", 10)
A.http(GlobalVariable.URL + 'api/nube/clave', 'DELETE', null, tok)
WebUI.closeBrowser()
