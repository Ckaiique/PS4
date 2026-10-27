package server

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"ps4fileserver/internal/config"
	"strconv"
	"strings"
	"testing"
)

func TestHumanSize(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{5 << 20, "5.0 MB"},
		{3 << 30, "3.0 GB"},
		{2 << 40, "2.0 TB"},
		{5 << 50, "5120.0 TB"}, // acima de TB continua em TB
	}
	for _, c := range cases {
		if got := humanSize(c.n); got != c.want {
			t.Errorf("humanSize(%d) = %q, esperado %q", c.n, got, c.want)
		}
	}
}

func TestResolve(t *testing.T) {
	root := t.TempDir()
	ok := []struct{ in, want string }{
		{"/", root},
		{"/jogo.pkg", filepath.Join(root, "jogo.pkg")},
		{"/a/b/c.pkg", filepath.Join(root, "a", "b", "c.pkg")},
		{"/a/../b.pkg", filepath.Join(root, "b.pkg")},
	}
	for _, c := range ok {
		got, err := resolve(root, c.in)
		if err != nil || got != c.want {
			t.Errorf("resolve(%q) = %q, %v; esperado %q", c.in, got, err, c.want)
		}
	}
	bad := []string{
		"/../fora.txt",
		"/../../etc/passwd",
		"/a/../../fora",
		"/../" + filepath.Base(root) + "2/irma.txt", // pasta irma com o mesmo prefixo
	}
	for _, in := range bad {
		if got, err := resolve(root, in); err == nil {
			t.Errorf("resolve(%q) deveria barrar; deu %q", in, got)
		}
	}
}

func TestLocalIPs(t *testing.T) {
	for _, ip := range localIPs() {
		p := net.ParseIP(ip)
		if p == nil || p.To4() == nil {
			t.Errorf("%q nao e IPv4", ip)
		}
		if p.IsLoopback() || p.IsLinkLocalUnicast() {
			t.Errorf("%q deveria ter sido filtrado", ip)
		}
	}
}

func TestOutboundIP(t *testing.T) {
	if got := outboundIP("127.0.0.1"); got != "127.0.0.1" {
		t.Errorf("outboundIP(127.0.0.1) = %q", got)
	}
	// Destino invalido: cai para um IP local (ou 127.0.0.1), nunca vazio.
	if got := outboundIP("nao-existe.invalid"); net.ParseIP(got) == nil {
		t.Errorf("outboundIP com destino invalido = %q, esperado um IP", got)
	}
}

func TestDecodeConfig(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"root":"  D:\\jogos ","ps4_ip":" 1.2.3.4 ","rpi_port":0}`))
	c, err := decodeConfig(r)
	if err != nil {
		t.Fatal(err)
	}
	// Normalize (testado no pacote config) e aplicado.
	if c.Root != `D:\jogos` || c.PS4IP != "1.2.3.4" || c.RPIPort != config.DefaultRPIPort {
		t.Errorf("config nao normalizada: %+v", c)
	}
	r = httptest.NewRequest("POST", "/", strings.NewReader(`nao e json`))
	if _, err := decodeConfig(r); err == nil {
		t.Errorf("json invalido deveria dar erro")
	}
}

func TestHandleConfigGET(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{Root: `D:\x`, RPIPort: 12800})
	w := do(s.handleConfig, "GET", "/_config", "")
	expectStatus(t, w, 200)
	expectBody(t, w, "Configuracao", "12800")
}

func TestHandleConfigSave(t *testing.T) {
	s := newTestServer(t)
	root := t.TempDir()
	file := filepath.Join(root, "arquivo.txt")
	os.WriteFile(file, []byte("x"), 0644)
	body := func(r string) string {
		b, _ := json.Marshal(map[string]any{"root": r, "ps4_ip": "10.0.0.5", "rpi_port": 12800})
		return string(b)
	}

	s.setCfg(t, config.Config{})
	expectStatus(t, do(s.handleConfigSave, "POST", "/_config", "{"), 400)
	expectStatus(t, do(s.handleConfigSave, "POST", "/_config", body("")), 400)
	w := do(s.handleConfigSave, "POST", "/_config", body(filepath.Join(root, "nao-existe")))
	expectStatus(t, w, 400)
	expectBody(t, w, "Pasta nao encontrada")
	w = do(s.handleConfigSave, "POST", "/_config", body(file))
	expectStatus(t, w, 400)
	expectBody(t, w, "nao e uma pasta")

	w = do(s.handleConfigSave, "POST", "/_config", body(root))
	expectStatus(t, w, 200)
	expectBody(t, w, "Salvo", root)
	if c := s.cfg.Get(); c.Root != root || c.PS4IP != "10.0.0.5" || c.RPIPort != 12800 {
		t.Errorf("config nao foi aplicada: %+v", c)
	}
	if _, err := os.Stat(s.cfg.Path()); err != nil {
		t.Errorf("config.json nao foi gravado: %v", err)
	}

	s.cfg = config.Open(filepath.Join(t.TempDir(), "nao-existe", "config.json"))
	expectStatus(t, do(s.handleConfigSave, "POST", "/_config", body(root)), 500)
}

func TestConfigPageEscapaValores(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{Root: `<script>alert(1)</script>`, PS4IP: `"><b>`, RPIPort: 12801})
	w := httptest.NewRecorder()
	writeConfigPage(w, s.cfg.Get())
	if strings.Contains(w.Body.String(), "<script>alert") || strings.Contains(w.Body.String(), `"><b>`) {
		t.Errorf("valores da config nao foram escapados no HTML")
	}
	expectBody(t, w, "&lt;script&gt;", "12801")
}

