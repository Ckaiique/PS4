package server

import (
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ps4fileserver/internal/config"
	"ps4fileserver/internal/installer"
	"ps4fileserver/internal/testpkg"
	"ps4fileserver/web"
)

// newTestServer cria um Server isolado: config.json numa pasta temporaria,
// porta 8080 e a interface embutida de verdade. Sem estado compartilhado
// entre testes.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	return New(config.Open(filepath.Join(t.TempDir(), "config.json")), 8080, web.FS)
}

// setCfg troca a config do servidor de teste.
func (s *Server) setCfg(t *testing.T, c config.Config) {
	t.Helper()
	if err := s.cfg.Save(c); err != nil {
		t.Fatal(err)
	}
}

// fakeInstall troca o installer.Install; guarda a Config recebida e devolve err.
func fakeInstall(t *testing.T, s *Server, err error) *installer.Config {
	t.Helper()
	got := new(installer.Config)
	s.install = func(c installer.Config) error {
		*got = c
		if c.Log != nil {
			c.Log("passo falso")
		}
		return err
	}
	return got
}

// fakeClock e o relogio do servidor de teste; avanca com advance().
type fakeClock struct{ t time.Time }

func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func useFakeClock(t *testing.T, s *Server) *fakeClock {
	t.Helper()
	c := &fakeClock{t: time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)}
	s.now = func() time.Time { return c.t }
	return c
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
