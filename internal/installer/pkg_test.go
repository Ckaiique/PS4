package installer

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ps4fileserver/internal/testpkg"
)

func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadPkgInfoSintetico(t *testing.T) {
	icon := testpkg.PNG(4, 4, color.NRGBA{255, 0, 0, 255})
	data := testpkg.Game("Jogo Teste", "IV0000-TEST00001_00-JOGOTESTE0000000", "gd", icon)
	p := writeTemp(t, "jogo.pkg", data)

	info, err := ReadPkgInfo(p)
	if err != nil {
		t.Fatalf("ReadPkgInfo: %v", err)
	}
	if info.FriendlyName != "Jogo Teste" {
		t.Errorf("FriendlyName = %q", info.FriendlyName)
	}
	if info.ContentID != "IV0000-TEST00001_00-JOGOTESTE0000000" {
		t.Errorf("ContentID = %q", info.ContentID)
	}
	if info.PkgType != "PS4GD" {
		t.Errorf("PkgType = %q, esperado PS4GD (categoria em maiusculas)", info.PkgType)
	}
	if info.PackageSize != int64(len(data)) {
		t.Errorf("PackageSize = %d, esperado %d", info.PackageSize, len(data))
	}
	if !bytes.Equal(info.IconData, icon) {
		t.Errorf("IconData diferente do icone gravado")
	}
	if info.URL != "" {
		t.Errorf("URL deveria vir vazia; veio %q", info.URL)
	}
}

func TestReadPkgInfoNomeReserva(t *testing.T) {
	cid := "IV0000-TEST00001_00-JOGOTESTE0000000"
	cases := []struct {
		name    string
		entries map[string]testpkg.Entry
		file    string
		want    string
	}{
		{"sem TITLE usa TITLE_ID",
			map[string]testpkg.Entry{"TITLE_ID": testpkg.Text("TEST00001"), "CONTENT_ID": testpkg.Text(cid)},
			"x.pkg", "TEST00001"},
		{"sem TITLE nem TITLE_ID usa o nome do arquivo",
			map[string]testpkg.Entry{"CONTENT_ID": testpkg.Text(cid)},
			"Meu Jogo v1.pkg", "Meu Jogo v1"},
		{"TITLE com formato utf8 especial",
			map[string]testpkg.Entry{"TITLE": {Fmt: testpkg.FmtUtf8Special, Str: "Especial\x00"}},
			"x.pkg", "Especial"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := writeTemp(t, tc.file, testpkg.PKG(testpkg.SFO(tc.entries), nil))
			info, err := ReadPkgInfo(p)
			if err != nil {
				t.Fatalf("ReadPkgInfo: %v", err)
			}
			if info.FriendlyName != tc.want {
				t.Errorf("FriendlyName = %q, esperado %q", info.FriendlyName, tc.want)
			}
		})
	}
}

func TestReadPkgInfoSemCategoriaNemIcone(t *testing.T) {
	sfo := testpkg.SFO(map[string]testpkg.Entry{"TITLE": testpkg.Text("Sem Categoria")})
	p := writeTemp(t, "x.pkg", testpkg.PKG(sfo, nil))
	info, err := ReadPkgInfo(p)
	if err != nil {
		t.Fatalf("ReadPkgInfo: %v", err)
	}
	if info.PkgType != "" {
		t.Errorf("PkgType = %q, esperado vazio sem CATEGORY", info.PkgType)
	}
	if info.IconData != nil {
		t.Errorf("IconData deveria ser nil sem icon0.png")
	}
}

func TestReadPkgInfoIconeForaDoArquivo(t *testing.T) {
	data := testpkg.Game("X", "IV0000-TEST00001_00-JOGOTESTE0000000", "gd", []byte("icone"))
	// Segunda entrada (icone): aumenta o tamanho para passar do fim do arquivo.
	binary.BigEndian.PutUint32(data[0x80+32+0x14:], uint32(len(data)*2))
	info, err := ReadPkgInfo(writeTemp(t, "x.pkg", data))
	if err != nil {
		t.Fatalf("icone invalido nao deveria ser erro: %v", err)
	}
	if info.IconData != nil {
		t.Errorf("IconData deveria ser ignorado quando sai do arquivo")
	}
}

func TestReadPkgInfoErros(t *testing.T) {
	good := testpkg.Game("X", "IV0000-TEST00001_00-JOGOTESTE0000000", "gd", nil)
	mut := func(f func(b []byte) []byte) []byte {
		return f(append([]byte(nil), good...))
	}
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"header truncado", good[:10], "header truncado"},
		{"magic errado", mut(func(b []byte) []byte { b[0] = 0; return b }), "assinatura invalida"},
		{"zero entradas", mut(func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[0x10:], 0)
			return b
		}), "numero de entradas suspeito"},
		{"entradas demais", mut(func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[0x10:], 5000)
			return b
		}), "numero de entradas suspeito"},
		{"tabela fora do arquivo", mut(func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[0x18:], uint32(len(b)))
			return b
		}), "tabela de entradas fora"},
		{"tabela sobre o header", mut(func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[0x18:], 0x10)
			return b
		}), "tabela de entradas fora"},
		{"sem param.sfo", mut(func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[0x80:], 0x1200)
			return b
		}), "param.sfo nao encontrado"},
		{"param.sfo fora do arquivo", mut(func(b []byte) []byte {
			binary.BigEndian.PutUint32(b[0x80+0x14:], uint32(len(b)))
			return b
		}), "param.sfo fora do arquivo"},
		{"param.sfo corrompido", mut(func(b []byte) []byte {
			off := binary.BigEndian.Uint32(b[0x80+0x10:])
			b[off+1] = 'X'
			return b
		}), "param.sfo invalido"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadPkgInfo(writeTemp(t, "x.pkg", tc.data))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("erro = %v, esperado contendo %q", err, tc.want)
			}
		})
	}
}

