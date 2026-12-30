// Interface do KST Tools no PC (a loja). Fala com o servidor por:
//   GET  /api/games      lista de PKGs (nome, tamanho, categoria, capa)
//   POST /api/install    {"id"} -> manda o PS4 instalar
//   GET  /api/transfers  downloads que o PS4 esta fazendo (progresso)
//   GET  /api/status     config + quando o PS4 apareceu por ultimo
//   POST /api/probe      testa a porta do BinLoader
//   POST /_config        salva pasta e IP do PS4
// Todo texto vindo do servidor entra por textContent, nunca como HTML.
'use strict';

const CATS = ['Todos', 'PS4', 'Emuladores', 'Utilitarios'];
const CAT_LABEL = { Utilitarios: 'Utilitários' };

const state = {
  games: [],
  cat: 'Todos',
  query: '',
  sort: 'name',
  selected: null,   // id do jogo em destaque
  status: null,
  xfers: [],
  shown: [],        // jogos visiveis na grade, na ordem
};

const $ = (id) => document.getElementById(id);

function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'text') el.textContent = v;
    else if (k === 'style') el.style.cssText = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat()) if (kid != null) el.append(kid);
  return el;
}

function fmtSize(n) {
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i === 0 ? n : n.toFixed(1)) + ' ' + u[i];
}

function fmtDuration(s) {
  if (!isFinite(s) || s < 0) return '';
  if (s < 60) return Math.ceil(s) + ' s';
  if (s < 3600) return Math.ceil(s / 60) + ' min';
  return Math.floor(s / 3600) + ' h ' + Math.ceil((s % 3600) / 60) + ' min';
}

function fmtAgo(s) {
  if (s < 60) return 'agora';
  if (s < 3600) return 'há ' + Math.floor(s / 60) + ' min';
  if (s < 86400) return 'há ' + Math.floor(s / 3600) + ' h';
  return 'há ' + Math.floor(s / 86400) + ' d';
}

const catLabel = (c) => CAT_LABEL[c] || c || 'Outros';
const pkgURL = (id) => '/' + id.split('/').map(encodeURIComponent).join('/');

async function api(path, opts) {
  const r = await fetch(path, opts);
  const isJSON = (r.headers.get('Content-Type') || '').includes('json');
  const data = isJSON ? await r.json() : await r.text();
  if (!r.ok) {
    const msg = isJSON ? (data.error || JSON.stringify(data)) : String(data).trim();
    throw new Error(msg || r.statusText);
  }
  return data;
}

const postJSON = (path, body) => api(path, {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(body),
});

function toast(title, text, kind) {
  const t = h('div', { class: 'toast ' + (kind || '') }, h('b', { text: title }), text ? h('span', { text }) : null);
  $('toasts').append(t);
  setTimeout(() => t.remove(), kind === 'bad' ? 9000 : 5000);
}

// Capa: icone do PKG ou, sem icone, a inicial sobre um gradiente que sai do nome.
function hue(s) {
  let x = 0;
  for (const ch of s) x = (x * 31 + ch.charCodeAt(0)) >>> 0;
  return x % 360;
}

function fillCover(el, name, iconURL) {
  const hh = hue(name || '?');
  el.style.setProperty('--ph', `linear-gradient(135deg, hsl(${hh} 70% 28%), hsl(${(hh + 60) % 360} 70% 18%))`);
  el.replaceChildren(h('span', { class: 'letter', text: (name || '?').trim().charAt(0).toUpperCase() }));
  if (iconURL) {
    const img = h('img', { src: iconURL, alt: '', loading: 'lazy', decoding: 'async' });
    img.addEventListener('error', () => img.remove());
    el.append(img);
  }
}

// --- Biblioteca -------------------------------------------------------

function visibleGames() {
  const q = state.query.trim().toLowerCase();
  const list = state.games.filter((g) =>
    (state.cat === 'Todos' || g.category === state.cat) &&
    (!q || g.name.toLowerCase().includes(q) || (g.content_id || '').toLowerCase().includes(q)));
  const byName = (a, b) => a.name.localeCompare(b.name, 'pt-BR', { sensitivity: 'base' });
  if (state.sort === 'big') list.sort((a, b) => b.size - a.size || byName(a, b));
  else if (state.sort === 'small') list.sort((a, b) => a.size - b.size || byName(a, b));
  else list.sort(byName);
  return list;
}

function renderTabs() {
  const counts = { Todos: state.games.length };
  for (const g of state.games) counts[g.category] = (counts[g.category] || 0) + 1;
  $('tabs').replaceChildren(...CATS.map((c) => h('button', {
    class: 'tab', type: 'button', role: 'tab',
    'aria-selected': String(state.cat === c),
    onclick: () => { state.cat = c; renderTabs(); renderGrid(); },
  }, catLabel(c), h('span', { class: 'n', text: String(counts[c] || 0) }))));
}

