// Servidor de arquivos para transferir arquivos do PC para o PS4.
//
// Tudo se configura pela web (pasta dos jogos, IP do PS4, porta do RPI):
// basta rodar o exe e abrir http://localhost:8080/ (interface em web/,
// ver ui.go; a listagem de arquivos antiga fica em /_arquivos).
//
// Com o PS4 configurado, a listagem ganha um botao "Instalar" nos .pkg.
// Dois caminhos coexistem:
//   - /_install (legado): POST ao Remote PKG Installer (precisa app aberto).
//   - /_install_v2 (novo): envia payload ao BinLoader do GoldHEN, usando o
//     pacote ./installer. Instala em background, sem app aberto no console.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"ps4fileserver/installer"
)

type config struct {
	Root    string `json:"root"`
	PS4IP   string `json:"ps4_ip"`
	RPIPort int    `json:"rpi_port"`
}

var (
	cfgMu      sync.RWMutex
	cfg        config
	cfgPath    string
	serverPort int
)

func getCfg() config {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return cfg
}

func saveCfg(c config) error {
	cfgMu.Lock()
	cfg = c
	cfgMu.Unlock()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(cfgPath, data, 0644)
}

func loadCfg() {
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return
	}
	var c config
	if err := json.Unmarshal(data, &c); err != nil {
		log.Printf("config.json invalido, ignorando: %v", err)
		return
	}
	cfg = c
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n/div >= unit && exp < 3 {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func localIPs() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() || ipnet.IP.IsLinkLocalUnicast() {
			continue
		}
		if ip4 := ipnet.IP.To4(); ip4 != nil {
			out = append(out, ip4.String())
		}
	}
	sort.Strings(out)
	return out
}

// outboundIP descobre qual IP local roteia ate o destino, para montar uma
// URL que o PS4 consiga alcancar mesmo com varios adaptadores no PC.
func outboundIP(target string) string {
	conn, err := net.Dial("udp", net.JoinHostPort(target, "80"))
	if err != nil {
		if ips := localIPs(); len(ips) > 0 {
			return ips[0]
		}
		return "127.0.0.1"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

// resolve converte um caminho da URL em caminho local, barrando escapes da
// pasta compartilhada.
func resolve(root, urlPath string) (string, error) {
	rel := filepath.FromSlash(strings.TrimPrefix(urlPath, "/"))
	local := filepath.Join(root, rel)
	if local != root && !strings.HasPrefix(local, root+string(filepath.Separator)) {
		return "", fmt.Errorf("fora da pasta compartilhada")
	}
	return local, nil
}

const css = `<style>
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

func configPage(w http.ResponseWriter) {
	c := getCfg()
	fmt.Fprintf(w, `<!DOCTYPE html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Configuracao</title>%s</head><body>
<div id="msg"></div>
<h2>Configuracao</h2>
<div class="sub"><a href="/">&larr; voltar para os arquivos</a></div>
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
		css, html.EscapeString(c.Root), html.EscapeString(c.PS4IP), c.RPIPort)
}

func parseCfgBody(r *http.Request) (config, error) {
	var c config
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		return c, fmt.Errorf("dados invalidos")
	}
	c.Root = strings.TrimSpace(c.Root)
	c.PS4IP = strings.TrimSpace(c.PS4IP)
	if c.RPIPort <= 0 || c.RPIPort > 65535 {
		c.RPIPort = 12801
	}
	return c, nil
}

