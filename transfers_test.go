package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fakeClock troca o relogio do pacote; o teste avanca com advance().
type fakeClock struct{ t time.Time }

func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func useFakeClock(t *testing.T) *fakeClock {
	t.Helper()
	c := &fakeClock{t: time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)}
	old := now
	now = func() time.Time { return c.t }
	t.Cleanup(func() { now = old })
	return c
}

func resetXfers(t *testing.T) {
	t.Helper()
	xferMu.Lock()
	xfers = map[string]*transfer{}
	xferMu.Unlock()
	t.Cleanup(func() {
		xferMu.Lock()
		xfers = map[string]*transfer{}
		xferMu.Unlock()
	})
}

func TestTrackTransferCriaEReaproveita(t *testing.T) {
	resetXfers(t)
	useFakeClock(t)
	root := makeRoot(t, map[string][]byte{"pasta/j.pkg": game("Jogo J", redIcon), "sem.pkg": []byte("x")})

	a := trackTransfer("pasta/j.pkg", root+"/pasta/j.pkg", "10.0.0.5", 1000)
	if a.Name != "Jogo J" || a.IconURL != "/api/icon?path=pasta%2Fj.pkg" || a.Size != 1000 {
		t.Errorf("registro novo: %+v", a)
	}
	if b := trackTransfer("pasta/j.pkg", root+"/pasta/j.pkg", "10.0.0.5", 1000); b != a {
		t.Errorf("mesmo cliente e PKG deveriam somar no mesmo registro")
	}
	if c := trackTransfer("pasta/j.pkg", root+"/pasta/j.pkg", "10.0.0.6", 1000); c == a {
		t.Errorf("outro cliente deveria ter registro proprio")
	}

	// Terminado: um novo pedido e um download novo.
	a.add(1000)
	if d := trackTransfer("pasta/j.pkg", root+"/pasta/j.pkg", "10.0.0.5", 1000); d == a || d.Sent != 0 {
		t.Errorf("depois de concluido deveria comecar outro registro")
	}

	// PKG ilegivel: usa o id como nome e fica sem icone.
	e := trackTransfer("sem.pkg", root+"/sem.pkg", "10.0.0.5", 1)
	if e.Name != "sem.pkg" || e.IconURL != "" {
		t.Errorf("PKG ilegivel: %+v", e)
	}
}

func TestTransferAddProgressoEVelocidade(t *testing.T) {
	resetXfers(t)
	clk := useFakeClock(t)
	x := trackTransfer("a.pkg", "nao-existe", "1.1.1.1", 10_000)

	x.add(1000)
	if x.Sent != 1000 || x.Speed != 0 || x.Done {
		t.Errorf("antes de 1 s nao mede velocidade: %+v", x)
	}
	clk.advance(2 * time.Second)
	x.add(3000)
	if x.Speed != 2000 { // 4000 bytes em 2 s
		t.Errorf("velocidade = %v, esperado 2000", x.Speed)
	}
	clk.advance(500 * time.Millisecond)
	x.add(1000)
	if x.Speed != 2000 {
		t.Errorf("janela de menos de 1 s nao deveria mudar a velocidade: %v", x.Speed)
	}
	x.add(50_000) // mais que o tamanho (retentativas): limita e conclui
	if x.Sent != 10_000 || !x.Done {
		t.Errorf("deveria limitar ao tamanho e concluir: %+v", x)
	}
}

