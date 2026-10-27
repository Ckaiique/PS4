// Paginas HTML da interface antiga, geradas no servidor: a config em
// /_config e a listagem de pastas (/_arquivos e subpastas). A interface
// nova fica em web/.
package server

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"ps4fileserver/internal/config"
)

const pageCSS = `<style>
body{background:#14161c;color:#e6e8ef;font:16px/1.6 system-ui,sans-serif;margin:0;padding:24px}
h2{font-size:18px;color:#56d7c4;margin:0 0 4px;word-break:break-all}
.sub{color:#8b90a0;font-size:14px;margin-bottom:16px}
.sub a{color:#7a96ff}
ul{list-style:none;padding:0;margin:0}
li{border-bottom:1px solid #262a35;display:flex;align-items:center;gap:12px;padding:10px 8px}
li:hover{background:#1e212a}
a{color:#e6e8ef;text-decoration:none;flex:1;word-break:break-all}
.d{color:#7a96ff}
.s{color:#8b90a0;font-size:14px;white-space:nowrap}
button{background:#2f7d6b;color:#fff;border:0;border-radius:6px;padding:8px 16px;
font-size:14px;cursor:pointer;white-space:nowrap}
button:hover{background:#3a9c86}
button:disabled{background:#3a3f4d;color:#8b90a0;cursor:default}
button.alt{background:#39405a}
button.alt:hover{background:#4a5370}
label{display:block;margin:16px 0 4px;font-size:14px;color:#b9bdc9}
input{width:100%;box-sizing:border-box;background:#1e212a;border:1px solid #333a49;
border-radius:6px;color:#e6e8ef;padding:10px;font-size:15px;font-family:inherit}
.row{max-width:560px}
.hint{color:#8b90a0;font-size:13px}
#msg{background:#1e212a;border:1px solid #333a49;border-radius:8px;
padding:12px;margin-bottom:16px;display:none;white-space:pre-wrap;font-size:14px}
</style>`

func writeConfigPage(w http.ResponseWriter, c config.Config) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Configuracao</title>%s</head><body>
<div id="msg"></div>
<h2>Configuracao</h2>
<div class="sub"><a href="/">&larr; voltar para a loja</a></div>
<div class="row">
<label>Pasta dos jogos (.pkg)</label>
<input id="root" value="%s" placeholder="D:\ps4\games">
<label>IP do PS4</label>
<input id="ps4" value="%s" placeholder="192.168.0.84">
<label>Porta do Remote PKG Installer</label>
<input id="rpi" value="%d" placeholder="12801">
<p class="hint">O port OOSDK normalmente usa 12801; o original do flatz usa 12800.</p>
<button onclick="save()">Salvar</button>
<button class="alt" onclick="test()">Testar conexao com o PS4</button>
</div>
<script>
function show(t){var m=document.getElementById('msg');m.style.display='block';m.textContent=t;}
function body(){return JSON.stringify({
  root:document.getElementById('root').value,
  ps4_ip:document.getElementById('ps4').value,
  rpi_port:parseInt(document.getElementById('rpi').value||'0',10)});}
function post(u,cb){fetch(u,{method:'POST',headers:{'Content-Type':'application/json'},
  body:body()}).then(function(r){return r.text();}).then(cb)
  .catch(function(e){show('Erro: '+e);});}
function save(){show('Salvando...');post('/_config',function(t){show(t);});}
function test(){show('Testando...');post('/_test',function(t){show(t);});}
</script></body></html>`,
		pageCSS, html.EscapeString(c.Root), html.EscapeString(c.PS4IP), c.RPIPort)
}

// writeDirPage lista localDir (pastas primeiro), com botao Instalar nos
// .pkg quando ha IP do PS4.
func writeDirPage(w http.ResponseWriter, c config.Config, urlPath, localDir string) error {
	entries, err := os.ReadDir(localDir)
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
	})

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s</title>%s</head><body><div id="msg"></div><h2>%s</h2>`,
		html.EscapeString(urlPath), pageCSS, html.EscapeString(urlPath))

	if c.PS4IP != "" {
		fmt.Fprintf(w, `<div class="sub"><a href="/">&larr; loja</a> · PS4 %s — instalacao via BinLoader do GoldHEN (sem app aberto no console) · <a href="/_config">configuracao</a></div>`,
			html.EscapeString(c.PS4IP))
	} else {
		fmt.Fprint(w, `<div class="sub"><a href="/">&larr; loja</a> · IP do PS4 nao configurado — somente download · <a href="/_config">configurar</a></div>`)
	}

	fmt.Fprint(w, "<ul>")
	if urlPath != "/" {
		// A listagem da raiz mora em /_arquivos ("/" e a interface nova).
		up := "../"
		if path.Dir(strings.TrimSuffix(urlPath, "/")) == "/" {
			up = "/_arquivos"
		}
		fmt.Fprintf(w, `<li><a href="%s" class="d">../</a></li>`, up)
	}
	for _, e := range entries {
		name := e.Name()
		link := url.PathEscape(name)
		if e.IsDir() {
			fmt.Fprintf(w, `<li><a href="%s/" class="d">%s/</a></li>`,
				link, html.EscapeString(name))
			continue
		}
		size := ""
		if info, err := e.Info(); err == nil {
			size = humanSize(info.Size())
		}
		fmt.Fprintf(w, `<li><a href="%s">%s</a><span class="s">%s</span>`,
			link, html.EscapeString(name), size)
		if c.PS4IP != "" && strings.EqualFold(filepath.Ext(name), ".pkg") {
			full := path.Join(urlPath, name)
			jsonPath, _ := json.Marshal(full)
			fmt.Fprintf(w, `<button onclick="inst(this,%s)">Instalar</button>`,
				html.EscapeString(string(jsonPath)))
		}
		fmt.Fprint(w, "</li>")
	}
	fmt.Fprint(w, `</ul><script>
function inst(btn, p){
  var m = document.getElementById('msg');
  btn.disabled = true; btn.textContent = 'Enviando...';
  m.style.display = 'block'; m.textContent = 'Enviando ' + p + ' para o PS4...';
  fetch('/_install_v2', {method:'POST', headers:{'Content-Type':'application/json'},
    body: JSON.stringify({path: p})})
   .then(function(r){ return r.text(); })
   .then(function(t){ m.textContent = t; })
   .catch(function(e){ m.textContent = 'Erro: ' + e; })
   .then(function(){ btn.textContent = 'Instalar'; btn.disabled = false; });
}
</script></body></html>`)
	return nil
}