func handleConfigSave(w http.ResponseWriter, r *http.Request) {
	c, err := parseCfgBody(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if c.Root == "" {
		http.Error(w, "Informe a pasta dos jogos.", http.StatusBadRequest)
		return
	}
	abs, err := filepath.Abs(c.Root)
	if err != nil {
		http.Error(w, "Caminho invalido: "+err.Error(), http.StatusBadRequest)
		return
	}
	info, err := os.Stat(abs)
	if err != nil {
		http.Error(w, "Pasta nao encontrada:\n"+abs, http.StatusBadRequest)
		return
	}
	if !info.IsDir() {
		http.Error(w, "Isso nao e uma pasta:\n"+abs, http.StatusBadRequest)
		return
	}
	c.Root = abs
	if err := saveCfg(c); err != nil {
		http.Error(w, "Nao consegui salvar o config.json:\n"+err.Error(),
			http.StatusInternalServerError)
		return
	}
	log.Printf("config salva: root=%s ps4=%s rpi=%d", c.Root, c.PS4IP, c.RPIPort)
	fmt.Fprintf(w, "Salvo.\n\nPasta: %s\nPS4: %s:%d\n\nJa vale agora, sem reiniciar o programa.",
		c.Root, c.PS4IP, c.RPIPort)
}

func handleTest(w http.ResponseWriter, r *http.Request) {
	c, err := parseCfgBody(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if c.PS4IP == "" {
		http.Error(w, "Informe o IP do PS4.", http.StatusBadRequest)
		return
	}
	target := fmt.Sprintf("http://%s:%d/api/is_exists", c.PS4IP, c.RPIPort)
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Post(target, "application/json",
		strings.NewReader(`{"title_id":"CUSA00000"}`))
	if err != nil {
		fmt.Fprintf(w, "NAO conectou em %s:%d\n\n%v\n\n"+
			"Confira: o Remote PKG Installer esta ABERTO e em foco no PS4? A porta esta certa?",
			c.PS4IP, c.RPIPort, err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	fmt.Fprintf(w, "Conectou em %s:%d\n\nResposta do PS4 (HTTP %d):\n%s",
		c.PS4IP, c.RPIPort, resp.StatusCode, strings.TrimSpace(string(body)))
}

func listDir(w http.ResponseWriter, c config, urlPath, localDir string) error {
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
		html.EscapeString(urlPath), css, html.EscapeString(urlPath))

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

func handleInstall(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.PS4IP == "" {
		http.Error(w, "IP do PS4 nao configurado. Abra a pagina de configuracao.",
			http.StatusBadRequest)
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "json invalido", http.StatusBadRequest)
		return
	}

	local, err := resolve(c.Root, req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if info, err := os.Stat(local); err != nil || info.IsDir() {
		http.Error(w, "arquivo nao encontrado", http.StatusNotFound)
		return
	}

	// Monta a URL que o PS4 vai buscar, escapando cada segmento.
	var segs []string
	for _, s := range strings.Split(strings.Trim(req.Path, "/"), "/") {
		segs = append(segs, url.PathEscape(s))
	}
	pkgURL := fmt.Sprintf("http://%s:%d/%s",
		outboundIP(c.PS4IP), serverPort, strings.Join(segs, "/"))

	payload, _ := json.Marshal(map[string]any{
		"type":     "direct",
		"packages": []string{pkgURL},
	})

	target := fmt.Sprintf("http://%s:%d/api/install", c.PS4IP, c.RPIPort)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(target, "application/json", bytes.NewReader(payload))
	if err != nil {
		msg := fmt.Sprintf("Falha ao falar com o PS4 (%s):\n%v\n\n"+
			"Verifique se o Remote PKG Installer esta ABERTO e em foco no console.",
			target, err)
		http.Error(w, msg, http.StatusBadGateway)
		log.Printf("install ERRO %s: %v", req.Path, err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))

	log.Printf("install -> %s | PS4 respondeu %d: %s", pkgURL, resp.StatusCode,
		strings.TrimSpace(string(body)))
	fmt.Fprintf(w, "URL enviada: %s\n\nPS4 respondeu (HTTP %d):\n%s",
		pkgURL, resp.StatusCode, strings.TrimSpace(string(body)))
}

// handleInstallV2 instala pelo BinLoader do GoldHEN, sem precisar do RPI
// aberto no console. Usa o pacote installer para enviar o payload e disparar
// o download no proprio PS4. Retorna o log passo a passo na resposta.
func handleInstallV2(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.PS4IP == "" {
		http.Error(w, "IP do PS4 nao configurado. Abra a pagina de configuracao.",
			http.StatusBadRequest)
		return
	}

	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "json invalido", http.StatusBadRequest)
		return
	}

	local, err := resolve(c.Root, req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if info, err := os.Stat(local); err != nil || info.IsDir() {
		http.Error(w, "arquivo nao encontrado", http.StatusNotFound)
		return
	}

	// Le metadata direto do PKG (TITLE, CONTENT_ID, CATEGORY, icone).
	pkgInfo, err := installer.ReadPkgInfo(local)
	if err != nil {
		http.Error(w, "falha lendo PKG: "+err.Error(), http.StatusInternalServerError)
		log.Printf("install v2 ERRO lendo %s: %v", local, err)
		return
	}

	// Monta a URL que o PS4 vai buscar, escapando cada segmento.
	var segs []string
	for _, s := range strings.Split(strings.Trim(req.Path, "/"), "/") {
		segs = append(segs, url.PathEscape(s))
	}
	pcIP := outboundIP(c.PS4IP)
	pkgInfo.URL = fmt.Sprintf("http://%s:%d/%s", pcIP, serverPort, strings.Join(segs, "/"))

	// Coleta o log do installer para devolver na resposta.
	var logBuf strings.Builder
	cfg := installer.Config{
		PS4IP: c.PS4IP,
		PCIP:  pcIP,
		Info:  pkgInfo,
		Log: func(s string) {
			logBuf.WriteString(s)
			logBuf.WriteString("\n")
			log.Printf("[installer] %s", s)
		},
	}

	if err := installPkg(cfg); err != nil {
		msg := fmt.Sprintf("Falha ao instalar:\n%v\n\nLog:\n%s", err, logBuf.String())
		http.Error(w, msg, http.StatusBadGateway)
		log.Printf("install v2 ERRO %s: %v", req.Path, err)
		return
	}

	log.Printf("install v2 OK -> %s (%s)", pkgInfo.ContentID, pkgInfo.FriendlyName)
	fmt.Fprintf(w,
		"Instalacao disparada no PS4 (em background).\n\n"+
			"Jogo: %s\nContent ID: %s\nTipo: %s\nTamanho: %d bytes\nURL servida: %s\n\n"+
			"Log passo a passo:\n%s",
		pkgInfo.FriendlyName, pkgInfo.ContentID, pkgInfo.PkgType,
		pkgInfo.PackageSize, pkgInfo.URL, logBuf.String())
}

func handleFiles(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.Root == "" {
		http.Redirect(w, r, "/_config", http.StatusSeeOther)
		return
	}

	local, err := resolve(c.Root, r.URL.Path)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		log.Printf("403 %s", r.URL.Path)
		return
	}

	info, err := os.Stat(local)
	if err != nil {
		http.NotFound(w, r)
		log.Printf("404 %s", r.URL.Path)
		return
	}

	if info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			return
		}
		if err := listDir(w, c, r.URL.Path, local); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		log.Printf("200 %s (listagem)", r.URL.Path)
		return
	}

	log.Printf("200 %s (%s)", r.URL.Path, humanSize(info.Size()))
	// Downloads de .pkg entram no painel de transferencias da interface.
	if r.Method == http.MethodGet && strings.EqualFold(filepath.Ext(local), ".pkg") {
		if rel, err := filepath.Rel(c.Root, local); err == nil {
			t := trackTransfer(filepath.ToSlash(rel), local, clientIP(r), info.Size())
			w = countingWriter{w, t}
		}
	}
	http.ServeFile(w, r, local)
}

