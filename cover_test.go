package main

import (
	"image"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"ps4fileserver/internal/testpkg"
)

func resetCoverCache(t *testing.T) {
	t.Helper()
	coverMu.Lock()
	coverCache = map[coverKey][]byte{}
	coverOrder = nil
	coverMu.Unlock()
}

func TestParseCoverDim(t *testing.T) {
	cases := map[string]int{
		"":     coverDefaultSize,
		"abc":  coverDefaultSize,
		"300":  300,
		"16":   16,
		"1":    coverMinSize,
		"-5":   coverMinSize,
		"1024": 1024,
		"5000": coverMaxSize,
	}
	for in, want := range cases {
		if got := parseCoverDim(in); got != want {
			t.Errorf("parseCoverDim(%q) = %d, esperado %d", in, got, want)
		}
	}
}

func TestSplitCoord(t *testing.T) {
	cases := []struct {
		f    float64
		n    int
		i    int
		frac float64
	}{
		{-0.5, 10, 0, 0},
		{0, 10, 0, 0},
		{2.25, 10, 2, 0.25},
		{8.9, 10, 8, 0.9},
		{9.5, 10, 9, 0}, // na ultima coluna nao interpola
		{50, 10, 9, 0},
	}
	for _, c := range cases {
		i, fr := splitCoord(c.f, c.n)
		if i != c.i || fr < c.frac-1e-9 || fr > c.frac+1e-9 {
			t.Errorf("splitCoord(%v, %d) = %d, %v; esperado %d, %v", c.f, c.n, i, fr, c.i, c.frac)
		}
	}
}

func TestClampByte(t *testing.T) {
	cases := map[float64]byte{-10: 0, -0.6: 0, 0: 0, 0.4: 0, 0.5: 1, 127.4: 127, 254.6: 255, 300: 255}
	for in, want := range cases {
		if got := clampByte(in); got != want {
			t.Errorf("clampByte(%v) = %d, esperado %d", in, got, want)
		}
	}
}

