// Comandos reutilizables para las pruebas del Traductor.
// Cypress quita por su cuenta los encabezados CSP y X-Frame-Options para poder cargar la app en su visor.

const BASE = {prov: 'local', olMain: 'gemma3:4b', olTr: '', olTrSet: true, setupDone: true, avisoNube: 1, fondo: 'nasa', nEj: 4,
  auto: true, dir: 'auto', varEs: 'mx', varEn: 'us', reloj24: true, edgeTr: false, corregir: false, revisar: false, prefVer: 5};
const LIMPIO = {installed: {'gemma3:4b': 'b'.repeat(64)}, registry: {'gemma3:4b': 'b'.repeat(64)}, nasa_dia: 1,
  nasa_status: 200, nasa_video: false, claude_nuevo: false, fallar_claude: 0, ejemplos_repetidos: 0,
  ollama_version: '0.40.14', pull_error: '', pull_fallas: 0, nube_falla: '', nube_lenta: 0};

Cypress.Commands.add('estadoMock', estado => cy.request('POST', `${Cypress.env('mock')}/_control/estado`, estado));

// Lee la clave de sesión del HTML sin abrir la app (así ninguna página guarda nada al cerrarse).
Cypress.Commands.add('token', () => cy.request('/').its('body').then(html => /name="app-token" content="([^"]+)"/.exec(html)[1]));

// Servicios simulados en su estado inicial + preferencias conocidas, y luego abre la app.
Cypress.Commands.add('abrirListo', (prefs = {}, estado = {}) => {
  cy.estadoMock({...LIMPIO, ...estado});
  cy.token().then(tok => {
    cy.request({method: 'PUT', url: '/api/datos/preferencias', headers: {'X-Token': tok}, body: {...BASE, ...prefs}});
    cy.request({method: 'POST', url: '/api/nasa/actualizar', headers: {'X-Token': tok}, body: {}});
  });
  cy.visit('/');
  cy.get('#engLbl').should('not.have.text', 'Motor de IA');
});

Cypress.Commands.add('traducir', (texto, {sinEsperar = false} = {}) => {
  cy.get('#newBtn').click();
  cy.get('#src').type(texto, {delay: 0});
  cy.get('#goBtn').click();
  if (!sinEsperar) cy.get('.trans').should('not.have.descendants', '.caret').and('not.be.empty');
});

Cypress.Commands.add('esperarEjemplos', (n = 4) => {
  cy.get('#exLoad').should('not.exist');
  cy.get('.card:not(.skel):not(.old)').should('have.length.at.least', n);
});