func TestReadPkgInfoArquivoInexistente(t *testing.T) {
	_, err := ReadPkgInfo(filepath.Join(t.TempDir(), "nao-existe.pkg"))
	if err == nil || !strings.Contains(err.Error(), "nao abriu") {
		t.Errorf("erro = %v, esperado 'nao abriu'", err)
	}
}

func TestParseSfoValores(t *testing.T) {
	sfo := testpkg.SFO(map[string]testpkg.Entry{
		"TITLE":     testpkg.Text("Nome"),
		"ATTRIBUTE": {Fmt: testpkg.FmtInt, Int: 1234},
		"ESTRANHO":  {Fmt: 0x9999, Str: "cru"},
	})
	got, err := parseSfo(sfo)
	if err != nil {
		t.Fatalf("parseSfo: %v", err)
	}
	if got["TITLE"] != "Nome\x00" {
		t.Errorf("TITLE = %q (o NUL fica para quem chama aparar)", got["TITLE"])
	}
	if got["ATTRIBUTE"] != "1234" {
		t.Errorf("ATTRIBUTE = %q, esperado inteiro como texto", got["ATTRIBUTE"])
	}
	if got["ESTRANHO"] != "cru" {
		t.Errorf("formato desconhecido deveria guardar os bytes crus; veio %q", got["ESTRANHO"])
	}
}

func TestParseSfoErros(t *testing.T) {
	good := testpkg.SFO(map[string]testpkg.Entry{"TITLE": testpkg.Text("Nome")})
	mut := func(f func(b []byte)) []byte {
		b := append([]byte(nil), good...)
		f(b)
		return b
	}
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"curto demais", good[:10], "header truncado"},
		{"magic errado", mut(func(b []byte) { b[1] = 'X' }), "magic invalido"},
		{"entradas demais", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[0x10:], 5000) }), "suspeito"},
		{"tabela de chaves antes do indice", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[0x08:], 4) }), "fora de ordem"},
		{"dados antes das chaves", mut(func(b []byte) {
			binary.LittleEndian.PutUint32(b[0x0C:], binary.LittleEndian.Uint32(b[0x08:])-1)
		}), "fora de ordem"},
		{"dados alem do fim", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[0x0C:], uint32(len(b)+1)) }), "fora de ordem"},
		{"chave fora do buffer", mut(func(b []byte) { binary.LittleEndian.PutUint16(b[20:], 0xFFFF) }), "key_offset fora"},
		{"valor fora do buffer", mut(func(b []byte) { binary.LittleEndian.PutUint32(b[20+4:], 0xFFFF) }), "data fora do buffer"},
		{"indice truncado", mut(func(b []byte) {
			binary.LittleEndian.PutUint32(b[0x10:], 50)
			binary.LittleEndian.PutUint32(b[0x08:], 20+50*16)
			binary.LittleEndian.PutUint32(b[0x0C:], 20+50*16)
		}), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseSfo(tc.data)
			if err == nil {
				t.Fatalf("esperava erro")
			}
			if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Errorf("erro = %v, esperado contendo %q", err, tc.want)
			}
		})
	}
}

func TestReadCString(t *testing.T) {
	if got := readCString([]byte("abc\x00def")); got != "abc" {
		t.Errorf("com NUL: %q", got)
	}
	if got := readCString([]byte("semnul")); got != "semnul" {
		t.Errorf("sem NUL: %q", got)
	}
}

// PKG real, quando existir na maquina (nao roda em CI).
func TestReadPkgInfoReal(t *testing.T) {
	path := `D:\ps4\games\IV0000-KSTT00001_00-ALVODETESTE00000.pkg`
	if _, err := os.Stat(path); err != nil {
		t.Skipf("arquivo de teste nao existe: %s", path)
	}
	info, err := ReadPkgInfo(path)
	if err != nil {
		t.Fatalf("ReadPkgInfo: %v", err)
	}
	if info.FriendlyName != "KST - Alvo" || info.ContentID != "IV0000-KSTT00001_00-ALVODETESTE00000" ||
		info.PkgType != "PS4GD" || info.PackageSize != 6619136 {
		t.Errorf("metadados inesperados: %+v", info)
	}
	if !bytes.HasPrefix(info.IconData, []byte("\x89PNG")) {
		t.Errorf("IconData nao comeca com magic PNG")
	}
}
