package canais

// ScriptWidget é o JavaScript servido em GET /widget.js. O site do cliente inclui:
//
//	<script src="https://api.theworldbusiness.com.br/widget.js" data-chave="CHAVE" async></script>
//
// e o script injeta um botão flutuante que abre o chat conectado ao agente.
const ScriptWidget = `(function () {
  var script = document.currentScript || document.querySelector('script[data-chave]');
  if (!script) return;
  var chave = script.getAttribute('data-chave') || '';
  if (!chave) return;
  var api = (script.getAttribute('data-api') || script.src.split('/widget.js')[0] || '').replace(/\/+$/, '');
  var origem = api || window.location.origin;

  var chaveContato = 'twb_widget_contato_' + chave;
  var contato = '';
  try {
    contato = window.localStorage.getItem(chaveContato) || '';
    if (!contato) {
      contato = 'v' + Date.now().toString(36) + Math.random().toString(36).slice(2, 10);
      window.localStorage.setItem(chaveContato, contato);
    }
  } catch (e) {
    contato = 'v' + Date.now().toString(36) + Math.random().toString(36).slice(2, 10);
  }

  var css = ''
    + '.twb-w-btn{position:fixed;right:20px;bottom:20px;z-index:2147483000;width:56px;height:56px;border-radius:50%;'
    + 'border:0;background:#16a34a;color:#fff;font-size:26px;line-height:1;cursor:pointer;box-shadow:0 6px 20px rgba(0,0,0,.25)}'
    + '.twb-w-painel{position:fixed;right:20px;bottom:88px;z-index:2147483000;width:340px;max-width:calc(100vw - 32px);'
    + 'height:460px;max-height:calc(100vh - 120px);display:none;flex-direction:column;background:#fff;color:#111827;'
    + 'border-radius:14px;overflow:hidden;box-shadow:0 12px 40px rgba(0,0,0,.3);font:14px/1.45 system-ui,-apple-system,Segoe UI,Roboto,sans-serif}'
    + '.twb-w-painel.aberto{display:flex}'
    + '.twb-w-topo{background:#16a34a;color:#fff;padding:12px 14px;font-weight:600}'
    + '.twb-w-msgs{flex:1;overflow-y:auto;padding:12px;display:flex;flex-direction:column;gap:8px;background:#f9fafb}'
    + '.twb-w-msg{max-width:85%;padding:8px 11px;border-radius:12px;white-space:pre-wrap;word-break:break-word}'
    + '.twb-w-bot{background:#e5e7eb;color:#111827;align-self:flex-start;border-bottom-left-radius:4px}'
    + '.twb-w-vis{background:#16a34a;color:#fff;align-self:flex-end;border-bottom-right-radius:4px}'
    + '.twb-w-form{display:flex;gap:6px;padding:10px;border-top:1px solid #e5e7eb;background:#fff}'
    + '.twb-w-input{flex:1;min-width:0;padding:9px 10px;border:1px solid #d1d5db;border-radius:8px;font:inherit}'
    + '.twb-w-env{padding:9px 14px;border:0;border-radius:8px;background:#16a34a;color:#fff;font-weight:600;cursor:pointer}'
    + '.twb-w-env:disabled{opacity:.6;cursor:default}';

  var estilo = document.createElement('style');
  estilo.textContent = css;
  document.head.appendChild(estilo);

  var botao = document.createElement('button');
  botao.type = 'button';
  botao.className = 'twb-w-btn';
  botao.setAttribute('aria-label', 'Abrir atendimento');
  botao.textContent = '\uD83D\uDCAC';

  var painel = document.createElement('div');
  painel.className = 'twb-w-painel';
  painel.setAttribute('role', 'dialog');
  painel.setAttribute('aria-label', 'Atendimento');
  painel.innerHTML = '<div class="twb-w-topo">Atendimento</div>'
    + '<div class="twb-w-msgs"></div>'
    + '<form class="twb-w-form"><input class="twb-w-input" type="text" maxlength="2000" '
    + 'placeholder="Escreva sua mensagem" autocomplete="off"><button class="twb-w-env" type="submit">Enviar</button></form>';

  document.body.appendChild(botao);
  document.body.appendChild(painel);

  var lista = painel.querySelector('.twb-w-msgs');
  var form = painel.querySelector('.twb-w-form');
  var input = painel.querySelector('.twb-w-input');
  var enviar = painel.querySelector('.twb-w-env');
  var aberto = false;

  function adicionar(tipo, texto) {
    var div = document.createElement('div');
    div.className = 'twb-w-msg ' + tipo;
    div.textContent = texto;
    lista.appendChild(div);
    lista.scrollTop = lista.scrollHeight;
  }

  botao.addEventListener('click', function () {
    aberto = !aberto;
    painel.classList.toggle('aberto', aberto);
    botao.textContent = aberto ? '\u2715' : '\uD83D\uDCAC';
    if (aberto) input.focus();
  });

  form.addEventListener('submit', function (ev) {
    ev.preventDefault();
    var texto = input.value.trim();
    if (!texto || enviar.disabled) return;
    adicionar('twb-w-vis', texto);
    input.value = '';
    enviar.disabled = true;
    fetch(origem + '/v1/widget/' + encodeURIComponent(chave) + '/mensagens', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ mensagem: texto, contato: contato })
    }).then(function (resp) {
      return resp.json().then(function (dados) { return { ok: resp.ok, dados: dados }; });
    }).then(function (r) {
      if (r.ok && r.dados && r.dados.resposta) {
        adicionar('twb-w-bot', r.dados.resposta);
      } else {
        var msg = r.dados && r.dados.erro && r.dados.erro.mensagem;
        adicionar('twb-w-bot', msg || 'Não foi possível responder agora. Tente novamente.');
      }
    }).catch(function () {
      adicionar('twb-w-bot', 'Não foi possível conectar ao atendimento. Verifique sua conexão.');
    }).then(function () {
      enviar.disabled = false;
      input.focus();
    });
  });
})();
`
