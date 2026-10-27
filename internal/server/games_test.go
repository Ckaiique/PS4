package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"ps4fileserver/internal/config"
	"strconv"
	"testing"
)

func TestHandleAPIGames(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{
		"raiz.pkg":               game("charlie", redIcon),
		"ferramentas/Ferr.pkg":   game("Alfa", nil),
		"Emuladores/emu.PKG":     game("bravo", redIcon),
		"ps4/sub/fundo.pkg":      game("Delta", nil),
		"quebrado.pkg":           []byte("nao e pkg"),
		"leiame.txt":             []byte("ignorar"),
		"ferramentas/notas.json": []byte("{}"),
		"meta.json": []byte(`{
			"raiz.pkg": {"description": "Descricao do meta"},
			"ps4/sub/fundo.pkg": {"category": "Utilitarios", "description": ""}
		}`),
	})
	s.setCfg(t, config.Config{Root: root})

	w := do(s.handleAPIGames, "GET", "/api/games", "")
	expectStatus(t, w, 200)
	if cl := w.Header().Get("Content-Length"); cl != strconv.Itoa(w.Body.Len()) {
		t.Errorf("Content-Length = %q, corpo tem %d bytes (o app PS4 nao entende chunked)", cl, w.Body.Len())
	}
	var games []gameEntry
	if err := json.Unmarshal(w.Body.Bytes(), &games); err != nil {
		t.Fatalf("json: %v", err)
	}

	// Ordem por nome sem diferenciar maiusculas; o PKG quebrado fica de fora.
	wantNames := []string{"Alfa", "bravo", "charlie", "Delta"}
	if len(games) != len(wantNames) {
		t.Fatalf("vieram %d jogos: %+v", len(games), games)
	}
	byID := map[string]gameEntry{}
	for i, g := range games {
		if g.Name != wantNames[i] {
			t.Errorf("posicao %d = %q, esperado %q", i, g.Name, wantNames[i])
		}
		byID[g.ID] = g
	}

	check := func(id, cat, desc string, icon bool) {
		t.Helper()
		g, ok := byID[id]
		if !ok {
			t.Fatalf("faltou %q", id)
		}
		if g.Category != cat || g.Description != desc {
			t.Errorf("%s: categoria %q descricao %q; esperado %q %q", id, g.Category, g.Description, cat, desc)
		}
		if (g.IconURL != "") != icon {
			t.Errorf("%s: icon_url = %q", id, g.IconURL)
		}
		if g.ContentID == "" || g.PkgType != "PS4GD" || g.Size <= 0 {
			t.Errorf("%s: metadados incompletos %+v", id, g)
		}
	}
	check("raiz.pkg", "PS4", "Descricao do meta", true)
	check("ferramentas/Ferr.pkg", "Utilitarios", "", false)
	check("Emuladores/emu.PKG", "Emuladores", "", true)
	check("ps4/sub/fundo.pkg", "Utilitarios", "", false)
	if byID["Emuladores/emu.PKG"].IconURL != "/api/icon?path=Emuladores%2Femu.PKG" {
		t.Errorf("icon_url mal escapada: %q", byID["Emuladores/emu.PKG"].IconURL)
	}
}

func TestHandleAPIGamesVazioESemPasta(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{})
	w := do(s.handleAPIGames, "GET", "/api/games", "")
	expectStatus(t, w, 400)
	expectBody(t, w, `"error"`)

	s.setCfg(t, config.Config{Root: t.TempDir()})
	w = do(s.handleAPIGames, "GET", "/api/games", "")
	expectStatus(t, w, 200)
	if w.Body.String() != "[]" {
		t.Errorf("lista vazia deveria ser [] (e nao null); veio %q", w.Body.String())
	}
}

