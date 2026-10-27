// Categoria e descricao dos itens de /api/games. A categoria padrao sai da
// primeira pasta do id; um meta.json opcional na pasta raiz pode sobrescrever
// categoria e/ou descricao por id. O arquivo e relido quando o mtime muda.
package server

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// metaEntry usa ponteiros para distinguir "campo ausente" de "campo vazio".
type metaEntry struct {
	Category    *string `json:"category"`
	Description *string `json:"description"`
}

// metaCache guarda o ultimo meta.json lido.
type metaCache struct {
	mu    sync.Mutex
	path  string               // caminho do meta.json carregado
	mtime time.Time            // mtime da ultima leitura
	data  map[string]metaEntry // conteudo parseado (nil se nao ha)
}

// defaultCategory decide a categoria pela primeira pasta do id.
func defaultCategory(id string) string {
	first, _, found := strings.Cut(id, "/")
	if !found {
		return "PS4" // arquivo direto na raiz
	}
	switch strings.ToLower(first) {
	case "ps4", "jogos", "games":
		return "PS4"
	case "emuladores", "emulators", "emu":
		return "Emuladores"
	case "ferramentas", "utilitarios", "tools", "apps", "_loja":
		return "Utilitarios"
	}
	return "PS4"
}

// load devolve o meta.json da raiz, relendo so se o mtime mudou. Arquivo
// ausente ou invalido vira mapa vazio; o erro e logado uma vez por mudanca.
func (m *metaCache) load(root string) map[string]metaEntry {
	p := filepath.Join(root, "meta.json")

	m.mu.Lock()
	defer m.mu.Unlock()

	info, err := os.Stat(p)
	if err != nil {
		m.path, m.mtime, m.data = p, time.Time{}, nil
		return nil
	}
	if p == m.path && info.ModTime().Equal(m.mtime) {
		return m.data
	}

	m.path, m.mtime, m.data = p, info.ModTime(), nil
	buf, err := os.ReadFile(p)
	if err != nil {
		log.Printf("meta.json: nao consegui ler %s (%v), ignorando", p, err)
		return nil
	}
	var data map[string]metaEntry
	if err := json.Unmarshal(buf, &data); err != nil {
		log.Printf("meta.json invalido em %s (%v), ignorando", p, err)
		return nil
	}
	m.data = data
	log.Printf("meta.json carregado: %d entradas", len(data))
	return m.data
}

// applyMeta preenche categoria e descricao do item, com override do meta.json.
func applyMeta(e *gameEntry, meta map[string]metaEntry) {
	e.Category = defaultCategory(e.ID)
	m, ok := meta[e.ID]
	if !ok {
		return
	}
	if m.Category != nil {
		e.Category = *m.Category
	}
	if m.Description != nil {
		e.Description = *m.Description
	}
}