func TestListTransfers(t *testing.T) {
	resetXfers(t)
	clk := useFakeClock(t)
	old := trackTransfer("velho.pkg", "", "c", 100)
	old.add(10)
	clk.advance(time.Minute)
	parado := trackTransfer("parado.pkg", "", "c", 100)
	parado.add(10)
	clk.advance(time.Minute)
	ativo := trackTransfer("ativo.pkg", "", "c", 100)
	clk.advance(2 * time.Second)
	ativo.add(20)
	feito := trackTransfer("feito.pkg", "", "c", 5)
	feito.add(5)

	clk.advance(10 * time.Second) // parado: 2min12s sem bytes; ativo: 10 s
	list := listTransfers()
	if len(list) != 4 {
		t.Fatalf("vieram %d", len(list))
	}
	if list[0].ID != "feito.pkg" || list[3].ID != "velho.pkg" {
		t.Errorf("ordem errada (mais novo primeiro): %s ... %s", list[0].ID, list[3].ID)
	}
	byID := map[string]transfer{}
	for _, x := range list {
		byID[x.ID] = x
	}
	if !byID["ativo.pkg"].Active || byID["ativo.pkg"].Speed == 0 {
		t.Errorf("ativo: %+v", byID["ativo.pkg"])
	}
	if byID["parado.pkg"].Active || byID["parado.pkg"].Speed != 0 {
		t.Errorf("parado: %+v", byID["parado.pkg"])
	}
	if byID["feito.pkg"].Active || !byID["feito.pkg"].Done {
		t.Errorf("feito: %+v", byID["feito.pkg"])
	}

	clk.advance(29 * time.Minute) // velho passa de 30 min sem atividade
	for _, x := range listTransfers() {
		if x.ID == "velho.pkg" {
			t.Errorf("registro antigo deveria ter saido da lista")
		}
	}
}

func TestHandleFilesRegistraDownloadDePKG(t *testing.T) {
	resetXfers(t)
	useFakeClock(t)
	pkg := game("Jogo", redIcon)
	root := makeRoot(t, map[string][]byte{"p/j.pkg": pkg, "leia.txt": []byte("texto")})
	setCfg(t, config{Root: root})

	get := func(path, rng, method string) {
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = "10.0.0.84:5555"
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		handleFiles(httptest.NewRecorder(), r)
	}
	get("/leia.txt", "", "GET")
	get("/p/j.pkg", "", "HEAD")
	if n := len(listTransfers()); n != 0 {
		t.Fatalf("so GET de .pkg deveria entrar; vieram %d", n)
	}

	get("/p/j.pkg", "bytes=0-99", "GET")
	list := listTransfers()
	if len(list) != 1 || list[0].Sent != 100 || list[0].Client != "10.0.0.84" || list[0].ID != "p/j.pkg" {
		t.Fatalf("depois do 1o pedaco: %+v", list)
	}
	get("/p/j.pkg", "bytes=100-", "GET")
	list = listTransfers()
	if list[0].Sent != int64(len(pkg)) || !list[0].Done {
		t.Errorf("depois do resto: %+v (tamanho %d)", list[0], len(pkg))
	}
}

func TestHandleAPITransfers(t *testing.T) {
	resetXfers(t)
	useFakeClock(t)
	w := do(handleAPITransfers, "GET", "/api/transfers", "")
	expectStatus(t, w, 200)
	if w.Body.String() != "[]" {
		t.Errorf("vazio deveria ser []; veio %q", w.Body.String())
	}
	trackTransfer("a.pkg", "", "c", 10).add(4)
	w = do(handleAPITransfers, "GET", "/api/transfers", "")
	var got []map[string]any
	json.Unmarshal(w.Body.Bytes(), &got)
	if len(got) != 1 || got[0]["sent"].(float64) != 4 || got[0]["active"] != true {
		t.Errorf("json: %s", w.Body.String())
	}
	if _, ok := got[0]["winStart"]; ok {
		t.Errorf("campos internos nao deveriam ir para o json")
	}
}

func TestClientIP(t *testing.T) {
	r := &http.Request{RemoteAddr: "192.168.0.84:51234"}
	if got := clientIP(r); got != "192.168.0.84" {
		t.Errorf("clientIP = %q", got)
	}
	r.RemoteAddr = "[::1]:80"
	if got := clientIP(r); got != "::1" {
		t.Errorf("IPv6: %q", got)
	}
	r.RemoteAddr = "sem-porta"
	if got := clientIP(r); got != "sem-porta" {
		t.Errorf("sem porta: %q", got)
	}
}
