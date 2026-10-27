package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func resetSeen(t *testing.T) {
	t.Helper()
	seenMu.Lock()
	ps4Seen = time.Time{}
	seenMu.Unlock()
	t.Cleanup(func() {
		seenMu.Lock()
		ps4Seen = time.Time{}
		seenMu.Unlock()
	})
}

func status(t *testing.T) statusResp {
	t.Helper()
	w := do(handleAPIStatus, "GET", "/api/status", "")
	expectStatus(t, w, 200)
	var s statusResp
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWithSeenEStatus(t *testing.T) {
	resetSeen(t)
	clk := useFakeClock(t)
	setCfg(t, config{Root: `D:\jogos`, PS4IP: "127.0.0.1", RPIPort: 12800})

	s := status(t)
	if !s.Configured || s.Root != `D:\jogos` || s.PS4IP != "127.0.0.1" || s.RPIPort != 12800 {
		t.Errorf("status: %+v", s)
	}
	if s.PS4SeenAgo != -1 {
		t.Errorf("antes de o PS4 aparecer deveria ser -1; veio %v", s.PS4SeenAgo)
	}
	if s.ServerURL != "http://127.0.0.1:8080" {
		t.Errorf("server_url = %q", s.ServerURL)
	}

	h := withSeen(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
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
	if status(t).PS4SeenAgo != -1 {
		t.Errorf("requisicao de outro IP nao conta como PS4")
	}

	req("127.0.0.1")
	clk.advance(42 * time.Second)
	if got := status(t).PS4SeenAgo; got != 42 {
		t.Errorf("ps4_seen_ago = %v, esperado 42", got)
	}
}

func TestStatusSemConfig(t *testing.T) {
	resetSeen(t)
	setCfg(t, config{})
	s := status(t)
	if s.Configured || s.PS4IP != "" {
		t.Errorf("status: %+v", s)
	}
	if !strings.HasPrefix(s.ServerURL, "http://") || !strings.HasSuffix(s.ServerURL, ":8080") {
		t.Errorf("server_url = %q", s.ServerURL)
	}
}

func useProbe(t *testing.T, ports ...int) {
	t.Helper()
	oldP, oldT := probePorts, probeTimeout
	probePorts, probeTimeout = ports, 500*time.Millisecond
	t.Cleanup(func() { probePorts, probeTimeout = oldP, oldT })
}

func TestHandleAPIProbe(t *testing.T) {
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
	setCfg(t, config{PS4IP: "127.0.0.1"})

	expectStatus(t, do(handleAPIProbe, "GET", "/api/probe", ""), 405)
	expectStatus(t, do(handleAPIProbe, "POST", "/api/probe", `{"ps4_ip":"nao-e-ip"}`), 400)

	// Testa as portas na ordem: a fechada falha, a aberta responde.
	useProbe(t, closed, open)
	w := do(handleAPIProbe, "POST", "/api/probe", `{"ps4_ip":"127.0.0.1"}`)
	expectStatus(t, w, 200)
	expectBody(t, w, `"ok":true`, `"port":`+strconv.Itoa(open))

	// Sem corpo: usa o IP salvo.
	w = do(handleAPIProbe, "POST", "/api/probe", "")
	expectBody(t, w, `"ok":true`)

	useProbe(t, closed)
	w = do(handleAPIProbe, "POST", "/api/probe", `{}`)
	expectStatus(t, w, 200)
	expectBody(t, w, `"ok":false`, "BinLoader nao respondeu")

	setCfg(t, config{})
	expectStatus(t, do(handleAPIProbe, "POST", "/api/probe", `{}`), 400)
}
