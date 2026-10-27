// Interface web: uma pagina so (index.html + app.css + app.js, do pacote
// web), servida em "/". A listagem de arquivos antiga fica em /_arquivos.
package server

import (
	"io/fs"
	"net/http"
)

// handleRoot serve a interface em "/" e deixa o resto (downloads e
// listagem de subpastas) com handleFiles.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.handleFiles(w, r)
		return
	}
	page, err := fs.ReadFile(s.web, "index.html")
	if err != nil {
		http.Error(w, "interface nao embutida: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(page)
}

// handleUIAsset serve app.css e app.js em /_ui/.
func (s *Server) handleUIAsset() http.Handler {
	files := http.StripPrefix("/_ui/", http.FileServer(http.FS(s.web)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}