func solid(w, h int, c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestResizeCorSolida(t *testing.T) {
	for _, size := range [][2]int{{4, 4}, {16, 16}, {3, 7}, {1, 1}} {
		out := resizeBilinearRGBA(solid(8, 8, color.NRGBA{10, 120, 250, 255}), size[0], size[1])
		if len(out) != size[0]*size[1]*4 {
			t.Fatalf("%v: %d bytes", size, len(out))
		}
		for i := 0; i < len(out); i += 4 {
			if out[i] != 10 || out[i+1] != 120 || out[i+2] != 250 || out[i+3] != 255 {
				t.Fatalf("%v: pixel %d = %v", size, i/4, out[i:i+4])
			}
		}
	}
}

func TestResizeTransparenteNaoVazaCor(t *testing.T) {
	// Esquerda vermelha opaca, direita verde TRANSPARENTE. Interpolando em
	// alpha pre-multiplicado, o verde invisivel nao pode tingir a borda.
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	img.SetNRGBA(1, 0, color.NRGBA{0, 255, 0, 0})
	out := resizeBilinearRGBA(img, 8, 1)
	for x := 0; x < 8; x++ {
		p := out[x*4 : x*4+4]
		if p[3] == 0 {
			if p[0] != 0 || p[1] != 0 || p[2] != 0 {
				t.Errorf("pixel %d transparente deveria ser zerado: %v", x, p)
			}
			continue
		}
		if p[1] != 0 || p[0] != 255 {
			t.Errorf("pixel %d = %v: cor vazou do pixel transparente", x, p)
		}
	}
	if out[3] != 255 || out[7*4+3] != 0 {
		t.Errorf("alpha das pontas = %d e %d, esperado 255 e 0", out[3], out[7*4+3])
	}
}

func TestResizeImagemVazia(t *testing.T) {
	out := resizeBilinearRGBA(image.NewNRGBA(image.Rect(0, 0, 0, 0)), 4, 4)
	if len(out) != 64 {
		t.Fatalf("%d bytes", len(out))
	}
	for _, b := range out {
		if b != 0 {
			t.Fatal("imagem vazia deveria virar tudo zero")
		}
	}
}

func TestCoverCacheFIFO(t *testing.T) {
	resetCoverCache(t)
	t.Cleanup(func() { resetCoverCache(t) })
	key := func(i int) coverKey { return coverKey{path: strconv.Itoa(i), w: 1, h: 1} }

	coverPut(key(0), []byte("a"))
	coverPut(key(0), []byte("b")) // repetida: ignora
	if b, _ := coverGet(key(0)); string(b) != "a" {
		t.Errorf("chave repetida sobrescreveu: %q", b)
	}
	for i := 1; i <= coverCacheMax; i++ {
		coverPut(key(i), []byte("x"))
	}
	if _, ok := coverGet(key(0)); ok {
		t.Errorf("a mais antiga deveria ter saido do cache")
	}
	if _, ok := coverGet(key(coverCacheMax)); !ok {
		t.Errorf("a mais nova deveria estar no cache")
	}
	if len(coverCache) != coverCacheMax || len(coverOrder) != coverCacheMax {
		t.Errorf("cache com %d/%d itens, limite %d", len(coverCache), len(coverOrder), coverCacheMax)
	}
}

func TestHandleAPICover(t *testing.T) {
	resetCoverCache(t)
	t.Cleanup(func() { resetCoverCache(t) })
	blue := testpkg.PNG(4, 4, color.NRGBA{0, 0, 255, 255})
	root := makeRoot(t, map[string][]byte{
		"azul.pkg":     game("Azul", blue),
		"sem.pkg":      game("Sem", nil),
		"png-ruim.pkg": game("Ruim", []byte("nao e png")),
		"quebrado.pkg": []byte("x"),
		"pasta/x.txt":  []byte("x"),
	})

	setCfg(t, config{})
	expectStatus(t, do(handleAPICover, "GET", "/api/cover?path=azul.pkg", ""), 400)

	setCfg(t, config{Root: root})
	expectStatus(t, do(handleAPICover, "GET", "/api/cover", ""), 400)
	expectStatus(t, do(handleAPICover, "GET", "/api/cover?path=../x.pkg", ""), 403)
	expectStatus(t, do(handleAPICover, "GET", "/api/cover?path=nao.pkg", ""), 404)
	expectStatus(t, do(handleAPICover, "GET", "/api/cover?path=pasta", ""), 404)
	expectStatus(t, do(handleAPICover, "GET", "/api/cover?path=quebrado.pkg", ""), 404)
	expectStatus(t, do(handleAPICover, "GET", "/api/cover?path=sem.pkg", ""), 404)
	expectStatus(t, do(handleAPICover, "GET", "/api/cover?path=png-ruim.pkg", ""), 404)

	w := do(handleAPICover, "GET", "/api/cover?path=azul.pkg&w=20&h=18", "")
	expectStatus(t, w, 200)
	if w.Body.Len() != 20*18*4 || w.Header().Get("Content-Length") != "1440" {
		t.Fatalf("tamanho %d, Content-Length %q", w.Body.Len(), w.Header().Get("Content-Length"))
	}
	if w.Header().Get("X-Width") != "20" || w.Header().Get("X-Height") != "18" {
		t.Errorf("X-Width/X-Height = %q/%q", w.Header().Get("X-Width"), w.Header().Get("X-Height"))
	}
	if b := w.Body.Bytes(); b[0] != 0 || b[1] != 0 || b[2] != 255 || b[3] != 255 {
		t.Errorf("primeiro pixel = %v, esperado azul RGBA", b[:4])
	}

	w = do(handleAPICover, "GET", "/api/cover?path=azul.pkg", "")
	if w.Body.Len() != coverDefaultSize*coverDefaultSize*4 {
		t.Errorf("sem w/h deveria usar %d; veio %d bytes", coverDefaultSize, w.Body.Len())
	}
}

func TestHandleAPICoverUsaCacheEInvalidaPorMtime(t *testing.T) {
	resetCoverCache(t)
	t.Cleanup(func() { resetCoverCache(t) })
	root := makeRoot(t, map[string][]byte{
		"j.pkg": game("J", testpkg.PNG(2, 2, color.NRGBA{255, 0, 0, 255})),
	})
	setCfg(t, config{Root: root})
	p := filepath.Join(root, "j.pkg")
	mtime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	os.Chtimes(p, mtime, mtime)

	first := do(handleAPICover, "GET", "/api/cover?path=j.pkg&w=16&h=16", "").Body.Bytes()

	// Troca o PKG por um verde mas devolve o mesmo mtime: tem que vir do cache.
	os.WriteFile(p, game("J", testpkg.PNG(2, 2, color.NRGBA{0, 255, 0, 255})), 0644)
	os.Chtimes(p, mtime, mtime)
	cached := do(handleAPICover, "GET", "/api/cover?path=j.pkg&w=16&h=16", "").Body.Bytes()
	if cached[0] != first[0] || cached[1] != first[1] {
		t.Errorf("com o mesmo mtime deveria vir do cache")
	}

	// Mtime novo: reconverte e sai verde.
	later := mtime.Add(time.Hour)
	os.Chtimes(p, later, later)
	fresh := do(handleAPICover, "GET", "/api/cover?path=j.pkg&w=16&h=16", "").Body.Bytes()
	if fresh[0] != 0 || fresh[1] != 255 {
		t.Errorf("com mtime novo deveria reconverter; primeiro pixel %v", fresh[:4])
	}
}

func TestWriteText(t *testing.T) {
	w := do(func(w http.ResponseWriter, r *http.Request) { writeText(w, 418, "oi") }, "GET", "/", "")
	expectStatus(t, w, 418)
	if w.Body.String() != "oi\n" || w.Header().Get("Content-Length") != "3" {
		t.Errorf("corpo %q, Content-Length %q", w.Body.String(), w.Header().Get("Content-Length"))
	}
	if w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", w.Header().Get("Content-Type"))
	}
}
