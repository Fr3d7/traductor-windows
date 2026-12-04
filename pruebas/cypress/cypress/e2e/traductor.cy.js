// Pruebas de sistema del Traductor con Cypress.
// CY-001…CY-012 son de caja negra; CY-013…CY-015 son de caja gris (usan cy.intercept
// para simular fallas y lentitud de los servicios sin tocar el código).

describe('Traductor · caja negra', () => {
  beforeEach(() => cy.abrirListo());

  it('CY-001 muestra la interfaz principal con el motor listo', () => {
    cy.get('#engLbl').should('have.text', 'Gratis · gemma3:4b');
    cy.get('#srcLangTx').should('have.text', 'Detectar idioma');
  });

  it('CY-002 traduce de inglés a español', () => {
    cy.traducir("I'm looking forward to it");
    cy.get('.trans').should('have.text', 'Tengo muchas ganas de que llegue.');
    cy.get('#srcLangTx').should('have.text', 'Inglés · detectado');
  });

  it('CY-003 traduce de español a inglés', () => {
    cy.traducir('Tengo muchas ganas de verte este fin de semana');
    cy.get('.trans').should('have.text', "I can't wait to see you this weekend.");
  });

  it('CY-004 muestra ejemplos con contexto, modo y gramática', () => {
    cy.traducir("I'm looking forward to it");
    cy.esperarEjemplos(4);
    cy.get('.card:not(.skel):not(.old)').each($c => {
      cy.wrap($c).find('.c-ctx').invoke('text').should('not.be.empty');
      cy.wrap($c).find('.c-mode').invoke('text').should('not.be.empty');
      cy.wrap($c).find('.c-gram').invoke('text').should('not.be.empty');
    });
  });

  it('CY-005 “Otros ejemplos” trae una tanda nueva sin repetir', () => {
    cy.traducir("I'm looking forward to it");
    cy.esperarEjemplos(4);
    cy.get('#moreBtn').click();
    cy.get('.card.old').should('have.length.at.least', 4);
    cy.get('#exLoad').should('not.exist');
    cy.get('.card:not(.old) .line.en p').then($n => {
      const nuevos = [...$n].map(e => e.textContent);
      cy.get('.card.old .line.en p').then($v => { const viejos = [...$v].map(e => e.textContent); expect(nuevos.filter(x => viejos.includes(x))).to.have.length(0); });
    });
  });

  it('CY-006 el filtro de contexto se respeta', () => {
    cy.traducir("I'm looking forward to it");
    cy.esperarEjemplos(4);
    cy.get('#fCtx').select('En el banco');
    cy.get('#exLoad').should('not.exist');
    cy.get('.card:not(.old):not(.skel) .c-ctx').each($c => expect($c.text()).to.eq('En el banco'));
  });

  it('CY-007 abre una traducción anterior desde el panel', () => {
    cy.traducir("I'm looking forward to it");
    cy.traducir('Tengo muchas ganas de verte este fin de semana');
    cy.contains('#list .item .open', "I'm looking forward to it").click();
    cy.get('#src').should('have.value', "I'm looking forward to it");
  });

  it('CY-008 traduce una imagen', () => {
    cy.get('#file').selectFile({contents: Cypress.Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64'), fileName: 'cartel.png', mimeType: 'image/png'}, {force: true});
    cy.get('#imgInfo').should('contain', 'leído');
    cy.get('.trans').should('contain', 'PRECAUCIÓN');
  });

  it('CY-009 muestra la hora atómica y sus detalles', () => {
    cy.get('#clkTime').invoke('text').should('match', /^\d{2}:\d{2}:\d{2}$/);
    cy.get('#clkDot').should('have.class', 'ok');
    cy.get('#clockBtn').click();
    cy.get('#cpPrec').should('contain', 'Excelente');
  });

  it('CY-010 usa la foto del día de la NASA y su explicación', () => {
    cy.get('#nasaTitle').should('not.be.empty');
    cy.get('#nasaCap').click();
    cy.get('#nasaExp').should('not.be.empty');
    cy.get('#nasaTr').click();
    cy.get('#nasaDlg').should('not.be.visible');
    cy.get('#src').invoke('val').should('match', /^This colorful nebula/);
    cy.get('.trans').should('not.have.descendants', '.caret').and('not.be.empty');
  });

  it('CY-011 el botón Actualizar revisa todos los servicios', () => {
    cy.get('#updBtn').click();
    cy.get('#updSum', {timeout: 40000}).invoke('text').should('match', /^(Listo|Todo)/);
    ['Fecha y hora', 'Foto del día de la NASA', 'Motor gratis (Ollama)', 'Modelos de Claude'].forEach(t => cy.contains('#updList li', t).should('exist'));
    cy.contains('#updList li', 'Motor gratis').should('contain', '0.41.0');
  });

  it('CY-012 atajos de teclado: Ctrl+Enter y Alt+N', () => {
    cy.get('#newBtn').click();
    cy.get('#src').type("I'm looking forward to it{ctrl+enter}");
    cy.get('.trans').should('contain', 'ganas');
    cy.get('body').type('{alt+n}');
    cy.get('#src').should('have.value', '');
  });
});

describe('Traductor · cambios de la versión 1.1', () => {
  beforeEach(() => cy.abrirListo());

  it('CY-016 la caja de ejemplos llega hasta abajo y muestra tarjetas de muestra', () => {
    cy.window().then(win => cy.get('#exSec').should($e => {
      const abajo = $e[0].getBoundingClientRect().bottom;                       // llega abajo o sigue al bajar: sin hueco
      expect(Math.abs(abajo - (win.innerHeight - 14)) < 3 || abajo > win.innerHeight).to.equal(true);
    }));
    cy.get('.muestra').should('have.length.at.least', 3);
  });

  it('CY-017 Guatemala va primero en las variantes del español', () => {
    cy.get('#setBtn').click();
    cy.get(".seg[data-pref='varEs'] button").then($b => expect([...$b].map(b => b.textContent)).to.deep.equal(['Guatemala', 'México', 'España', 'Neutro']));
  });
});

describe('Traductor · caja gris (servicios simulados con cy.intercept)', () => {
  beforeEach(() => cy.abrirListo());

  it('CY-013 explica qué hacer si Ollama se cierra', () => {
    cy.intercept('POST', '/api/ollama/chat', {statusCode: 502, body: {type: 'error', error: {type: 'sin_conexion', message: 'connection refused'}}});
    cy.get('#src').type('hola{ctrl+enter}');
    cy.get('#outBody').should('contain', 'Ollama no está abierto');
    cy.get('#outBody [data-act="ajustes"]').should('exist');
  });

  it('CY-014 muestra el progreso y permite detener una traducción lenta', () => {
    cy.intercept('POST', '/api/ollama/chat', req => req.on('response', res => res.setDelay(4000)));
    cy.get('#src').type('hola{ctrl+enter}');
    cy.get('#outStatus').should('contain', 'Traduciendo en tu PC');
    cy.get('#goBtn').should('have.text', 'Detener').click();
    cy.get('#goBtn').should('have.text', 'Traducir');
  });

  it('CY-015 envía a la IA el texto exacto y la instrucción de no repetir ejemplos', () => {
    // Solo se nombran las peticiones con mensajes (el "calentamiento" del modelo va vacío).
    cy.intercept('POST', '/api/ollama/chat', req => { if (req.body.messages?.length) req.alias = 'chat'; });
    cy.traducir("I'm looking forward to it");
    cy.wait('@chat').its('request.body.messages.1.content').should('contain', "I'm looking forward to it");
    cy.esperarEjemplos(4);
    cy.get('#moreBtn').click();
    cy.wait('@chat');
    cy.wait('@chat').its('request.body.messages.1.content').should('contain', 'No repitas');
  });

  it('CY-019 «Básico y avanzado»: si la IA tarda, lo dice; luego muestra las dos formas', () => {
    // se deja pasar todo a Ollama simulado, pero el pedido de «Básico y avanzado» se demora 1.5 s
    cy.intercept('POST', '/api/ollama/chat', req => {
      if (JSON.stringify(req.body.format || {}).includes('"frases"')) req.on('response', res => { res.setDelay(1500); });
    }).as('chat');
    cy.get('#src').type('Tengo muchas ganas de verte este fin de semana');
    cy.get('#goBtn').click();
    cy.get('#nivBody').should('contain', 'cómo lo dicen los nativos');
    cy.get('#nivBody [role=status]', {timeout: 20000}).should('not.exist');          // todas las filas ya llegaron
    cy.get('.niv-t .niv-c.a p', {timeout: 20000}).first().should('contain', "can't wait");
    cy.get('.niv-c.b p').first().should('have.text', 'I really want to see you this weekend.');
  });

  it('CY-018 si la descarga del modelo falla, lo explica en español y ofrece qué hacer', () => {
    // Ollama manda el error dentro del flujo, con código 200, igual que el de verdad
    cy.intercept('POST', '/api/ollama/pull', {statusCode: 200, headers: {'content-type': 'application/x-ndjson'},
      body: '{"status":"pulling manifest"}\n{"error":"pull model manifest: 412: The model you are attempting to pull requires a newer version of Ollama."}\n'}).as('pull');
    cy.get('#setBtn').click();
    cy.get('#olMain').select('gemma3:12b');
    cy.wait('@pull');
    cy.get('#pullErrTit').should('have.text', 'Tu Ollama necesita actualizarse');
    cy.get('#pullErrBtns').should('contain', 'Descargar Ollama nuevo').and('contain', 'Reintentar');
    cy.get('#pullErrRaw').should('contain', 'requires a newer version');
  });
});

describe('Traductor · cambios de la versión 1.2.1', () => {
  beforeEach(() => cy.abrirListo());

  it('CY-020 la barra de idiomas se pliega al bajar y vuelve al subir', () => {
    cy.viewport(1180, 720);
    cy.traducir('Tengo muchas ganas de verte este fin de semana');
    cy.get('.niv-t .niv-c.a p', {timeout: 20000}).should('exist');
    cy.get('#nivBody [role=status]', {timeout: 20000}).should('not.exist');
    cy.esperarEjemplos();
    cy.get('#main').trigger('wheel', {deltaY: 400}).scrollTo(0, 400, {ensureScrollable: false});
    cy.get('#topBar').should('have.class', 'plegada').and('not.be.visible');
    cy.get('#main').trigger('wheel', {deltaY: -120}).scrollTo(0, 280, {ensureScrollable: false});
    cy.get('#topBar').should('not.have.class', 'plegada').and('be.visible');
  });
});

describe('Traductor · cambios de la versión 1.3.0', () => {
  it('CY-021 traduce al instante con el traductor de Edge', () => {
    cy.abrirListo({edgeTr: true});
    // el traductor de Edge, simulado (sin eval: la página no lo permite)
    cy.window().then(w => {
      const st = w.__edge = {pedidos: []};
      class T {
        constructor(o) { this.o = o; }
        static async availability() { return 'available'; }
        static async create(o) { return new T(o); }
        async translate(t) { st.pedidos.push(t); return '[' + this.o.targetLanguage + '] ' + t; }
        destroy() {}
      }
      w.Translator = T;
    });
    cy.traducir('Sí vestir solo de negro fuera un delito');
    cy.get('.trans').should('have.text', '[en] Sí vestir solo de negro fuera un delito');
    cy.get('.motor').should('not.exist');                              // sin líneas de estado
    cy.get('#iaBtn').should('be.visible');                             // comparar con Ollama, abajo y discreto
    cy.window().its('__edge.pedidos').should('deep.equal', ['Sí vestir solo de negro fuera un delito']);
    cy.esperarEjemplos();
  });
});

describe('Traductor · cambios de la versión 1.4.0', () => {
  it('CY-022 lo que borras va a la papelera y se puede restaurar', () => {
    cy.token().then(tok => cy.request({method: 'DELETE', url: '/api/sesiones', headers: {'X-Token': tok}}));
    cy.abrirListo();
    cy.traducir("I'm looking forward to it");
    cy.traducir('Tengo muchas ganas de verte este fin de semana');
    cy.get('#list .item').should('have.length', 2);
    cy.get('#list .item .del').first().click({force: true});
    cy.get('#list .item').should('have.length', 1);
    cy.get('#papN').should('have.text', '1');
    cy.get('#papBtn').click();
    cy.get('.pap-item').should('have.length', 1).and('contain.text', 'Tengo muchas ganas');
    cy.get('.pap-item').click();
    cy.get('#papSelTx').should('have.text', '1 seleccionada');
    cy.get('#papRest').click();
    cy.get('.pap-list').should('contain.text', 'La papelera está vacía');
    cy.get('#papClose').click();
    cy.get('#list .item').should('have.length', 2);
  });

  it('CY-023 básico y avanzado sin filas repetidas y ordenado por registro', () => {
    cy.abrirListo();
    cy.traducir('Show more');
    cy.get('.niv-g li', {timeout: 25000}).should('have.length', 3);
    cy.get('.niv-c.b p').should('have.length', 1).and('have.text', 'Show more');
    cy.get('.niv-g > .chip').then(els => expect([...els].map(e => e.textContent)).to.deep.equal(['Informal', 'Coloquial']));
  });
});

describe('Traductor · cambios de la versión 1.5.0', () => {
  const CLAVE = 'olm-prueba-0123456789abcdef';
  afterEach(() => cy.token().then(tok => cy.request({method: 'DELETE', url: '/api/nube/clave', headers: {'X-Token': tok}})));

  it('CY-024 Ollama en la nube: traduce con tu clave, sin usar la PC', () => {
    cy.token().then(tok => cy.request({method: 'POST', url: '/api/nube/clave', headers: {'X-Token': tok}, body: {clave: CLAVE}}));
    cy.abrirListo({prov: 'nube'});
    cy.get('#engLbl').should('have.text', 'Nube · gemma4:31b');
    cy.traducir("I'm looking forward to it");
    cy.get('.trans').should('have.text', 'Tengo muchas ganas de que llegue.');
    cy.esperarEjemplos(4);
    cy.get('#setBtn').click();
    cy.get('#nubeSt').should('contain.text', 'Saldo: US$23.40');
  });

  it('CY-025 si la nube no responde y no hay IA en la PC, avisa y deja reintentar (caja gris)', () => {
    cy.token().then(tok => cy.request({method: 'POST', url: '/api/nube/clave', headers: {'X-Token': tok}, body: {clave: CLAVE}}));
    cy.intercept('POST', '/api/nube/chat', {statusCode: 502, body: {error: 'cloud model unreachable'}}).as('nube');
    cy.abrirListo({prov: 'nube'}, {installed: {}});
    cy.traducir("I'm looking forward to it", {sinEsperar: true});
    cy.get('.err', {timeout: 15000}).should('have.text', 'La nube de Ollama no respondió. Intenta de nuevo en unos segundos.');
    cy.get('@nube.all').should('have.length', 2);                     // un reintento corto y después el aviso
    cy.get("[data-act='reintentar']").should('be.visible');
  });
});
