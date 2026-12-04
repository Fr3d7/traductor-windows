import com.kms.katalon.core.annotation.SetUp
import com.kms.katalon.core.annotation.TearDown
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI

/** Si una prueba falla a la mitad, cierra el navegador para que la siguiente empiece limpia. */
@TearDown(skipped = false)
def cerrar() {
	try { WebUI.closeBrowser() } catch (ignored) { }
}
