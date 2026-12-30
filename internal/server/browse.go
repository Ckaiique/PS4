// Navegacao por pasta para a nova UI do app PS4. Expoe o conteudo de uma
// pasta de Games/ como lista de subpastas (categorias) + PKGs. O app usa
// isso para desenhar cards no lugar das abas antigas.
//
// Convencoes:
//   - Pastas comecando com "." ou "_" sao ocultadas (reservado para interno).
//   - A pasta "img" dentro de uma categoria guarda a arte do card e nao
//     aparece como navegavel.
//   - img/cover.png (ou a primeira .png em img/) e o icone do card.
//   - name.txt dentro da pasta sobrescreve o nome exibido.
package server

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// folderEntry e cada subpasta devolvida pelo browse.
type folderEntry struct {
	Name     string `json:"name"`      // texto exibido no card
	Path     string `json:"path"`      // caminho relativo a Root
	IconURL  string `json:"icon_url"`  // "" se nao houver imagem
	PkgCount int    `json:"pkg_count"` // .pkg contidos (recursivo)
	HasSubs  bool   `json:"has_subs"`  // true se tem subpastas visiveis
}

type browseResp struct {
	Path    string        `json:"path"`
	Parent  string        `json:"parent"` // "" na raiz
	Folders []folderEntry `json:"folders"`
	Pkgs    []gameEntry   `json:"pkgs"`
}

func (s *Server) handleAPIBrowse(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	if c.Root == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "pasta nao configurada")
		return
	}
	rel := strings.Trim(strings.TrimSpace(r.URL.Query().Get("path")), "/")
	local, err := resolve(c.Root, "/"+rel)
	if err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}
	info, err := os.Stat(local)
	if err != nil || !info.IsDir() {
		writeJSONError(w, http.StatusNotFound, "pasta nao encontrada")
		return
	}

	entries, _ := os.ReadDir(local)

	out := browseResp{Path: rel, Folders: []folderEntry{}, Pkgs: []gameEntry{}}
	if rel != "" {
		p := filepath.ToSlash(filepath.Dir(rel))
		if p == "." {
			p = ""
		}
		out.Parent = p
	}

	meta := s.meta.load(c.Root)
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if e.IsDir() {
			if strings.EqualFold(name, "img") {
				continue // reservada para arte
			}
			subRel := filepath.ToSlash(filepath.Join(rel, name))
			fe := folderEntry{
				Name: folderDisplayName(c.Root, subRel, name),
				Path: subRel,
			}
			if folderIconFile(c.Root, subRel) != "" {
				fe.IconURL = "/api/folder-icon?path=" + url.QueryEscape(subRel)
			}
			fe.PkgCount, fe.HasSubs = countContents(filepath.Join(c.Root, subRel))
			out.Folders = append(out.Folders, fe)
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".pkg") {
			continue
		}
		subRel := filepath.ToSlash(filepath.Join(rel, name))
		if g := s.buildGameEntry(filepath.Join(c.Root, subRel), subRel, meta); g != nil {
			out.Pkgs = append(out.Pkgs, *g)
		}
	}

	sort.Slice(out.Folders, func(i, j int) bool {
		return strings.ToLower(out.Folders[i].Name) < strings.ToLower(out.Folders[j].Name)
	})
	sort.Slice(out.Pkgs, func(i, j int) bool {
		return strings.ToLower(out.Pkgs[i].Name) < strings.ToLower(out.Pkgs[j].Name)
	})
	writeJSON(w, http.StatusOK, out)
}

// folderDisplayName devolve o rotulo do card: name.txt se existir, senao a
// base do caminho com primeira letra maiuscula e "_" virando espaco.
func folderDisplayName(root, folderPath, fallback string) string {
	if b, err := os.ReadFile(filepath.Join(root, folderPath, "name.txt")); err == nil {
		s := strings.TrimSpace(string(b))
		if s != "" {
			return s
		}
	}
	s := strings.ReplaceAll(fallback, "_", " ")
	if s == "" {
		return "?"
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// folderIconFile devolve o caminho da imagem usada como arte do card:
// img/cover.png, ou a primeira .png em img/. "" se nenhuma.
func folderIconFile(root, folderPath string) string {
	imgDir := filepath.Join(root, folderPath, "img")
	cover := filepath.Join(imgDir, "cover.png")
	if _, err := os.Stat(cover); err == nil {
		return cover
	}
	ents, err := os.ReadDir(imgDir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			return filepath.Join(imgDir, e.Name())
		}
	}
	return ""
}

// countContents soma .pkg na subarvore (ignorando pastas ocultas/img) e
// marca se existem subpastas visiveis dentro.
func countContents(dir string) (pkgs int, hasSubs bool) {
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			if p == dir {
				return nil
			}
			name := info.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
				strings.EqualFold(name, "img") {
				return filepath.SkipDir
			}
			hasSubs = true
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".pkg") {
			pkgs++
		}
		return nil
	})
	return
}
