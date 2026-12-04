import static com.kms.katalon.core.testobject.ObjectRepository.findTestObject
import com.kms.katalon.core.webui.keyword.WebUiBuiltInKeywords as WebUI
import org.openqa.selenium.Keys as Keys
import internal.GlobalVariable as GlobalVariable
import traductor.Ayudas as A

// Traduce una frase en español al inglés.
A.abrirListo()
A.traducir('Tengo muchas ganas de verte este fin de semana')
A.textoEs('.trans', "I can't wait to see you this weekend.")
WebUI.closeBrowser()
