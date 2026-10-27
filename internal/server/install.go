// Os tres caminhos de instalacao:
//   - POST /api/install (app do PS4) e /_install_v2 (pagina antiga): BinLoader
//     do GoldHEN, sem app aberto no console. Mesma logica, so muda o formato
//     da resposta (JSON ou texto).
//   - POST /_install (legado): pede ao Remote PKG Installer, que precisa estar
//     aberto no PS4.
package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"ps4fileserver/internal/config"
	"ps4fileserver/internal/installer"
)

// httpError e um erro que ja sabe o status HTTP da resposta.
type httpError struct {
	code int
	msg  string
}

func (e *httpError) Error() string { return e.msg }

// findPkg valida o pedido de instalacao: PS4 configurado e rel apontando para
// um arquivo dentro da pasta. Devolve o caminho local.
func findPkg(c config.Config, rel string) (string, *httpError) {
	if c.PS4IP == "" {
		return "", &httpError{http.StatusBadRequest, "IP do PS4 nao configurado"}
	}
	if rel == "" {
		return "", &httpError{http.StatusBadRequest, "caminho do PKG vazio"}
	}
	local, err := resolve(c.Root, "/"+strings.TrimPrefix(rel, "/"))
	if err != nil {
		return "", &httpError{http.StatusForbidden, err.Error()}
	}
	if info, err := os.Stat(local); err != nil || info.IsDir() {
		return "", &httpError{http.StatusNotFound, "PKG nao encontrado"}
	}
	return local, nil
}

// pkgURL e de onde o PS4 baixa o PKG: este servidor, com cada segmento do
// caminho escapado.
func (s *Server) pkgURL(pcIP, rel string) string {
	var segs []string
	for _, seg := range strings.Split(strings.Trim(rel, "/"), "/") {
		segs = append(segs, url.PathEscape(seg))
	}
	return fmt.Sprintf("http://%s:%d/%s", pcIP, s.port, strings.Join(segs, "/"))
}

// startInstall le o PKG e manda o PS4 instalar pelo BinLoader. Em sucesso a
// instalacao segue em background no console.
func (s *Server) startInstall(c config.Config, local, rel string, logf func(string)) (installer.PkgInfo, *httpError) {
	info, err := installer.ReadPkgInfo(local)
	if err != nil {
		return info, &httpError{http.StatusInternalServerError, "falha lendo PKG: " + err.Error()}
	}
	pcIP := outboundIP(c.PS4IP)
	info.URL = s.pkgURL(pcIP, rel)
	if err := s.install(installer.Config{PS4IP: c.PS4IP, PCIP: pcIP, Info: info, Log: logf}); err != nil {
		return info, &httpError{http.StatusBadGateway, err.Error()}
	}
	log.Printf("instalacao OK -> %s (%s)", info.ContentID, info.FriendlyName)
	return info, nil
}

// readPath le o corpo {"<campo>": "..."}.
func readPath(r *http.Request, field string) (string, *httpError) {
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return "", &httpError{http.StatusBadRequest, "json invalido"}
	}
	return body[field], nil
}

// handleAPIInstall recebe {"id":"<caminho relativo>"} do app do PS4 e
// responde JSON com o status e o log passo a passo.
func (s *Server) handleAPIInstall(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	rel, herr := readPath(r, "id")
	var local string
	if herr == nil {
		local, herr = findPkg(c, rel)
	}
	if herr != nil {
		writeJSONError(w, herr.code, herr.msg)
		return
	}

	var logLines []string
	logf := func(line string) {
		logLines = append(logLines, line)
		log.Printf("[api/install] %s", line)
	}
	info, herr := s.startInstall(c, local, rel, logf)
	if herr != nil {
		log.Printf("api/install ERRO %s: %s", rel, herr.msg)
		writeJSON(w, herr.code, map[string]any{"ok": false, "error": herr.msg, "log": logLines})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"name":       info.FriendlyName,
		"content_id": info.ContentID,
		"size":       info.PackageSize,
		"url":        info.URL,
		"log":        logLines,
	})
}

// handleInstallV2 e o mesmo que /api/install para a pagina antiga: recebe
// {"path": "/..."} e responde texto com o log.
func (s *Server) handleInstallV2(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	rel, herr := readPath(r, "path")
	var local string
	if herr == nil {
		local, herr = findPkg(c, rel)
	}
	if herr != nil {
		http.Error(w, herr.msg, herr.code)
		return
	}

	var logBuf strings.Builder
	logf := func(line string) {
		logBuf.WriteString(line + "\n")
		log.Printf("[installer] %s", line)
	}
	info, herr := s.startInstall(c, local, rel, logf)
	if herr != nil {
		http.Error(w, fmt.Sprintf("Falha ao instalar:\n%s\n\nLog:\n%s", herr.msg, logBuf.String()), herr.code)
		return
	}
	fmt.Fprintf(w,
		"Instalacao disparada no PS4 (em background).\n\n"+
			"Jogo: %s\nContent ID: %s\nTipo: %s\nTamanho: %d bytes\nURL servida: %s\n\n"+
			"Log passo a passo:\n%s",
		info.FriendlyName, info.ContentID, info.PkgType,
		info.PackageSize, info.URL, logBuf.String())
}

// handleInstallRPI pede ao Remote PKG Installer (aberto no PS4) que baixe
// o PKG. Caminho legado.
func (s *Server) handleInstallRPI(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	rel, herr := readPath(r, "path")
	if herr == nil {
		_, herr = findPkg(c, rel)
	}
	if herr != nil {
		http.Error(w, herr.msg, herr.code)
		return
	}

	pkgURL := s.pkgURL(outboundIP(c.PS4IP), rel)
	payload, _ := json.Marshal(map[string]any{"type": "direct", "packages": []string{pkgURL}})
	target := fmt.Sprintf("http://%s:%d/api/install", c.PS4IP, c.RPIPort)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(target, "application/json", bytes.NewReader(payload))
	if err != nil {
		msg := fmt.Sprintf("Falha ao falar com o PS4 (%s):\n%v\n\n"+
			"Verifique se o Remote PKG Installer esta ABERTO e em foco no console.",
			target, err)
		http.Error(w, msg, http.StatusBadGateway)
		log.Printf("install ERRO %s: %v", rel, err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))

	log.Printf("install -> %s | PS4 respondeu %d: %s", pkgURL, resp.StatusCode,
		strings.TrimSpace(string(body)))
	fmt.Fprintf(w, "URL enviada: %s\n\nPS4 respondeu (HTTP %d):\n%s",
		pkgURL, resp.StatusCode, strings.TrimSpace(string(body)))
}
