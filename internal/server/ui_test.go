package server

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"ps4fileserver/internal/config"
	"ps4fileserver/web"
	"regexp"
	"strings"
	"testing"
)

func TestHandleRootServeAInterface(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{Root: t.TempDir()})
	w := do(s.handleRoot, "GET", "/", "")
	expectStatus(t, w, 200)
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	expectBody(t, w, "<title>KST Loja</title>", "/_ui/app.css", "/_ui/app.js")

	// Fora da raiz continua sendo arquivo/pasta.
	expectStatus(t, do(s.handleRoot, "GET", "/nao-existe.pkg", ""), 404)
}

func TestHandleRootSemInterfaceEmbutida(t *testing.T) {
	s := newTestServer(t)
	s.web = os.DirFS(t.TempDir())
	expectStatus(t, do(s.handleRoot, "GET", "/", ""), 500)
}

func TestHandleUIAsset(t *testing.T) {
	s := newTestServer(t)
	h := s.handleUIAsset()
	for _, name := range []string{"app.css", "app.js"} {
		w := do(h.ServeHTTP, "GET", "/_ui/"+name, "")
		expectStatus(t, w, 200)
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s sem no-cache", name)
		}
	}
	expectStatus(t, do(h.ServeHTTP, "GET", "/_ui/nao-existe.js", ""), 404)
}

func TestHandleFilesRoot(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{})
	w := do(s.handleFilesRoot, "GET", "/_arquivos", "")
	expectStatus(t, w, http.StatusSeeOther)
	if w.Header().Get("Location") != "/" {
		t.Errorf("Location = %q", w.Header().Get("Location"))
	}

	root := makeRoot(t, map[string][]byte{"a.pkg": game("A", nil)})
	s.setCfg(t, config.Config{Root: root})
	w = do(s.handleFilesRoot, "GET", "/_arquivos", "")
	expectStatus(t, w, 200)
	expectBody(t, w, "a.pkg")
	if strings.Contains(w.Body.String(), `class="d">../`) {
		t.Errorf("a raiz nao tem pasta acima")
	}

	s.setCfg(t, config.Config{Root: filepath.Join(root, "a.pkg")}) // arquivo, nao pasta
	expectStatus(t, do(s.handleFilesRoot, "GET", "/_arquivos", ""), 500)
}

// Todo $('id') do app.js precisa existir no index.html: pega id renomeado
// de um lado so.
func TestInterfaceIDsBatem(t *testing.T) {
	page, _ := fs.ReadFile(web.FS, "index.html")
	js, _ := fs.ReadFile(web.FS, "app.js")
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bid="([^"]+)"`).FindAllStringSubmatch(string(page), -1) {
		if ids[m[1]] {
			t.Errorf("id repetido no index.html: %s", m[1])
		}
		ids[m[1]] = true
	}
	used := regexp.MustCompile(`\$\('([A-Za-z0-9_-]+)'\)`).FindAllStringSubmatch(string(js), -1)
	if len(used) < 20 {
		t.Fatalf("achou so %d usos de $('...') no app.js; o regex quebrou?", len(used))
	}
	for _, m := range used {
		if !ids[m[1]] {
			t.Errorf("app.js usa $('%s') mas o index.html nao tem esse id", m[1])
		}
	}
}

// O app.js nunca joga dado do servidor como HTML.
func TestInterfaceSemInnerHTML(t *testing.T) {
	js, _ := fs.ReadFile(web.FS, "app.js")
	if strings.Contains(string(js), "innerHTML") || strings.Contains(string(js), "insertAdjacentHTML") {
		t.Errorf("app.js usa innerHTML: nomes de PKG viriam como HTML (XSS)")
	}
}
