// Catalogo para o app KST do PS4 e para a interface: GET /api/games lista os
// .pkg da pasta e GET /api/icon devolve o icon0.png de um deles.
package server

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"kst-tools/internal/installer"
)

// gameEntry e o que o app PS4 recebe por item da lista.
type gameEntry struct {
	ID        string `json:"id"`         // path relativo (identifica o PKG na API)
	Name      string `json:"name"`       // TITLE do param.sfo
	ContentID string `json:"content_id"` // ex. IV0000-KSTT00001_00-ALVODETESTE00000
	PkgType   string `json:"pkg_type"`   // ex. PS4GD
	Size      int64  `json:"size"`       // bytes
	IconURL   string `json:"icon_url"`   // URL relativa para a capa, "" se nao houver

	Category    string `json:"category"`    // PS4, Emuladores ou Utilitarios
	Description string `json:"description"` // texto livre do meta.json, "" se nao houver
}

// handleAPIGames varre a pasta configurada em busca de .pkg e devolve um
// JSON com metadata de cada um (nome, size, icone).
func (s *Server) handleAPIGames(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	if c.Root == "" {
		writeJSONError(w, http.StatusBadRequest, "pasta de jogos nao configurada")
		return
	}

	var pkgs []string
	_ = filepath.Walk(c.Root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // ignora pastas sem permissao, segue adiante
		}
		if !info.IsDir() && strings.EqualFold(filepath.Ext(p), ".pkg") {
			pkgs = append(pkgs, p)
		}
		return nil
	})

	meta := s.meta.load(c.Root)
	entries := make([]gameEntry, 0, len(pkgs))
	for _, p := range pkgs {
		rel, _ := filepath.Rel(c.Root, p) // p veio do Walk em c.Root
		id := filepath.ToSlash(rel)
		if e := s.buildGameEntry(p, id, meta); e != nil {
			entries = append(entries, *e)
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	writeJSON(w, http.StatusOK, entries)
}

// buildGameEntry le o PKG local e devolve a entrada ja preenchida com
// metadados (nome, size, categoria, descricao do meta.json). Devolve nil
// se o PKG nao for legivel. Compartilhado por /api/games e /api/browse.
func (s *Server) buildGameEntry(local, id string, meta map[string]metaEntry) *gameEntry {
	info, err := s.pkgInfo.get(local)
	if err != nil {
		log.Printf("buildGameEntry: pulando %s (%v)", local, err)
		return nil
	}
	e := gameEntry{
		ID:        id,
		Name:      info.FriendlyName,
		ContentID: info.ContentID,
		PkgType:   info.PkgType,
		Size:      info.PackageSize,
	}
	if len(info.IconData) > 0 {
		e.IconURL = "/api/icon?path=" + url.QueryEscape(id)
	}
	applyMeta(&e, meta)
	return &e
}

// handleAPIIcon devolve o icon0.png embutido no PKG apontado por ?path=.
func (s *Server) handleAPIIcon(w http.ResponseWriter, r *http.Request) {
	info, herr := s.pkgFromQuery(r)
	if herr != nil {
		http.Error(w, herr.msg, herr.code)
		return
	}
	if len(info.IconData) == 0 {
		http.Error(w, "sem icone", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(info.IconData)
}

// pkgFromQuery le o PKG de ?path= (relativo a pasta configurada).
func (s *Server) pkgFromQuery(r *http.Request) (installer.PkgInfo, *httpError) {
	var info installer.PkgInfo
	local, herr := s.localFromQuery(r)
	if herr != nil {
		return info, herr
	}
	info, err := s.pkgInfo.get(local)
	if err != nil {
		return info, &httpError{http.StatusNotFound, "nao li o PKG: " + err.Error()}
	}
	return info, nil
}

// localFromQuery resolve ?path= para o caminho local.
func (s *Server) localFromQuery(r *http.Request) (string, *httpError) {
	c := s.cfg.Get()
	if c.Root == "" {
		return "", &httpError{http.StatusBadRequest, "pasta nao configurada"}
	}
	p := r.URL.Query().Get("path")
	if p == "" {
		return "", &httpError{http.StatusBadRequest, "falta ?path="}
	}
	local, err := resolve(c.Root, "/"+p)
	if err != nil {
		return "", &httpError{http.StatusForbidden, err.Error()}
	}
	return local, nil
}
