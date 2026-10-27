// Config pela web: GET /_config (pagina antiga), POST /_config (salvar, usado
// tambem pela interface nova) e POST /_test (testa o Remote PKG Installer).
package server

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ps4fileserver/internal/config"
)

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s.handleConfigSave(w, r)
		return
	}
	writeConfigPage(w, s.cfg.Get())
}

func decodeConfig(r *http.Request) (config.Config, error) {
	var c config.Config
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		return c, fmt.Errorf("dados invalidos")
	}
	return c.Normalize(), nil
}

func (s *Server) handleConfigSave(w http.ResponseWriter, r *http.Request) {
	c, err := decodeConfig(r)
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
	if err := s.cfg.Save(c); err != nil {
		http.Error(w, "Nao consegui salvar o config.json:\n"+err.Error(),
			http.StatusInternalServerError)
		return
	}
	log.Printf("config salva: root=%s ps4=%s rpi=%d", c.Root, c.PS4IP, c.RPIPort)
	fmt.Fprintf(w, "Salvo.\n\nPasta: %s\nPS4: %s:%d\n\nJa vale agora, sem reiniciar o programa.",
		c.Root, c.PS4IP, c.RPIPort)
}

// handleTestRPI testa o Remote PKG Installer (caminho legado), com os dados
// do formulario, antes mesmo de salvar.
func (s *Server) handleTestRPI(w http.ResponseWriter, r *http.Request) {
	c, err := decodeConfig(r)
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
