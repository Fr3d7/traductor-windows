package traductor

import com.kms.katalon.core.annotation.Keyword
import com.kms.katalon.core.testobject.SelectorMethod
import com.kms.katalon.core.testobject.TestObject
import com.kms.katalon.core.util.KeywordUtil
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import groovy.json.JsonOutput
import internal.GlobalVariable

/**
 * Ayudas comunes para las pruebas del Traductor.
 * Los objetos se crean al vuelo con selectores CSS, así no hace falta un repositorio de objetos.
 */
class Ayudas {
	static final Map BASE = [prov: 'local', olMain: 'gemma3:4b', olTr: '', olTrSet: true, setupDone: true, avisoNube: 1, fondo: 'nasa', nEj: 4,
		auto: true, dir: 'auto', varEs: 'mx', varEn: 'us', reloj24: true, edgeTr: false, corregir: false, revisar: false, prefVer: 5]
	static final Map LIMPIO = [installed: ['gemma3:4b': 'b' * 64], registry: ['gemma3:4b': 'b' * 64], nasa_dia: 1,
		nasa_status: 200, nasa_video: false, claude_nuevo: false, fallar_claude: 0, ejemplos_repetidos: 0,
		ollama_version: '0.40.14', pull_error: '', pull_fallas: 0, nube_falla: '', nube_lenta: 0]

	/** Objeto de prueba a partir de un selector CSS. */
	static TestObject css(String selector) {
		TestObject t = new TestObject(selector)
		t.setSelectorMethod(SelectorMethod.CSS)
		t.setSelectorValue(SelectorMethod.CSS, selector)
		return t
	}

	static String http(String url, String method = 'GET', Object body = null, String token = null) {
		HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection()
		c.setRequestMethod(method)
		c.setConnectTimeout(10000)
		c.setReadTimeout(30000)
		c.setRequestProperty('Content-Type', 'application/json')
		if (token) {
			c.setRequestProperty('X-Token', token)
		}
		if (body != null) {
			c.setDoOutput(true)
			c.outputStream.withWriter('UTF-8') { it << JsonOutput.toJson(body) }
		}
		int code = c.responseCode
		String txt = (code < 400 ? c.inputStream : c.errorStream)?.getText('UTF-8') ?: ''
		if (code >= 400) {
			KeywordUtil.markFailedAndStop("${method} ${url} respondió ${code}: ${txt}")
		}
		return txt
	}

	/** Cambia el estado de los servicios simulados (foto nueva, modelo nuevo, fallas…). */
	@Keyword
	static void estadoMock(Map estado) {
		http(GlobalVariable.MOCK + '/_control/estado', 'POST', estado)
	}

	/** Servicios simulados en su estado inicial, preferencias conocidas y la app abierta en el navegador. */
	@Keyword
	static void abrirListo(Map prefs = [:], Map estado = [:]) {
		estadoMock(LIMPIO + estado)
		def m = http(GlobalVariable.URL) =~ /name="app-token" content="([^"]+)"/
		String tok = m[0][1]
		http(GlobalVariable.URL + 'api/datos/preferencias', 'PUT', BASE + prefs, tok)
		http(GlobalVariable.URL + 'api/nasa/actualizar', 'POST', [:], tok)
		WebUI.openBrowser(GlobalVariable.URL)
		WebUI.setViewPortSize(1360, 900)
		esperar('''return document.readyState === 'complete' && document.querySelector('#engLbl').textContent !== 'Motor de IA' ''', 20)
	}

	/** Espera a que una expresión de JavaScript devuelva verdadero. */
	@Keyword
	static void esperar(String js, int segundos = 20) {
		long fin = System.currentTimeMillis() + segundos * 1000L
		while (!WebUI.executeJavaScript(js, null)) {
			if (System.currentTimeMillis() > fin) {
				KeywordUtil.markFailedAndStop('No se cumplió a tiempo: ' + js)
			}
			Thread.sleep(250)
		}
	}

	@Keyword
	static void traducir(String texto) {
		WebUI.click(css('#newBtn'))
		WebUI.setText(css('#src'), texto)
		WebUI.click(css('#goBtn'))
		esperar('''const t = document.querySelector('.trans'); return !!t && !t.querySelector('.caret') && t.textContent.trim().length > 0''', 20)
	}

	// Texto de un elemento leído con JavaScript en un solo paso: si la página lo vuelve a pintar justo
	// en ese momento (llegan los matices con los ejemplos), no falla con «stale element».
	@Keyword
	static void textoEs(String sel, String esperado, int segundos = 10) {
		long fin = System.currentTimeMillis() + segundos * 1000L
		String visto = null
		while (System.currentTimeMillis() <= fin) {
			visto = WebUI.executeJavaScript("const e = document.querySelector(arguments[0]); return e ? e.innerText.trim() : null", [sel]) as String
			if (visto == esperado) return
			Thread.sleep(200)
		}
		KeywordUtil.markFailedAndStop('Se esperaba «' + esperado + '» en ' + sel + ' y se ve «' + visto + '»')
	}

	@Keyword
	static void esperarEjemplos(int n = 4) {
		esperar("return !document.querySelector('#exLoad') && document.querySelectorAll('.card:not(.skel):not(.old)').length >= " + n, 30)
	}

	@Keyword
	static void esperarActualizacion() {
		esperar('''return /^(Listo|Todo)/.test(document.querySelector('#updSum').textContent)''', 40)
	}
}