// fakeRPI sobe um servidor HTTP no lugar do Remote PKG Installer e devolve
// o host e a porta. Guarda o ultimo corpo recebido em *got.
func fakeRPI(t *testing.T, status int, reply string, got *string) (string, int) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if got != nil {
			*got = r.URL.Path + " " + string(b)
		}
		w.WriteHeader(status)
		io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p, _ := strconv.Atoi(port)
	return host, p
}

func closedPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}

func TestHandleTest(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{})
	expectStatus(t, do(s.handleTestRPI, "POST", "/_test", "{"), 400)
	expectStatus(t, do(s.handleTestRPI, "POST", "/_test", `{"ps4_ip":""}`), 400)

	var got string
	host, port := fakeRPI(t, 200, `{"status":"success"}`, &got)
	w := do(s.handleTestRPI, "POST", "/_test", `{"ps4_ip":"`+host+`","rpi_port":`+strconv.Itoa(port)+`}`)
	expectStatus(t, w, 200)
	expectBody(t, w, "Conectou", `"status":"success"`)
	if !strings.HasPrefix(got, "/api/is_exists ") {
		t.Errorf("RPI recebeu %q", got)
	}

	w = do(s.handleTestRPI, "POST", "/_test", `{"ps4_ip":"127.0.0.1","rpi_port":`+strconv.Itoa(closedPort(t))+`}`)
	expectBody(t, w, "NAO conectou")
}

func TestHandleFilesSemPasta(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{})
	w := do(s.handleFiles, "GET", "/", "")
	expectStatus(t, w, http.StatusSeeOther)
	if w.Header().Get("Location") != "/_config" {
		t.Errorf("deveria redirecionar para /_config; foi para %q", w.Header().Get("Location"))
	}
}

func TestHandleFilesListagem(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{
		"b-jogo.PKG":        game("B", nil),
		"a-leiame.txt":      []byte("oi"),
		"Zpasta/dentro.pkg": game("Z", nil),
		"apasta/R&D.txt":    []byte("xss"),
	})

	s.setCfg(t, config.Config{Root: root})
	w := do(s.handleFiles, "GET", "/", "")
	expectStatus(t, w, 200)
	body := w.Body.String()
	// Pastas primeiro (sem diferenciar maiusculas), depois arquivos.
	ia, iz, il, ib := strings.Index(body, "apasta/"), strings.Index(body, "Zpasta/"),
		strings.Index(body, "a-leiame.txt"), strings.Index(body, "b-jogo.PKG")
	if !(ia < iz && iz < il && il < ib) {
		t.Errorf("ordem errada: apasta=%d Zpasta=%d leiame=%d jogo=%d", ia, iz, il, ib)
	}
	if strings.Contains(body, "Instalar</button>") {
		t.Errorf("sem IP do PS4 nao deveria haver botao Instalar")
	}
	expectBody(t, w, "configurar", "2 B")
	if strings.Contains(body, `href="../"`) {
		t.Errorf("a raiz nao deveria ter link para ../")
	}

	s.setCfg(t, config.Config{Root: root, PS4IP: "10.0.0.5"})
	w = do(s.handleFiles, "GET", "/", "")
	if n := strings.Count(w.Body.String(), "Instalar</button>"); n != 1 {
		t.Errorf("esperava 1 botao Instalar (so no .PKG); veio %d", n)
	}

	// Subpasta da raiz: o "../" leva para /_arquivos ("/" agora e a interface).
	w = do(s.handleFiles, "GET", "/apasta/", "")
	expectStatus(t, w, 200)
	expectBody(t, w, `href="/_arquivos"`, "R&amp;D.txt", `href="/"`)

	// Mais fundo, "../" volta uma pasta normalmente.
	os.MkdirAll(filepath.Join(root, "apasta", "funda"), 0755)
	w = do(s.handleFiles, "GET", "/apasta/funda/", "")
	expectStatus(t, w, 200)
	expectBody(t, w, `href="../"`)
}

