// Smoke test: envia o payload e dispara a instalacao do Alvo via o pacote
// installer. Deixa fora da UI web para validar o core antes de integrar.
//
// Uso:
//
//	go run ./cmd/installer-smoke -ps4 192.168.0.84 -pc 192.168.0.67 \
//	    -url http://192.168.0.67:8080/IV0000-KSTT00001_00-ALVODETESTE00000.pkg \
//	    -size <tamanho-em-bytes>
//
// Pre-requisito: o ps4fileserver.exe (ou outro HTTP server) precisa estar
// servindo a URL acima.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"ps4fileserver/internal/installer"
)

// install e o installer.Install; os testes trocam por um falso.
var install = installer.Install

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		log.Fatal(err)
	}
}

// run faz o trabalho do main, sem encerrar o processo: devolve o erro.
func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("installer-smoke", flag.ContinueOnError)
	fs.SetOutput(out)
	ps4 := fs.String("ps4", "", "IP do PS4")
	pc := fs.String("pc", "", "IP deste PC na mesma rede")
	url := fs.String("url", "", "URL direta do PKG (ex. http://PC:8080/foo.pkg)")
	name := fs.String("name", "KST - Alvo", "nome exibido na notificacao")
	cid := fs.String("cid", "IV0000-KSTT00001_00-ALVODETESTE00000", "content id (36 chars)")
	pkgType := fs.String("type", "PS4GD", "BGFT content type")
	pkgFile := fs.String("file", "", "opcional: caminho local do .pkg so para medir tamanho (ignora -size se vier)")
	size := fs.Int64("size", 0, "tamanho do PKG em bytes")
	binLoader := fs.Int("binloader", 0, "porta do BinLoader (0 = tenta 9090, 9021 e 9020)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *pkgFile != "" {
		info, err := os.Stat(*pkgFile)
		if err != nil {
			return fmt.Errorf("nao conseguiu abrir %s: %w", *pkgFile, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s nao e arquivo regular", *pkgFile)
		}
		*size = info.Size()
		fmt.Fprintf(out, "tamanho medido em %s: %d bytes\n", filepath.Base(*pkgFile), *size)
	}

	if *ps4 == "" || *pc == "" || *url == "" || *size == 0 {
		fs.Usage()
		return errors.New("faltam -ps4, -pc, -url e tamanho (via -size ou -file)")
	}

	cfg := installer.Config{
		PS4IP: *ps4,
		PCIP:  *pc,
		Info: installer.PkgInfo{
			URL:          *url,
			FriendlyName: *name,
			ContentID:    *cid,
			PkgType:      *pkgType,
			PackageSize:  *size,
		},
		BinLoaderPort: *binLoader,
		Log:           func(s string) { fmt.Fprintln(out, "[installer]", s) },
	}

	if err := install(cfg); err != nil {
		return fmt.Errorf("falhou: %w", err)
	}
	fmt.Fprintln(out, "ok — comando enviado. Confira a notificacao de instalacao no PS4.")
	return nil
}
