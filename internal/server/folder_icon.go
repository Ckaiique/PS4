// Serve o icone de uma pasta-categoria como RGBA cru (mesmo formato do
// /api/cover para PKG). O arquivo-fonte vem de folderIconFile().
package server

import (
	"bytes"
	"image/png"
	"net/http"
	"os"
	"strconv"
)

func (s *Server) handleAPIFolderIcon(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	if c.Root == "" {
		writeText(w, http.StatusServiceUnavailable, "pasta nao configurada")
		return
	}
	rel := r.URL.Query().Get("path")
	if rel == "" {
		writeText(w, http.StatusBadRequest, "falta ?path=")
		return
	}
	if _, err := resolve(c.Root, "/"+rel); err != nil {
		writeText(w, http.StatusForbidden, err.Error())
		return
	}
	local := folderIconFile(c.Root, rel)
	if local == "" {
		writeText(w, http.StatusNotFound, "sem icone")
		return
	}
	info, err := os.Stat(local)
	if err != nil {
		writeText(w, http.StatusNotFound, "sem icone")
		return
	}
	q := r.URL.Query()
	dw, dh := parseCoverDim(q.Get("w")), parseCoverDim(q.Get("h"))

	key := coverKey{path: local, mtime: info.ModTime().UnixNano(), w: dw, h: dh}
	buf, ok := s.covers.get(key)
	if !ok {
		raw, err := os.ReadFile(local)
		if err != nil {
			writeText(w, http.StatusNotFound, err.Error())
			return
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			writeText(w, http.StatusInternalServerError, "icone invalido: "+err.Error())
			return
		}
		buf = resizeBilinearRGBA(img, dw, dh)
		s.covers.put(key, buf)
	}

	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.Itoa(len(buf)))
	h.Set("X-Width", strconv.Itoa(dw))
	h.Set("X-Height", strconv.Itoa(dh))
	h.Set("Cache-Control", "public, max-age=3600")
	h.Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf)
}
