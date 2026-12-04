// Pruebas de sistema con CYPRESS — se ejecutan en Windows.
// Preparación (una vez, dentro de pruebas\cypress):  npm install cypress@latest --save-dev
// Antes de correr:  pruebas\windows\iniciar_entorno_pruebas.bat
// Correr:           npx cypress run --browser edge
const {defineConfig} = require('cypress');

module.exports = defineConfig({
  e2e: {
    baseUrl: process.env.TRADUCTOR_URL || 'http://127.0.0.1:47900',
    specPattern: 'cypress/e2e/**/*.cy.js',
    supportFile: 'cypress/support/e2e.js',
    viewportWidth: 1360,
    viewportHeight: 900,
    defaultCommandTimeout: 20000,
    video: false,
    env: {mock: 'http://127.0.0.1:9911'},
  },
  reporter: 'junit',
  reporterOptions: {mochaFile: 'resultados-cypress-[hash].xml'},
});
