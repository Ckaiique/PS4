// Rota /api/cover: o app PS4 nao decodifica PNG, entao aqui no PC a gente
// decodifica o icon0.png do PKG, redimensiona para o tamanho pedido e devolve
// os pixels crus (RGBA, nao pre-multiplicado, linha a linha de cima para
// baixo). O app so precisa copiar o buffer para a textura.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"strconv"
	"sync"

	"ps4fileserver/installer"
)

const (
	coverDefaultSize = 256
	coverMinSize     = 16
	coverMaxSize     = 1024
	coverCacheMax    = 64
)

// coverKey identifica uma capa ja convertida: mesmo arquivo, mesma versao
// (mtime) e mesmo tamanho.
type coverKey struct {
	path  string
	mtime int64
	w, h  int
}

var (
	coverMu    sync.Mutex
	coverCache = map[coverKey][]byte{}
	coverOrder []coverKey // ordem de insercao, para descartar o mais antigo
)

func coverGet(k coverKey) ([]byte, bool) {
	coverMu.Lock()
	defer coverMu.Unlock()
	b, ok := coverCache[k]
	return b, ok
}

func coverPut(k coverKey, b []byte) {
	coverMu.Lock()
	defer coverMu.Unlock()
	if _, ok := coverCache[k]; ok {
		return
	}
	// Cache cheio: descarta o mais antigo (FIFO simples).
	for len(coverOrder) >= coverCacheMax {
		delete(coverCache, coverOrder[0])
		coverOrder = coverOrder[1:]
	}
	coverCache[k] = b
	coverOrder = append(coverOrder, k)
}

// parseCoverDim le w/h da query, com default e limites.
func parseCoverDim(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return coverDefaultSize
	}
	if n < coverMinSize {
		return coverMinSize
	}
	if n > coverMaxSize {
		return coverMaxSize
	}
	return n
}

// handleAPICover devolve a capa do PKG como pixels RGBA crus em W x H.
func handleAPICover(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	if c.Root == "" {
		writeText(w, http.StatusBadRequest, "pasta nao configurada")
		return
	}
	q := r.URL.Query()
	path := q.Get("path")
	if path == "" {
		writeText(w, http.StatusBadRequest, "falta ?path=")
		return
	}
	local, err := resolve(c.Root, "/"+path)
	if err != nil {
		writeText(w, http.StatusForbidden, err.Error())
		return
	}
	info, err := os.Stat(local)
	if err != nil || info.IsDir() {
		writeText(w, http.StatusNotFound, "PKG nao encontrado")
		return
	}
	dw, dh := parseCoverDim(q.Get("w")), parseCoverDim(q.Get("h"))

	key := coverKey{path: local, mtime: info.ModTime().UnixNano(), w: dw, h: dh}
	buf, ok := coverGet(key)
	if !ok {
		pkgInfo, err := installer.ReadPkgInfo(local)
		if err != nil {
			writeText(w, http.StatusNotFound, "nao li o PKG: "+err.Error())
			return
		}
		if len(pkgInfo.IconData) == 0 {
			writeText(w, http.StatusNotFound, "sem icone")
			return
		}
		img, err := png.Decode(bytes.NewReader(pkgInfo.IconData))
		if err != nil {
			writeText(w, http.StatusNotFound, "icone invalido: "+err.Error())
			return
		}
		buf = resizeBilinearRGBA(img, dw, dh)
		coverPut(key, buf)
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

// resizeBilinearRGBA redimensiona img para dw x dh com filtro bilinear e
// devolve dw*dh*4 bytes em R,G,B,A (alpha nao pre-multiplicado). A
// interpolacao e feita em espaco pre-multiplicado para as bordas
// transparentes nao "vazarem" cor; no fim divide de volta pelo alpha.
func resizeBilinearRGBA(img image.Image, dw, dh int) []byte {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()

	// Copia a origem para floats pre-multiplicados (0..255).
	src := make([]float64, sw*sh*4)
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			a := float64(c.A) / 255
			i := (y*sw + x) * 4
			src[i+0] = float64(c.R) * a
			src[i+1] = float64(c.G) * a
			src[i+2] = float64(c.B) * a
			src[i+3] = float64(c.A)
		}
	}

	out := make([]byte, dw*dh*4)
	if sw == 0 || sh == 0 {
		return out
	}
	sx := float64(sw) / float64(dw)
	sy := float64(sh) / float64(dh)
	for y := 0; y < dh; y++ {
		// Mapeia o centro do pixel destino para a origem.
		fy := (float64(y)+0.5)*sy - 0.5
		y0, ty := splitCoord(fy, sh)
		y1 := min(y0+1, sh-1)
		for x := 0; x < dw; x++ {
			fx := (float64(x)+0.5)*sx - 0.5
			x0, tx := splitCoord(fx, sw)
			x1 := min(x0+1, sw-1)

			i00 := (y0*sw + x0) * 4
			i10 := (y0*sw + x1) * 4
			i01 := (y1*sw + x0) * 4
			i11 := (y1*sw + x1) * 4
			var px [4]float64
			for ch := 0; ch < 4; ch++ {
				top := src[i00+ch]*(1-tx) + src[i10+ch]*tx
				bot := src[i01+ch]*(1-tx) + src[i11+ch]*tx
				px[ch] = top*(1-ty) + bot*ty
			}

			o := (y*dw + x) * 4
			a := px[3]
			if a <= 0 {
				// Totalmente transparente: zera tudo.
				continue
			}
			k := 255 / a
			out[o+0] = clampByte(px[0] * k)
			out[o+1] = clampByte(px[1] * k)
			out[o+2] = clampByte(px[2] * k)
			out[o+3] = clampByte(a)
		}
	}
	return out
}

// splitCoord separa a coordenada em indice inteiro (limitado a borda) e
// fracao para interpolar.
func splitCoord(f float64, n int) (int, float64) {
	if f <= 0 {
		return 0, 0
	}
	i := int(f)
	if i >= n-1 {
		return n - 1, 0
	}
	return i, f - float64(i)
}

func clampByte(v float64) byte {
	v += 0.5
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return byte(v)
}

// writeText responde texto puro com Content-Length (o http.Error do stdlib
// tambem seta, mas assim fica explicito para o cliente do PS4).
func writeText(w http.ResponseWriter, status int, msg string) {
	body := []byte(msg + "\n")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
