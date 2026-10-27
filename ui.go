// Interface web: uma pagina so (web/index.html + app.css + app.js),
// embutida no executavel. Ela conversa com o servidor pelas mesmas rotas
// /api/* que o app do PS4 usa, mais /api/status, /api/transfers e
// /api/probe. A listagem de arquivos antiga continua em /_arquivos.
package main

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web
var webFiles embed.FS

// webFS e a pasta web/ como raiz (index.html, app.css, app.js).
var webFS, _ = fs.Sub(webFiles, "web")

// handleRoot serve a interface em "/" e deixa o resto (downloads e
// listagem de subpastas) com handleFiles.
func handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		handleFiles(w, r)
		return
	}
	page, err := fs.ReadFile(webFS, "index.html")
	if err != nil {
		http.Error(w, "interface nao embutida: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(page)
}

// handleUIAsset serve app.css e app.js em /_ui/.
func handleUIAsset() http.Handler {
	files := http.StripPrefix("/_ui/", http.FileServer(http.FS(webFS)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}

// handleFilesRoot e a listagem da pasta raiz, que antes ficava em "/".
func handleFilesRoot(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.Root == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if err := listDir(w, c, "/", c.Root); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