func TestHandleFilesArquivoERedirecionamentos(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{"pasta/arquivo.txt": []byte("conteudo")})
	s.setCfg(t, config.Config{Root: root})

	w := do(s.handleFiles, "GET", "/pasta/arquivo.txt", "")
	expectStatus(t, w, 200)
	if w.Body.String() != "conteudo" {
		t.Errorf("download = %q", w.Body.String())
	}

	// O PS4 baixa PKGs em partes: Range precisa funcionar.
	r := httptest.NewRequest("GET", "/pasta/arquivo.txt", nil)
	r.Header.Set("Range", "bytes=2-4")
	rec := httptest.NewRecorder()
	s.handleFiles(rec, r)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "nte" {
		t.Errorf("Range: status %d corpo %q", rec.Code, rec.Body.String())
	}

	w = do(s.handleFiles, "GET", "/pasta", "")
	expectStatus(t, w, http.StatusMovedPermanently)
	if w.Header().Get("Location") != "/pasta/" {
		t.Errorf("Location = %q", w.Header().Get("Location"))
	}

	expectStatus(t, do(s.handleFiles, "GET", "/nao-existe.txt", ""), 404)

	r = httptest.NewRequest("GET", "/", nil)
	r.URL.Path = "/../segredo.txt" // o ServeMux limparia; aqui chega cru
	rec = httptest.NewRecorder()
	s.handleFiles(rec, r)
	expectStatus(t, rec, 403)
}

func TestListDirPastaInexistente(t *testing.T) {
	if err := writeDirPage(httptest.NewRecorder(), config.Config{}, "/", filepath.Join(t.TempDir(), "x")); err == nil {
		t.Errorf("listDir de pasta inexistente deveria dar erro")
	}
}

func TestHandleInstallLegado(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{"pasta/Meu Jogo.pkg": game("Meu Jogo", nil)})

	s.setCfg(t, config.Config{Root: root})
	expectStatus(t, do(s.handleInstallRPI, "POST", "/_install", `{"path":"/pasta/Meu Jogo.pkg"}`), 400)

	var got string
	host, port := fakeRPI(t, 200, `{"status":"success","task_id":1}`, &got)
	s.setCfg(t, config.Config{Root: root, PS4IP: host, RPIPort: port})
	expectStatus(t, do(s.handleInstallRPI, "POST", "/_install", "{"), 400)
	expectStatus(t, do(s.handleInstallRPI, "POST", "/_install", `{"path":"/../fora.pkg"}`), 403)
	expectStatus(t, do(s.handleInstallRPI, "POST", "/_install", `{"path":"/nao-existe.pkg"}`), 404)
	expectStatus(t, do(s.handleInstallRPI, "POST", "/_install", `{"path":"/pasta"}`), 404)

	w := do(s.handleInstallRPI, "POST", "/_install", `{"path":"/pasta/Meu Jogo.pkg"}`)
	expectStatus(t, w, 200)
	expectBody(t, w, "task_id", "/pasta/Meu%20Jogo.pkg")
	if !strings.HasPrefix(got, "/api/install ") || !strings.Contains(got, `"type":"direct"`) ||
		!strings.Contains(got, ":8080/pasta/Meu%20Jogo.pkg") {
		t.Errorf("RPI recebeu %q", got)
	}

	s.setCfg(t, config.Config{Root: root, PS4IP: "127.0.0.1", RPIPort: closedPort(t)})
	w = do(s.handleInstallRPI, "POST", "/_install", `{"path":"/pasta/Meu Jogo.pkg"}`)
	expectStatus(t, w, http.StatusBadGateway)
	expectBody(t, w, "Remote PKG Installer")
}

