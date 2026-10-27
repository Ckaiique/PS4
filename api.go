// Rotas da API consumida pelo app KST que roda no proprio PS4. O app faz
// GET /api/games para listar, GET /api/icon?path=... para a capa, e
// POST /api/install para disparar a instalacao. O trabalho pesado (BinLoader
// + payload) continua acontecendo aqui no PC pelo pacote installer; o lado
// do PS4 so navega e aperta um botao.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ps4fileserver/installer"
)

// installPkg e o installer.Install; os testes trocam por um falso para nao
// precisar de PS4 na rede.
var installPkg = installer.Install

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
func handleAPIGames(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.Root == "" {
		writeJSONError(w, http.StatusBadRequest, "pasta de jogos nao configurada")
		return
	}

	var pkgs []string
	err := filepath.Walk(c.Root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // ignora pastas sem permissao, segue adiante
		}
		if info.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".pkg") {
			pkgs = append(pkgs, p)
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "falha varrendo pasta: "+err.Error())
		return
	}

	meta := loadMeta(c.Root)
	entries := make([]gameEntry, 0, len(pkgs))
	for _, p := range pkgs {
		pkgInfo, err := installer.ReadPkgInfo(p)
		if err != nil {
			// Pula PKGs ilegiveis em vez de derrubar a lista inteira.
			log.Printf("api/games: pulando %s (%v)", p, err)
			continue
		}
		rel, err := filepath.Rel(c.Root, p)
		if err != nil {
			continue
		}
		id := filepath.ToSlash(rel)
		e := gameEntry{
			ID:        id,
			Name:      pkgInfo.FriendlyName,
			ContentID: pkgInfo.ContentID,
			PkgType:   pkgInfo.PkgType,
			Size:      pkgInfo.PackageSize,
		}
		if len(pkgInfo.IconData) > 0 {
			e.IconURL = "/api/icon?path=" + url.QueryEscape(id)
		}
		applyMeta(&e, meta)
		entries = append(entries, e)
	}

	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	writeJSON(w, http.StatusOK, entries)
}

// handleAPIIcon devolve o icon0.png embutido no PKG apontado por ?path=.
func handleAPIIcon(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.Root == "" {
		http.Error(w, "pasta nao configurada", http.StatusBadRequest)
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		http.Error(w, "falta ?path=", http.StatusBadRequest)
		return
	}
	local, err := resolve(c.Root, "/"+path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	pkgInfo, err := installer.ReadPkgInfo(local)
	if err != nil {
		http.Error(w, "nao li o PKG: "+err.Error(), http.StatusNotFound)
		return
	}
	if len(pkgInfo.IconData) == 0 {
		http.Error(w, "sem icone", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(pkgInfo.IconData)
}

// handleAPIInstall recebe {"id":"<path relativo>"} e dispara a instalacao
// via BinLoader. Devolve JSON com o status.
func handleAPIInstall(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.PS4IP == "" {
		writeJSONError(w, http.StatusBadRequest, "IP do PS4 nao configurado")
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		writeJSONError(w, http.StatusBadRequest, "json invalido ou id vazio")
		return
	}

	local, err := resolve(c.Root, "/"+req.ID)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}
	if info, err := os.Stat(local); err != nil || info.IsDir() {
		writeJSONError(w, http.StatusNotFound, "PKG nao encontrado")
		return
	}

	pkgInfo, err := installer.ReadPkgInfo(local)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "falha lendo PKG: "+err.Error())
		return
	}

	// Monta a URL servida: path relativo com cada segmento url-escapado.
	var segs []string
	for _, s := range strings.Split(strings.Trim(req.ID, "/"), "/") {
		segs = append(segs, url.PathEscape(s))
	}
	pcIP := outboundIP(c.PS4IP)
	pkgInfo.URL = fmt.Sprintf("http://%s:%d/%s", pcIP, serverPort, strings.Join(segs, "/"))

	var logLines []string
	cfg := installer.Config{
		PS4IP: c.PS4IP,
		PCIP:  pcIP,
		Info:  pkgInfo,
		Log: func(s string) {
			logLines = append(logLines, s)
			log.Printf("[api/install] %s", s)
		},
	}

	if err := installPkg(cfg); err != nil {
		log.Printf("api/install ERRO %s: %v", req.ID, err)
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"log":   logLines,
		})
		return
	}

	log.Printf("api/install OK -> %s (%s)", pkgInfo.ContentID, pkgInfo.FriendlyName)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"name":       pkgInfo.FriendlyName,
		"content_id": pkgInfo.ContentID,
		"size":       pkgInfo.PackageSize,
		"url":        pkgInfo.URL,
		"log":        logLines,
	})
}

// writeJSON serializa v em memoria, seta Content-Length e escreve de uma
// vez. Evita a resposta sair com Transfer-Encoding: chunked, que o cliente
// HTTP minimo do app PS4 nao decodifica.
func writeJSON(w http.ResponseWriter, status int, v any) {
	buf, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "erro serializando resposta", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(buf)))
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
