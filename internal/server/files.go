// Arquivos da pasta compartilhada: download (e de onde o PS4 baixa os .pkg)
// e listagem de pastas.
package server

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// resolve converte um caminho da URL em caminho local, barrando escapes da
// pasta compartilhada.
func resolve(root, urlPath string) (string, error) {
	rel := filepath.FromSlash(strings.TrimPrefix(urlPath, "/"))
	local := filepath.Join(root, rel)
	if local != root && !strings.HasPrefix(local, root+string(filepath.Separator)) {
		return "", fmt.Errorf("fora da pasta compartilhada")
	}
	return local, nil
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	if c.Root == "" {
		http.Redirect(w, r, "/_config", http.StatusSeeOther)
		return
	}

	local, err := resolve(c.Root, r.URL.Path)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		log.Printf("403 %s", r.URL.Path)
		return
	}

	info, err := os.Stat(local)
	if err != nil {
		http.NotFound(w, r)
		log.Printf("404 %s", r.URL.Path)
		return
	}

	if info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			return
		}
		if err := writeDirPage(w, c, r.URL.Path, local); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		log.Printf("200 %s (listagem)", r.URL.Path)
		return
	}

	log.Printf("200 %s (%s)", r.URL.Path, humanSize(info.Size()))
	// Downloads de .pkg entram no painel de transferencias da interface.
	if r.Method == http.MethodGet && strings.EqualFold(filepath.Ext(local), ".pkg") {
		if rel, err := filepath.Rel(c.Root, local); err == nil {
			t := s.xfers.track(filepath.ToSlash(rel), local, clientIP(r), info.Size())
			w = countingWriter{w, &s.xfers, t}
		}
	}
	http.ServeFile(w, r, local)
}

// handleFilesRoot e a listagem da pasta raiz ("/" e a interface nova).
func (s *Server) handleFilesRoot(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	if c.Root == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := writeDirPage(w, c, "/", c.Root); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
