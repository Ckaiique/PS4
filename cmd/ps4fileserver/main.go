// ps4fileserver serve os .pkg de uma pasta do PC para o PS4 e manda o
// console instalar pelo BinLoader do GoldHEN, sem app aberto no PS4.
//
// Tudo se configura pela web (pasta dos jogos, IP do PS4): basta rodar o exe
// e abrir http://localhost:8080/. A config fica em config.json, ao lado do
// executavel.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"ps4fileserver/internal/config"
	"ps4fileserver/internal/server"
	"ps4fileserver/web"
)

func main() {
	port := flag.Int("port", 8080, "porta deste servidor")
	flag.Parse()

	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	cfg := config.Open(filepath.Join(filepath.Dir(exe), "config.json"))
	srv := server.New(cfg, *port, web.FS)

	c := cfg.Get()
	log.Printf("config: %s", cfg.Path())
	if c.Root == "" {
		log.Printf("nenhuma pasta configurada ainda - configure na pagina web")
	} else {
		log.Printf("pasta: %s", c.Root)
	}
	if c.PS4IP != "" {
		log.Printf("PS4: %s", c.PS4IP)
	}
	log.Printf("Abra no navegador: http://localhost:%d/", *port)
	for _, ip := range server.LocalIPs() {
		log.Printf("  ou pela rede: http://%s:%d/", ip, *port)
	}
	if err := http.ListenAndServe(fmt.Sprintf("0.0.0.0:%d", *port), srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
