import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Con el traductor de Edge la traducción sale al instante; Ollama sigue con los ejemplos.
A.abrirListo([edgeTr: true])
WebUI.executeJavaScript('''(() => { const st = window.__edge = {pedidos: []}; class T { constructor(o) { this.o = o; } static async availability() { return 'available'; } static async create(o) { return new T(o); } async translate(t) { st.pedidos.push(t); return '[' + this.o.targetLanguage + '] ' + t; } destroy() {} } self.Translator = T; })();''', null)
A.traducir('Sí vestir solo de negro fuera un delito')
A.esperar("return document.querySelector('.trans') && document.querySelector('.trans').textContent === '[en] Sí vestir solo de negro fuera un delito'", 10)
A.esperar("return !document.querySelector('.motor') && !document.querySelector('#iaBtn').hidden", 5)
A.esperarEjemplos(4)
WebUI.closeBrowser()