function xferFor(id) {
  return state.xfers.find((x) => x.id === id && (x.active || x.done));
}

function renderGrid() {
  const list = visibleGames();
  state.shown = list;
  $('count').textContent = list.length === state.games.length
    ? `${list.length}` : `${list.length} de ${state.games.length}`;

  const cards = list.map((g, i) => {
    const cover = h('div', { class: 'cover' });
    fillCover(cover, g.name, g.icon_url);
    const x = xferFor(g.id);
    const badge = x ? h('span', {
      class: 'card-badge ' + (x.done ? 'done' : 'downloading'),
      text: x.done ? 'Baixado' : `Baixando ${Math.floor(100 * x.sent / x.size)}%`,
    }) : null;
    return h('button', {
      class: 'card', type: 'button', role: 'option', 'data-id': g.id,
      'aria-selected': String(g.id === state.selected),
      style: `--i:${Math.min(i, 30)}`,
      onclick: () => select(g.id, true),
    }, badge, cover, h('div', { class: 'card-info' },
      h('span', { class: 'card-name', text: g.name, title: g.name }),
      h('span', { class: 'card-meta' },
        h('span', { text: fmtSize(g.size) }),
        h('span', { text: catLabel(g.category) }))));
  });
  $('grid').replaceChildren(...cards);

  const empty = $('empty');
  if (list.length) {
    empty.hidden = true;
  } else {
    empty.hidden = false;
    if (state.status && !state.status.configured) {
      empty.replaceChildren(h('b', { text: 'Nenhuma pasta configurada' }),
        'Escolha a pasta onde ficam os seus .pkg.',
        h('br'), h('button', { class: 'btn btn-primary', type: 'button', onclick: openSettings, text: 'Configurar' }));
    } else if (state.games.length) {
      empty.replaceChildren(h('b', { text: 'Nada encontrado' }), 'Tente outra busca ou outra categoria.');
    } else {
      empty.replaceChildren(h('b', { text: 'Nenhum .pkg na pasta' }),
        'Coloque arquivos .pkg em ', h('span', { class: 'mono', text: (state.status && state.status.root) || 'pasta configurada' }), '.');
    }
  }
}

function select(id, scroll) {
  const g = state.games.find((x) => x.id === id);
  if (!g) return;
  state.selected = id;
  for (const c of $('grid').children) c.setAttribute('aria-selected', String(c.dataset.id === id));

  $('hero').hidden = false;
  fillCover($('heroCover'), g.name, g.icon_url);
  $('heroCat').textContent = catLabel(g.category);
  $('heroName').textContent = g.name;
  $('heroSize').textContent = fmtSize(g.size);
  $('heroType').textContent = g.pkg_type || '—';
  $('heroCid').textContent = g.content_id || '—';
  $('heroDesc').textContent = g.description || '';
  $('downloadBtn').href = pkgURL(g.id);
  $('backdropArt').style.backgroundImage = g.icon_url ? `url("${g.icon_url}")` : 'none';
  updateInstallButton();
  if (scroll) window.scrollTo({ top: 0, behavior: 'smooth' });
}

function updateInstallButton() {
  const btn = $('installBtn');
  if (btn.dataset.busy) return;
  const hasPS4 = state.status && state.status.ps4_ip;
  btn.disabled = !hasPS4;
  btn.title = hasPS4 ? '' : 'Configure o IP do PS4 primeiro';
}

async function install() {
  const g = state.games.find((x) => x.id === state.selected);
  if (!g) return;
  const btn = $('installBtn');
  btn.dataset.busy = '1';
  btn.disabled = true;
  btn.querySelector('span').textContent = 'Enviando…';
  try {
    await postJSON('/api/install', { id: g.id });
    toast('Instalação enviada', `${g.name}: o PS4 vai começar a baixar. Acompanhe em Downloads.`, 'ok');
    pollTransfers();
  } catch (e) {
    toast('Não deu para instalar', e.message, 'bad');
  } finally {
    delete btn.dataset.busy;
    btn.querySelector('span').textContent = 'Instalar no PS4';
    updateInstallButton();
  }
}

async function loadGames() {
  try {
    state.games = await api('/api/games');
  } catch (e) {
    state.games = [];
    if (state.status && state.status.configured) toast('Não deu para listar os jogos', e.message, 'bad');
  }
  renderTabs();
  renderGrid();
  if (!state.games.some((g) => g.id === state.selected)) {
    if (state.games.length) select((visibleGames()[0] || state.games[0]).id, false);
    else $('hero').hidden = true;
  }
}

// --- Downloads ----------------------------------------------------------

let xferTimer = 0;

