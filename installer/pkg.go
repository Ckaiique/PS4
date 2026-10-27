// Leitor de metadados de um .pkg do PS4. Portado (bem resumido) do
// LibOrbisPkg (PkgReader + ParamSfo) usado pelo DirectPackageInstaller:
// so o minimo para popular um PkgInfo e passar pro Install().
//
// Layout que este arquivo entende:
//
//  Header do PKG (big-endian):
//    0x000 magic              = 0x7F "CNT"
//    0x010 pkg_entry_count    u32
//    0x018 pkg_table_offset   u32
//
//  Tabela de entradas (cada entrada 32 bytes, campos BE):
//    0x00 id                  u32   (0x1000 = param.sfo, 0x1200 = icon0.png)
//    0x10 data_offset         u32
//    0x14 data_size           u32
//
//  param.sfo (little-endian):
//    0x00 magic               = "\x00PSF"
//    0x08 key_table_offset    u32
//    0x0C data_table_offset   u32
//    0x10 entries_count       u32
//    Depois: entries_count * 16 bytes de index-table:
//      0x00 key_offset        u16
//      0x02 param_fmt         u16   (0x0404=utf8, 0x0004=int, 0x0204=utf8special)
//      0x04 param_len         u32
//      0x08 param_max_len     u32
//      0x0C data_offset       u32
//
// Chaves que a gente puxa: TITLE, TITLE_ID, CONTENT_ID, CATEGORY.
// O PkgType vai como "PS4" + strings.ToUpper(CATEGORY) (ex. "PS4GD"), igual
// o BGFTContentType do DPI.
package installer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	pkgMagic = 0x7F434E54 // "\x7FCNT"

	pkgHdrEntryCount  = 0x010
	pkgHdrTableOffset = 0x018

	pkgEntrySize       = 32
	pkgEntryIDOff      = 0x00
	pkgEntryDataOffset = 0x10
	pkgEntryDataSize   = 0x14

	entryIDParamSfo = 0x1000
	entryIDIcon0Png = 0x1200

	// "\x00PSF" lido como u32 little-endian: bytes 00 50 53 46 => 0x46535000.
	sfoMagic = 0x46535000

	sfoFmtUtf8        = 0x0404
	sfoFmtInt         = 0x0004
	sfoFmtUtf8Special = 0x0204
)

// ReadPkgInfo abre o .pkg em path, le o cabecalho + param.sfo + icon0.png
// e devolve um PkgInfo pronto pra passar pro Install(). O campo URL fica
// vazio: quem chama preenche depois, baseado em como o arquivo vai ser
// servido.
func ReadPkgInfo(path string) (PkgInfo, error) {
	var info PkgInfo

	f, err := os.Open(path)
	if err != nil {
		return info, fmt.Errorf("pkg: nao abriu %q: %w", path, err)
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return info, fmt.Errorf("pkg: stat em %q: %w", path, err)
	}
	info.PackageSize = st.Size()

	// 1. Header do PKG.
	var hdr [0x20]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return info, fmt.Errorf("pkg: header truncado em %q: %w", path, err)
	}
	if binary.BigEndian.Uint32(hdr[0:4]) != pkgMagic {
		return info, fmt.Errorf("pkg: assinatura invalida em %q (nao e um PKG do PS4)", path)
	}
	entryCount := binary.BigEndian.Uint32(hdr[pkgHdrEntryCount:])
	tableOff := binary.BigEndian.Uint32(hdr[pkgHdrTableOffset:])

	if entryCount == 0 || entryCount > 4096 {
		return info, fmt.Errorf("pkg: numero de entradas suspeito (%d) em %q", entryCount, path)
	}
	tableEnd := int64(tableOff) + int64(entryCount)*pkgEntrySize
	if int64(tableOff) < int64(len(hdr)) || tableEnd > info.PackageSize {
		return info, fmt.Errorf("pkg: tabela de entradas fora do arquivo (offset=0x%X, count=%d) em %q",
			tableOff, entryCount, path)
	}

	// 2. Le a tabela inteira de uma vez.
	table := make([]byte, int(entryCount)*pkgEntrySize)
	if _, err := f.ReadAt(table, int64(tableOff)); err != nil {
		return info, fmt.Errorf("pkg: lendo tabela de entradas: %w", err)
	}

	// 3. Localiza param.sfo e icon0.png.
	var sfoOff, sfoSize uint32
	var iconOff, iconSize uint32
	for i := uint32(0); i < entryCount; i++ {
		e := table[i*pkgEntrySize : (i+1)*pkgEntrySize]
		id := binary.BigEndian.Uint32(e[pkgEntryIDOff:])
		dOff := binary.BigEndian.Uint32(e[pkgEntryDataOffset:])
		dSize := binary.BigEndian.Uint32(e[pkgEntryDataSize:])
		switch id {
		case entryIDParamSfo:
			sfoOff, sfoSize = dOff, dSize
		case entryIDIcon0Png:
			iconOff, iconSize = dOff, dSize
		}
	}
	if sfoSize == 0 {
		return info, fmt.Errorf("pkg: param.sfo nao encontrado em %q", path)
	}
	if int64(sfoOff)+int64(sfoSize) > info.PackageSize {
		return info, fmt.Errorf("pkg: param.sfo fora do arquivo em %q", path)
	}

	// 4. Carrega e parseia param.sfo.
	sfo := make([]byte, sfoSize)
	if _, err := f.ReadAt(sfo, int64(sfoOff)); err != nil {
		return info, fmt.Errorf("pkg: lendo param.sfo: %w", err)
	}
	fields, err := parseSfo(sfo)
	if err != nil {
		return info, fmt.Errorf("pkg: param.sfo invalido em %q: %w", path, err)
	}

	title := strings.TrimRight(fields["TITLE"], "\x00")
	titleID := strings.TrimRight(fields["TITLE_ID"], "\x00")
	contentID := strings.TrimRight(fields["CONTENT_ID"], "\x00")
	category := strings.TrimRight(fields["CATEGORY"], "\x00")

	info.FriendlyName = title
	if info.FriendlyName == "" {
		info.FriendlyName = titleID
	}
	if info.FriendlyName == "" {
		base := filepath.Base(path)
		if ext := filepath.Ext(base); ext != "" {
			base = base[:len(base)-len(ext)]
		}
		info.FriendlyName = base
	}
	info.ContentID = contentID
	if category != "" {
		info.PkgType = "PS4" + strings.ToUpper(category)
	}

	// 5. Icon0 e opcional.
	if iconSize > 0 && int64(iconOff)+int64(iconSize) <= info.PackageSize {
		buf := make([]byte, iconSize)
		if _, err := f.ReadAt(buf, int64(iconOff)); err == nil {
			info.IconData = buf
		}
	}

	return info, nil
}

