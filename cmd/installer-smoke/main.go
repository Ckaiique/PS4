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
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"ps4fileserver/installer"
)

func main() {
	ps4 := flag.String("ps4", "", "IP do PS4")
	pc := flag.String("pc", "", "IP deste PC na mesma rede")
	url := flag.String("url", "", "URL direta do PKG (ex. http://PC:8080/foo.pkg)")
	name := flag.String("name", "KST - Alvo", "nome exibido na notificacao")
	cid := flag.String("cid", "IV0000-KSTT00001_00-ALVODETESTE00000", "content id (36 chars)")
	pkgType := flag.String("type", "PS4GD", "BGFT content type")
	pkgFile := flag.String("file", "", "opcional: caminho local do .pkg so para medir tamanho (ignora -size se vier)")
	size := flag.Int64("size", 0, "tamanho do PKG em bytes")
	flag.Parse()

	if *pkgFile != "" {
		info, err := os.Stat(*pkgFile)
		if err != nil {
			log.Fatalf("nao conseguiu abrir %s: %v", *pkgFile, err)
		}
		if !info.Mode().IsRegular() {
			log.Fatalf("%s nao e arquivo regular", *pkgFile)
		}
		*size = info.Size()
		fmt.Printf("tamanho medido em %s: %d bytes\n", filepath.Base(*pkgFile), *size)
	}

	if *ps4 == "" || *pc == "" || *url == "" || *size == 0 {
		flag.Usage()
		log.Fatal("faltam -ps4, -pc, -url e tamanho (via -size ou -file)")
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
		Log: func(s string) { fmt.Println("[installer]", s) },
	}

	if err := installer.Install(cfg); err != nil {
		log.Fatalf("falhou: %v", err)
	}
	fmt.Println("ok — comando enviado. Confira a notificacao de instalacao no PS4.")
}
