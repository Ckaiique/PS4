// Package testpkg monta .pkg e param.sfo sinteticos para os testes, no
// layout que installer.ReadPkgInfo entende (ver o comentario de pkg.go). So
// tem o minimo: header, tabela de entradas, param.sfo e icon0.png.
package testpkg

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"sort"
)

// Formatos de valor do param.sfo.
const (
	FmtUtf8        = 0x0404
	FmtUtf8Special = 0x0204
	FmtInt         = 0x0004
)

// Entry e um valor do param.sfo. Str vale para os formatos de texto; Int
// para FmtInt.
type Entry struct {
	Fmt uint16
	Str string
	Int uint32
}

// Text e atalho para uma entrada utf8 terminada em NUL, como no SFO real.
func Text(s string) Entry { return Entry{Fmt: FmtUtf8, Str: s + "\x00"} }

// SFO serializa as entradas (em ordem alfabetica de chave).
func SFO(entries map[string]Entry) []byte {
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var keyTbl, dataTbl []byte
	index := make([]byte, 16*len(keys))
	for i, k := range keys {
		e := entries[k]
		var raw []byte
		if e.Fmt == FmtInt {
			raw = binary.LittleEndian.AppendUint32(nil, e.Int)
		} else {
			raw = []byte(e.Str)
		}
		ix := index[i*16:]
		binary.LittleEndian.PutUint16(ix[0:], uint16(len(keyTbl)))
		binary.LittleEndian.PutUint16(ix[2:], e.Fmt)
		binary.LittleEndian.PutUint32(ix[4:], uint32(len(raw)))
		binary.LittleEndian.PutUint32(ix[8:], uint32(len(raw)))
		binary.LittleEndian.PutUint32(ix[12:], uint32(len(dataTbl)))
		keyTbl = append(append(keyTbl, k...), 0)
		dataTbl = append(dataTbl, raw...)
	}

	keyOff := 20 + len(index)
	dataOff := keyOff + len(keyTbl)
	hdr := make([]byte, 20)
	copy(hdr, "\x00PSF")
	binary.LittleEndian.PutUint32(hdr[4:], 0x0101) // versao, ignorada
	binary.LittleEndian.PutUint32(hdr[8:], uint32(keyOff))
	binary.LittleEndian.PutUint32(hdr[12:], uint32(dataOff))
	binary.LittleEndian.PutUint32(hdr[16:], uint32(len(keys)))

	out := append(hdr, index...)
	out = append(out, keyTbl...)
	return append(out, dataTbl...)
}

// PKG monta um .pkg com param.sfo e, se icon nao for nil, icon0.png.
func PKG(sfo, icon []byte) []byte {
	type ent struct {
		id   uint32
		data []byte
	}
	ents := []ent{{0x1000, sfo}}
	if icon != nil {
		ents = append(ents, ent{0x1200, icon})
	}

	const tableOff = 0x80
	dataStart := tableOff + 32*len(ents)
	out := make([]byte, dataStart)
	binary.BigEndian.PutUint32(out[0:], 0x7F434E54) // "\x7FCNT"
	binary.BigEndian.PutUint32(out[0x10:], uint32(len(ents)))
	binary.BigEndian.PutUint32(out[0x18:], tableOff)
	for i, e := range ents {
		t := out[tableOff+32*i:]
		binary.BigEndian.PutUint32(t[0x00:], e.id)
		binary.BigEndian.PutUint32(t[0x10:], uint32(len(out)))
		binary.BigEndian.PutUint32(t[0x14:], uint32(len(e.data)))
		out = append(out, e.data...)
	}
	return out
}

// Game e o PKG mais comum nos testes: titulo, content id, categoria e icone.
func Game(title, contentID, category string, icon []byte) []byte {
	return PKG(SFO(map[string]Entry{
		"TITLE":      Text(title),
		"TITLE_ID":   Text(contentID[7:16]),
		"CONTENT_ID": Text(contentID),
		"CATEGORY":   Text(category),
		"APP_VER":    Text("01.00"),
		"ATTRIBUTE":  {Fmt: FmtInt, Int: 0},
	}), icon)
}

// PNG gera uma imagem w x h de uma cor so.
func PNG(w, h int, c color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