// parseSfo le um blob param.sfo e devolve as entradas como mapa chave->valor
// bruto (string com NULs no fim; o chamador que apare). Valores inteiros
// aparecem como string decimal.
func parseSfo(buf []byte) (map[string]string, error) {
	if len(buf) < 20 {
		return nil, errors.New("sfo: header truncado")
	}
	if binary.LittleEndian.Uint32(buf[0:4]) != sfoMagic {
		return nil, errors.New("sfo: magic invalido")
	}
	keyTblOff := binary.LittleEndian.Uint32(buf[0x08:])
	dataTblOff := binary.LittleEndian.Uint32(buf[0x0C:])
	count := binary.LittleEndian.Uint32(buf[0x10:])

	if count > 4096 {
		return nil, fmt.Errorf("sfo: numero de entradas suspeito (%d)", count)
	}
	indexEnd := 20 + int64(count)*16
	if int64(keyTblOff) < indexEnd || int64(dataTblOff) < int64(keyTblOff) ||
		int64(dataTblOff) > int64(len(buf)) {
		return nil, errors.New("sfo: tabelas de chave/data fora de ordem")
	}

	out := make(map[string]string, count)
	for i := uint32(0); i < count; i++ {
		base := 20 + int(i)*16
		if base+16 > len(buf) {
			return nil, errors.New("sfo: index-table truncado")
		}
		keyOff := binary.LittleEndian.Uint16(buf[base:])
		paramFmt := binary.LittleEndian.Uint16(buf[base+2:])
		paramLen := binary.LittleEndian.Uint32(buf[base+4:])
		dataOff := binary.LittleEndian.Uint32(buf[base+12:])

		keyStart := int(keyTblOff) + int(keyOff)
		if keyStart < 0 || keyStart >= len(buf) {
			return nil, errors.New("sfo: key_offset fora do buffer")
		}
		key := readCString(buf[keyStart:])

		dataStart := int(dataTblOff) + int(dataOff)
		dataEnd := dataStart + int(paramLen)
		if dataStart < 0 || dataEnd > len(buf) || dataEnd < dataStart {
			return nil, fmt.Errorf("sfo: data fora do buffer para %q", key)
		}
		raw := buf[dataStart:dataEnd]

		switch paramFmt {
		case sfoFmtUtf8, sfoFmtUtf8Special:
			out[key] = string(raw)
		case sfoFmtInt:
			if len(raw) >= 4 {
				v := binary.LittleEndian.Uint32(raw)
				out[key] = fmt.Sprintf("%d", v)
			}
		default:
			// Formato desconhecido: guarda cru pra nao perder.
			out[key] = string(raw)
		}
	}
	return out, nil
}

func readCString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}
