package server

import (
	"encoding/json"
	"kst-tools/internal/config"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func status(t *testing.T, s *Server) statusResp {
	t.Helper()
	w := do(s.handleAPIStatus, "GET", "/api/status", "")
	expectStatus(t, w, 200)
	var st statusResp
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestWithSeenEStatus(t *testing.T) {
	s := newTestServer(t)
	clk := useFakeClock(t, s)
	s.setCfg(t, config.Config{Root: `D:\jogos`, PS4IP: "127.0.0.1", RPIPort: 12800})

	st := status(t, s)
	if !st.Configured || st.Root != `D:\jogos` || st.PS4IP != "127.0.0.1" || st.RPIPort != 12800 {
		t.Errorf("status: %+v", st)
	}
	if st.PS4SeenAgo != -1 {
		t.Errorf("antes de o PS4 aparecer deveria ser -1; veio %v", st.PS4SeenAgo)
	}
	if st.ServerURL != "http://127.0.0.1:8080" {
		t.Errorf("server_url = %q", st.ServerURL)
	}

	h := s.withSeen(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	req := func(ip string) int {
		r := httptest.NewRequest("GET", "/api/games", nil)
		r.RemoteAddr = ip + ":40000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	if req("10.9.9.9") != 204 {
		t.Fatal("withSeen deveria repassar a requisicao")
	}
	if status(t, s).PS4SeenAgo != -1 {
		t.Errorf("requisicao de outro IP nao conta como PS4")
	}

	req("127.0.0.1")
	clk.advance(42 * time.Second)
	if got := status(t, s).PS4SeenAgo; got != 42 {
		t.Errorf("ps4_seen_ago = %v, esperado 42", got)
	}
}

func TestStatusHostURL(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{PS4IP: "127.0.0.1"})
	if got := status(t, s).HostURL; got != "" {
		t.Errorf("host desligado deveria vir vazio; veio %q", got)
	}
	s.SetHostPort(80)
	if got := status(t, s).HostURL; got != "http://127.0.0.1/" {
		t.Errorf("porta 80: %q", got)
	}
	s.SetHostPort(8081)
	if got := status(t, s).HostURL; got != "http://127.0.0.1:8081/" {
		t.Errorf("porta 8081: %q", got)
	}
}

func TestStatusSemConfig(t *testing.T) {
	s := newTestServer(t)
	s.setCfg(t, config.Config{})
	st := status(t, s)
	if st.Configured || st.PS4IP != "" {
		t.Errorf("status: %+v", st)
	}
	if !strings.HasPrefix(st.ServerURL, "http://") || !strings.HasSuffix(st.ServerURL, ":8080") {
		t.Errorf("server_url = %q", st.ServerURL)
	}
}

func useProbe(t *testing.T, s *Server, ports ...int) {
	t.Helper()
	s.probePorts, s.probeTimeout = ports, 500*time.Millisecond
}

func TestHandleAPIProbe(t *testing.T) {
	s := newTestServer(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	open := ln.Addr().(*net.TCPAddr).Port
	closed := closedPort(t)
	s.setCfg(t, config.Config{PS4IP: "127.0.0.1"})

	expectStatus(t, do(s.handleAPIProbe, "GET", "/api/probe", ""), 405)
	expectStatus(t, do(s.handleAPIProbe, "POST", "/api/probe", `{"ps4_ip":"nao-e-ip"}`), 400)

	// Testa as portas na ordem: a fechada falha, a aberta responde.
	useProbe(t, s, closed, open)
	w := do(s.handleAPIProbe, "POST", "/api/probe", `{"ps4_ip":"127.0.0.1"}`)
	expectStatus(t, w, 200)
	expectBody(t, w, `"ok":true`, `"port":`+strconv.Itoa(open))

	// Sem corpo: usa o IP salvo.
	w = do(s.handleAPIProbe, "POST", "/api/probe", "")
	expectBody(t, w, `"ok":true`)

	useProbe(t, s, closed)
	w = do(s.handleAPIProbe, "POST", "/api/probe", `{}`)
	expectStatus(t, w, 200)
	expectBody(t, w, `"ok":false`, "BinLoader nao respondeu")

	s.setCfg(t, config.Config{})
	expectStatus(t, do(s.handleAPIProbe, "POST", "/api/probe", `{}`), 400)
}
