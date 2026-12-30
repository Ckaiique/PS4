package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestFindHostDir(t *testing.T) {
	proj := t.TempDir()
	bin := filepath.Join(proj, "bin")
	os.MkdirAll(bin, 0755)

	// Sem site em lugar nenhum: devolve exploit/ ao lado do exe (o log avisa).
	if got := findHostDir(bin); got != filepath.Join(bin, "exploit") {
		t.Errorf("sem site: %q", got)
	}

	// Site na raiz do projeto (exe em bin/).
	os.MkdirAll(filepath.Join(proj, "exploit"), 0755)
	os.WriteFile(filepath.Join(proj, "exploit", "index.html"), []byte("x"), 0644)
	if got := findHostDir(bin); got != filepath.Join(proj, "exploit") {
		t.Errorf("site acima de bin/: %q", got)
	}

	// Site ao lado do exe tem prioridade (exe copiado junto com a pasta).
	os.MkdirAll(filepath.Join(bin, "exploit"), 0755)
	os.WriteFile(filepath.Join(bin, "exploit", "index.html"), []byte("x"), 0644)
	if got := findHostDir(bin); got != filepath.Join(bin, "exploit") {
		t.Errorf("site ao lado do exe: %q", got)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}

func TestStartHost(t *testing.T) {
	dir := t.TempDir()
	if startHost(dir, freePort(t), 0) {
		t.Errorf("sem index.html nao deveria subir")
	}

	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>host</h1>"), 0644)
	port := freePort(t)
	if !startHost(dir, port, 0) {
		t.Fatalf("deveria subir na porta %d", port)
	}
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "<h1>host</h1>" {
		t.Errorf("host respondeu %q", body)
	}

	// Mesma porta de novo: ocupada, segue sem o host.
	if startHost(dir, port, 0) {
		t.Errorf("porta ocupada nao deveria subir")
	}
}

func TestPortSuffix(t *testing.T) {
	if portSuffix(80) != "" || portSuffix(8081) != ":8081" {
		t.Errorf("portSuffix: %q %q", portSuffix(80), portSuffix(8081))
	}
}