// newMux registra todas as rotas.
func newMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/_config", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleConfigSave(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		configPage(w)
	})
	mux.HandleFunc("/_test", handleTest)
	mux.HandleFunc("/_install", handleInstall)
	mux.HandleFunc("/_install_v2", handleInstallV2)
	mux.HandleFunc("/api/games", handleAPIGames)
	mux.HandleFunc("/api/icon", handleAPIIcon)
	mux.HandleFunc("/api/cover", handleAPICover)
	mux.HandleFunc("/api/install", handleAPIInstall)
	mux.HandleFunc("/api/status", handleAPIStatus)
	mux.HandleFunc("/api/transfers", handleAPITransfers)
	mux.HandleFunc("/api/probe", handleAPIProbe)
	mux.Handle("/_ui/", handleUIAsset())
	mux.HandleFunc("/_arquivos", handleFilesRoot)
	mux.HandleFunc("/", handleRoot)
	return withSeen(mux)
}

func main() {
	port := flag.Int("port", 8080, "porta deste servidor")
	flag.Parse()
	serverPort = *port

	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	cfgPath = filepath.Join(filepath.Dir(exe), "config.json")

	cfg = config{RPIPort: 12801}
	loadCfg()

	c := getCfg()
	log.Printf("config: %s", cfgPath)
	if c.Root == "" {
		log.Printf("nenhuma pasta configurada ainda - configure na pagina web")
	} else {
		log.Printf("pasta: %s", c.Root)
	}
	if c.PS4IP != "" {
		log.Printf("PS4: %s:%d", c.PS4IP, c.RPIPort)
	}
	log.Printf("Abra no navegador: http://localhost:%d/", *port)
	for _, ip := range localIPs() {
		log.Printf("  ou pela rede: http://%s:%d/", ip, *port)
	}
	if err := http.ListenAndServe(fmt.Sprintf("0.0.0.0:%d", *port), newMux()); err != nil {
		log.Fatal(err)
	}
}
