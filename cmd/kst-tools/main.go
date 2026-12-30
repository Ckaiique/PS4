// kst-tools junta num programa so as duas coisas que o PS4 precisa do PC:
//
//   - porta 80: o host do exploit (site em exploit/), que o navegador do
//     PS4 abre para o jailbreak. Fica na raiz da porta 80 porque o AppCache
//     do console guarda as paginas por essa URL;
//   - porta 8080: a loja (interface web, API do app KST - Loja, downloads dos
//     .pkg e instalacao pelo BinLoader do GoldHEN).
//
// A config da loja fica em config.json, ao lado do executavel.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"kst-tools/internal/config"
	"kst-tools/internal/exploithost"
	"kst-tools/internal/server"
	"kst-tools/web"
)

func main() {
	port := flag.Int("port", 8080, "porta da loja")
	hostPort := flag.Int("host-port", 80, "porta do host do exploit (0 desliga)")
	hostDir := flag.String("host-dir", "", "pasta do site do exploit (padrao: exploit/ ao lado de bin/)")
	flag.Parse()

	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	exeDir := filepath.Dir(exe)
	cfg := config.Open(filepath.Join(exeDir, "config.json"))
	srv := server.New(cfg, *port, web.FS)

	// Pasta do site da destrava (exploit). Ela e servida SEMPRE pela loja em
	// /destrava/ (porta 8080) — assim a destrava funciona mesmo se a porta 80
	// estiver ocupada por outro programa.
	dir := *hostDir
	if dir == "" {
		dir = findHostDir(exeDir)
	}
	srv.SetExploitDir(dir)

	// Opcional: alem de /destrava/, tambem servir a destrava na porta 80 crua
	// (endereco "pelado", o padrao classico do PS4). Se a 80 estiver ocupada,
	// avisa e segue — a loja ja tem a destrava em /destrava/.
	if *hostPort > 0 {
		if startHost(dir, *hostPort, *port) {
			srv.SetHostPort(*hostPort)
		}
	}

	c := cfg.Get()
	log.Printf("config: %s", cfg.Path())
	if c.Root == "" {
		log.Printf("nenhuma pasta de jogos configurada ainda - configure na pagina web")
	} else {
		log.Printf("pasta dos jogos: %s", c.Root)
	}
	if c.PS4IP != "" {
		log.Printf("PS4: %s", c.PS4IP)
	}
	log.Printf("Loja: http://localhost:%d/", *port)
	for _, ip := range server.LocalIPs() {
		log.Printf("  ou pela rede: http://%s:%d/", ip, *port)
	}
	// Anuncia na LAN para o app do PS4 descobrir IP e porta sem config
	// manual (ver beacon.go).
	startBeacon(*port)
	if err := http.ListenAndServe(fmt.Sprintf("0.0.0.0:%d", *port), srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

// findHostDir procura exploit/ ao lado do exe e, se nao achar, um nivel
// acima (o exe fica em bin/ e o site na raiz do projeto).
func findHostDir(exeDir string) string {
	for _, d := range []string{filepath.Join(exeDir, "exploit"), filepath.Join(exeDir, "..", "exploit")} {
		if _, err := os.Stat(filepath.Join(d, "index.html")); err == nil {
			return filepath.Clean(d)
		}
	}
	return filepath.Join(exeDir, "exploit")
}

// startHost sobe o host do exploit em background. Se a porta estiver ocupada
// (outro servidor na 80) ou o site nao existir, avisa e segue so com a loja.
// storePort vai para o Handler montar o botao "Voltar para a Loja".
func startHost(dir string, port, storePort int) bool {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		log.Printf("host do exploit DESLIGADO: nao achei %s (use -host-dir)", filepath.Join(dir, "index.html"))
		return false
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		log.Printf("host do exploit DESLIGADO: porta %d ocupada (%v). Feche o outro servidor e reinicie.", port, err)
		return false
	}
	log.Printf("Host do exploit: %s na porta %d", dir, port)
	for _, ip := range server.LocalIPs() {
		log.Printf("  no navegador do PS4: http://%s%s/", ip, portSuffix(port))
	}
	go func() {
		if err := http.Serve(ln, exploithost.Handler(dir, storePort)); err != nil {
			log.Printf("host do exploit parou: %v", err)
		}
	}()
	return true
}

func portSuffix(port int) string {
	if port == 80 {
		return ""
	}
	return fmt.Sprintf(":%d", port)
}