func TestHandleInstallV2(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{
		"pasta/Meu Jogo.pkg": game("Meu Jogo", redIcon),
		"quebrado.pkg":       []byte("nao e pkg"),
	})

	s.setCfg(t, config.Config{Root: root})
	expectStatus(t, do(s.handleInstallV2, "POST", "/_install_v2", `{"path":"/pasta/Meu Jogo.pkg"}`), 400)

	s.setCfg(t, config.Config{Root: root, PS4IP: "127.0.0.1"})
	got := fakeInstall(t, s, nil)
	expectStatus(t, do(s.handleInstallV2, "POST", "/_install_v2", "{"), 400)
	expectStatus(t, do(s.handleInstallV2, "POST", "/_install_v2", `{"path":"/../x.pkg"}`), 403)
	expectStatus(t, do(s.handleInstallV2, "POST", "/_install_v2", `{"path":"/nao.pkg"}`), 404)
	expectStatus(t, do(s.handleInstallV2, "POST", "/_install_v2", `{"path":"/quebrado.pkg"}`), 500)

	w := do(s.handleInstallV2, "POST", "/_install_v2", `{"path":"/pasta/Meu Jogo.pkg"}`)
	expectStatus(t, w, 200)
	expectBody(t, w, "Meu Jogo", "PS4GD", "passo falso")
	if got.PS4IP != "127.0.0.1" || got.PCIP != "127.0.0.1" {
		t.Errorf("IPs passados ao installer: ps4=%q pc=%q", got.PS4IP, got.PCIP)
	}
	if got.Info.URL != "http://127.0.0.1:8080/pasta/Meu%20Jogo.pkg" {
		t.Errorf("URL = %q", got.Info.URL)
	}
	if len(got.Info.IconData) == 0 {
		t.Errorf("o icone do PKG deveria ir junto")
	}

	fakeInstall(t, s, errors.New("BinLoader fora do ar"))
	w = do(s.handleInstallV2, "POST", "/_install_v2", `{"path":"/pasta/Meu Jogo.pkg"}`)
	expectStatus(t, w, http.StatusBadGateway)
	expectBody(t, w, "BinLoader fora do ar", "passo falso")
}

func TestNewMuxRotas(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{"j.pkg": game("J", redIcon)})
	s.setCfg(t, config.Config{Root: root, PS4IP: "127.0.0.1", RPIPort: 12801})
	fakeInstall(t, s, nil)
	mux := s.Handler()

	cases := []struct {
		method, path, body string
		code               int
		contains           string
	}{
		{"GET", "/_config", "", 200, "Configuracao"},
		{"POST", "/_config", `{"root":` + strconv.Quote(root) + `,"ps4_ip":"127.0.0.1"}`, 200, "Salvo"},
		{"POST", "/_test", `{}`, 400, "IP do PS4"},
		{"POST", "/_install", `{"path":"/nao.pkg"}`, 404, ""},
		{"POST", "/_install_v2", `{"path":"/j.pkg"}`, 200, "Instalacao disparada"},
		{"GET", "/api/games", "", 200, `"name":"J"`},
		{"GET", "/api/icon?path=j.pkg", "", 200, "PNG"},
		{"GET", "/api/cover?path=j.pkg&w=16&h=16", "", 200, ""},
		{"POST", "/api/install", `{"id":"j.pkg"}`, 200, `"ok":true`},
		{"GET", "/j.pkg", "", 200, ""},
		{"GET", "/", "", 200, "<title>KST Loja</title>"},
		{"GET", "/_ui/app.js", "", 200, "/api/games"},
		{"GET", "/_ui/app.css", "", 200, "--accent"},
		{"GET", "/_arquivos", "", 200, "j.pkg"},
		{"GET", "/api/status", "", 200, `"configured":true`},
		{"GET", "/api/transfers", "", 200, "["},
		{"GET", "/api/probe", "", 405, "POST"},
	}
	for _, c := range cases {
		var r *http.Request
		if c.body != "" {
			r = httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		} else {
			r = httptest.NewRequest(c.method, c.path, nil)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.contains) {
			t.Errorf("%s %s: status %d (esperado %d), corpo contem %q? %v",
				c.method, c.path, w.Code, c.code, c.contains, strings.Contains(w.Body.String(), c.contains))
		}
	}
}
