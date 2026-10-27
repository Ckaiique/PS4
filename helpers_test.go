package main

import (
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ps4fileserver/installer"
	"ps4fileserver/internal/testpkg"
)

// setCfg troca a config global durante o teste e restaura no fim. O
// config.json vai para uma pasta temporaria.
func setCfg(t *testing.T, c config) {
	t.Helper()
	cfgMu.Lock()
	old, oldPath, oldPort := cfg, cfgPath, serverPort
	cfg = c
	cfgPath = filepath.Join(t.TempDir(), "config.json")
	serverPort = 8080
	cfgMu.Unlock()
	t.Cleanup(func() {
		cfgMu.Lock()
		cfg, cfgPath, serverPort = old, oldPath, oldPort
		cfgMu.Unlock()
	})
}

// fakeInstall troca o installPkg; guarda a Config recebida e devolve err.
func fakeInstall(t *testing.T, err error) *installer.Config {
	t.Helper()
	got := new(installer.Config)
	old := installPkg
	installPkg = func(c installer.Config) error {
		*got = c
		if c.Log != nil {
			c.Log("passo falso")
		}
		return err
	}
	t.Cleanup(func() { installPkg = old })
	return got
}

var redIcon = testpkg.PNG(8, 8, color.NRGBA{200, 10, 10, 255})

// makeRoot cria uma pasta de jogos com os arquivos dados (caminho -> bytes).
func makeRoot(t *testing.T, files map[string][]byte) string {
	t.Helper()
	root := t.TempDir()
	for rel, data := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func game(title string, icon []byte) []byte {
	return testpkg.Game(title, "IV0000-TEST00001_00-JOGOTESTE0000000", "gd", icon)
}

// do executa o handler com uma requisicao e devolve a resposta gravada.
func do(h http.HandlerFunc, method, target, body string) *httptest.ResponseRecorder {
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func expectStatus(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("status = %d, esperado %d; corpo: %s", w.Code, code, w.Body.String())
	}
}

func expectBody(t *testing.T, w *httptest.ResponseRecorder, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(w.Body.String(), p) {
			t.Errorf("corpo sem %q:\n%s", p, w.Body.String())
		}
	}
}
