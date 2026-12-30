// Cache de PkgInfo. Ler o header de um .pkg custa um open+read sincronos;
// listar uma pasta com 10-20 PKGs faz isso em todos sempre que o cliente
// pede browse. Cacheamos por (path, mtime) para a segunda browse em
// diante custar ~zero.
package server

import (
	"os"
	"sync"

	"kst-tools/internal/installer"
)

const pkgCacheMax = 256

type pkgCacheKey struct {
	path  string
	mtime int64
}

type pkgCacheEntry struct {
	info installer.PkgInfo
	err  error
}

type pkgInfoCache struct {
	max   int
	mu    sync.Mutex
	m     map[pkgCacheKey]pkgCacheEntry
	order []pkgCacheKey // FIFO para descartar os mais antigos
}

func (c *pkgInfoCache) get(path string) (installer.PkgInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return installer.PkgInfo{}, err
	}
	k := pkgCacheKey{path: path, mtime: info.ModTime().UnixNano()}

	c.mu.Lock()
	if e, ok := c.m[k]; ok {
		c.mu.Unlock()
		return e.info, e.err
	}
	c.mu.Unlock()

	// Fora do lock para nao bloquear outras requisicoes enquanto o header
	// e lido do disco.
	pi, perr := installer.ReadPkgInfo(path)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[pkgCacheKey]pkgCacheEntry{}
	}
	if _, ok := c.m[k]; !ok {
		max := c.max
		if max <= 0 {
			max = pkgCacheMax
		}
		for len(c.order) >= max {
			delete(c.m, c.order[0])
			c.order = c.order[1:]
		}
		c.m[k] = pkgCacheEntry{info: pi, err: perr}
		c.order = append(c.order, k)
	}
	return pi, perr
}