async function pollTransfers() {
  clearTimeout(xferTimer);
  try {
    const before = JSON.stringify(state.xfers.map((x) => [x.id, x.done, x.active]));
    state.xfers = await api('/api/transfers');
    renderDock();
    if (JSON.stringify(state.xfers.map((x) => [x.id, x.done, x.active])) !== before) renderGrid();
  } catch (_) { /* servidor reiniciando: tenta de novo */ }
  const busy = state.xfers.some((x) => x.active);
  xferTimer = setTimeout(pollTransfers, busy ? 1000 : 4000);
}

function renderDock() {
  const dock = $('dock');
  dock.hidden = state.xfers.length === 0;
  $('dockCount').textContent = String(state.xfers.filter((x) => x.active).length || '');
  $('dockList').replaceChildren(...state.xfers.map((x) => {
    const pct = x.size ? Math.min(100, (100 * x.sent) / x.size) : 0;
    let line;
    if (x.done) line = ['Concluído', fmtSize(x.size)];
    else if (x.active) {
      const eta = x.speed > 0 ? fmtDuration((x.size - x.sent) / x.speed) : '';
      line = [`${pct.toFixed(0)}% · ${fmtSize(x.speed)}/s`, eta ? eta + ' restantes' : ''];
    } else line = [`Parado em ${pct.toFixed(0)}%`, fmtSize(x.sent) + ' de ' + fmtSize(x.size)];
    const cover = h('div', { class: 'cover' });
    fillCover(cover, x.name, x.icon_url);
    return h('div', { class: 'xfer ' + (x.done ? 'done' : x.active ? 'active' : 'stalled') },
      cover,
      h('div', null,
        h('div', { class: 'xfer-name', text: x.name, title: x.name }),
        h('div', { class: 'bar' }, h('i', { style: `width:${pct}%` })),
        h('div', { class: 'xfer-sub' }, h('span', { text: line[0] }), h('span', { text: line[1] }))));
  }));
}

// --- Status e configuracoes -----------------------------------------------

async function pollStatus() {
  try {
    state.status = await api('/api/status');
  } catch (_) {
    state.status = null;
  }
  const s = state.status;
  const el = $('status');
  let cls = 'off', text = 'Servidor fora do ar';
  if (s && !s.ps4_ip) { cls = 'off'; text = 'PS4 não configurado'; }
  else if (s && s.ps4_seen_ago >= 0 && s.ps4_seen_ago < 120) { cls = 'online'; text = `PS4 ${s.ps4_ip} · ativo`; }
  else if (s && s.ps4_seen_ago >= 0) { cls = 'idle'; text = `PS4 ${s.ps4_ip} · visto ${fmtAgo(s.ps4_seen_ago)}`; }
  else if (s) { cls = 'idle'; text = `PS4 ${s.ps4_ip}`; }
  el.className = 'status ' + cls;
  $('statusText').textContent = text;
  el.title = s && s.ps4_seen_ago < 0 && s.ps4_ip
    ? 'O PS4 ainda não falou com este servidor (abra a KST Loja no console ou instale algo)'
    : text;
  updateInstallButton();

  // Botao "Destravar": leva o navegador do PS4 para a pagina do jailbreak,
  // servida pela propria loja em /destrava/ (mesma porta, sem digitar URL).
  const destrava = $('destravaBtn');
  if (s && s.destrava) {
    destrava.href = '/destrava/';
    destrava.hidden = false;
  } else {
    destrava.hidden = true;
  }
  return s;
}

function setMsg(text, kind) {
  const m = $('cfgMsg');
  m.hidden = !text;
  m.className = 'modal-msg ' + (kind || '');
  m.textContent = text || '';
}

function openSettings() {
  const s = state.status || {};
  $('cfgRoot').value = s.root || '';
  $('cfgPS4').value = s.ps4_ip || '';
  // Dispara o scan no fundo pra ja mostrar os IPs quando o modal abrir.
  scanPS4(true);
  const hint = $('cfgServer');
  hint.replaceChildren();
  if (s.server_url) {
    hint.append('O PS4 baixa os jogos de ', h('b', { text: s.server_url }), '.');
  }
  const host = $('cfgHost');
  host.replaceChildren();
  if (s.destrava) {
    host.append('Destrava: use o botão ', h('b', { text: 'Destravar' }), ' no topo, ou abra ',
      h('b', { text: (s.server_url || '') + '/destrava/' }), ' no navegador do PS4.');
    if (s.host_url) {
      host.append(' (Também na porta 80: ', h('b', { text: s.host_url }), '.)');
    }
  } else if (s.configured !== undefined) {
    host.append('Destrava indisponível: pasta exploit/ não encontrada (veja o log).');
  }
  setMsg('');
  $('settings').showModal();
}