func TestHandleAPIIcon(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{
		"com.pkg":      game("Com", redIcon),
		"sem.pkg":      game("Sem", nil),
		"quebrado.pkg": []byte("x"),
	})
	s.setCfg(t, config.Config{})
	expectStatus(t, do(s.handleAPIIcon, "GET", "/api/icon?path=com.pkg", ""), 400)

	s.setCfg(t, config.Config{Root: root})
	expectStatus(t, do(s.handleAPIIcon, "GET", "/api/icon", ""), 400)
	expectStatus(t, do(s.handleAPIIcon, "GET", "/api/icon?path=../x.pkg", ""), 403)
	expectStatus(t, do(s.handleAPIIcon, "GET", "/api/icon?path=quebrado.pkg", ""), 404)
	expectStatus(t, do(s.handleAPIIcon, "GET", "/api/icon?path=sem.pkg", ""), 404)

	w := do(s.handleAPIIcon, "GET", "/api/icon?path=com.pkg", "")
	expectStatus(t, w, 200)
	if w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), redIcon) {
		t.Errorf("icone errado: tipo %q, %d bytes", w.Header().Get("Content-Type"), w.Body.Len())
	}
}

func TestHandleAPIInstall(t *testing.T) {
	s := newTestServer(t)
	root := makeRoot(t, map[string][]byte{
		"pasta/Meu Jogo.pkg": game("Meu Jogo", redIcon),
		"quebrado.pkg":       []byte("x"),
	})

	s.setCfg(t, config.Config{Root: root})
	expectStatus(t, do(s.handleAPIInstall, "POST", "/api/install", `{"id":"pasta/Meu Jogo.pkg"}`), 400)

	s.setCfg(t, config.Config{Root: root, PS4IP: "127.0.0.1"})
	got := fakeInstall(t, s, nil)
	expectStatus(t, do(s.handleAPIInstall, "POST", "/api/install", "{"), 400)
	expectStatus(t, do(s.handleAPIInstall, "POST", "/api/install", `{"id":""}`), 400)
	expectStatus(t, do(s.handleAPIInstall, "POST", "/api/install", `{"id":"../x.pkg"}`), 403)
	expectStatus(t, do(s.handleAPIInstall, "POST", "/api/install", `{"id":"nao.pkg"}`), 404)
	expectStatus(t, do(s.handleAPIInstall, "POST", "/api/install", `{"id":"pasta"}`), 404)
	expectStatus(t, do(s.handleAPIInstall, "POST", "/api/install", `{"id":"quebrado.pkg"}`), 500)

	w := do(s.handleAPIInstall, "POST", "/api/install", `{"id":"pasta/Meu Jogo.pkg"}`)
	expectStatus(t, w, 200)
	var ok struct {
		OK        bool     `json:"ok"`
		Name      string   `json:"name"`
		ContentID string   `json:"content_id"`
		URL       string   `json:"url"`
		Log       []string `json:"log"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &ok); err != nil {
		t.Fatal(err)
	}
	if !ok.OK || ok.Name != "Meu Jogo" || ok.ContentID == "" || len(ok.Log) != 1 {
		t.Errorf("resposta inesperada: %+v", ok)
	}
	if ok.URL != "http://127.0.0.1:8080/pasta/Meu%20Jogo.pkg" || got.Info.URL != ok.URL {
		t.Errorf("URL = %q (installer recebeu %q)", ok.URL, got.Info.URL)
	}

	fakeInstall(t, s, errors.New("PS4 nao conectou de volta"))
	w = do(s.handleAPIInstall, "POST", "/api/install", `{"id":"pasta/Meu Jogo.pkg"}`)
	expectStatus(t, w, http.StatusBadGateway)
	var fail struct {
		OK    bool     `json:"ok"`
		Error string   `json:"error"`
		Log   []string `json:"log"`
	}
	json.Unmarshal(w.Body.Bytes(), &fail)
	if fail.OK || fail.Error != "PS4 nao conectou de volta" || len(fail.Log) != 1 {
		t.Errorf("falha mal reportada: %+v", fail)
	}
}

func TestWriteJSONNaoSerializavel(t *testing.T) {
	w := do(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"canal": make(chan int)})
	}, "GET", "/", "")
	expectStatus(t, w, 500)
}