async function saveSettings(ev) {
  ev.preventDefault();
  const btn = $('saveBtn');
  btn.disabled = true;
  setMsg('Salvando…');
  try {
    await postJSON('/_config', {
      root: $('cfgRoot').value.trim(),
      ps4_ip: $('cfgPS4').value.trim(),
      rpi_port: (state.status && state.status.rpi_port) || 12801,
    });
    $('settings').close();
    toast('Configurações salvas', '', 'ok');
    await pollStatus();
    await loadGames();
  } catch (e) {
    setMsg(e.message, 'bad');
  } finally {
    btn.disabled = false;
  }
}

// Procura PS4s na LAN. Com auto=true, nao sobrescreve o IP ja digitado;
// so preenche se o campo estiver vazio e houver exatamente um resultado.
async function scanPS4(auto) {
  const btn = $('scanPS4Btn');
  const msg = $('ps4ScanMsg');
  const list = $('ps4List');
  btn.disabled = true;
  msg.hidden = false;
  msg.className = 'hint';
  msg.textContent = 'Procurando PS4 na rede…';
  try {
    const r = await api('/api/scan-ps4');
    list.replaceChildren();
    const found = r.found || [];
    for (const f of found) {
      const label = f.ports && f.ports.length
        ? `BinLoader/RPI na porta ${f.ports[0]}`
        : 'PS4 candidato';
      list.append(h('option', { value: f.ip, text: label }));
    }
    if (found.length === 0) {
      msg.textContent = `Nenhum PS4 encontrado (varri ${r.scanned} IPs em ${(r.elapsed_ms/1000).toFixed(1)}s). Digite o IP manualmente.`;
    } else {
      msg.className = 'hint ok';
      msg.textContent = `${found.length} PS4${found.length>1?'s':''} na rede. Clique no campo pra escolher.`;
      const cur = $('cfgPS4').value.trim();
      if (auto && !cur && found.length === 1) {
        $('cfgPS4').value = found[0].ip;
      }
    }
  } catch (e) {
    msg.className = 'hint bad';
    msg.textContent = 'Erro no scan: ' + e.message;
  } finally {
    btn.disabled = false;
  }
}

async function probe() {
  const btn = $('probeBtn');
  btn.disabled = true;
  setMsg('Testando a conexão com o BinLoader…');
  try {
    const r = await postJSON('/api/probe', { ps4_ip: $('cfgPS4').value.trim() });
    if (r.ok) setMsg(`BinLoader respondeu na porta ${r.port}. Dá para instalar.`, 'ok');
    else setMsg(r.error + '\n\nConfira se o GoldHEN está ativo com o BinLoader ligado.', 'bad');
  } catch (e) {
    setMsg(e.message, 'bad');
  } finally {
    btn.disabled = false;
  }
}

// --- Teclado: "/" busca, setas andam pela grade, Esc limpa a busca ---------

function gridColumns() {
  const cards = $('grid').children;
  if (cards.length < 2) return 1;
  const top = cards[0].offsetTop;
  let n = 0;
  while (n < cards.length && cards[n].offsetTop === top) n++;
  return n;
}

function onKey(ev) {
  const typing = ev.target.matches('input, select, textarea');
  if (ev.key === '/' && !typing) {
    ev.preventDefault();
    $('search').focus();
    return;
  }
  if (ev.key === 'Escape' && ev.target === $('search')) {
    $('search').value = '';
    state.query = '';
    renderGrid();
    $('search').blur();
    return;
  }
  if (typing || $('settings').open) return;
  const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: gridColumns(), ArrowUp: -gridColumns() }[ev.key];
  if (!step || !state.shown.length) return;
  ev.preventDefault();
  let i = state.shown.findIndex((g) => g.id === state.selected);
  i = Math.max(0, Math.min(state.shown.length - 1, (i < 0 ? 0 : i + step)));
  select(state.shown[i].id, false);
  const card = $('grid').children[i];
  card.focus({ preventScroll: true });
  card.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
}

// --- Inicio --------------------------------------------------------------

function init() {
  $('search').addEventListener('input', (e) => { state.query = e.target.value; renderGrid(); });
  $('sort').addEventListener('change', (e) => { state.sort = e.target.value; renderGrid(); });
  $('installBtn').addEventListener('click', install);
  $('openSettings').addEventListener('click', openSettings);
  $('status').addEventListener('click', openSettings);
  $('settingsForm').addEventListener('submit', saveSettings);
  $('probeBtn').addEventListener('click', probe);
  $('scanPS4Btn').addEventListener('click', () => scanPS4(false));
  $('closeSettings').addEventListener('click', () => $('settings').close());
  $('dockToggle').addEventListener('click', () => $('dock').classList.toggle('collapsed'));
  document.addEventListener('keydown', onKey);

  pollStatus().then((s) => {
    loadGames();
    if (s && !s.configured) openSettings();
  });
  pollTransfers();
  setInterval(pollStatus, 5000);
}

init();
