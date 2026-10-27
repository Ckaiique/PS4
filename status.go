// Estado do servidor para a interface: se ha pasta configurada, o IP do PS4,
// quando o PS4 falou com este servidor pela ultima vez e o endereco que ele
// usa para baixar. Mais o teste manual do BinLoader.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"ps4fileserver/installer"
)

var (
	seenMu  sync.Mutex
	ps4Seen time.Time // ultima requisicao vinda do IP do PS4

	// Portas e tempo do teste do BinLoader; os testes trocam.
	probePorts   = installer.DefaultBinLoaderPorts
	probeTimeout = 1500 * time.Millisecond
)

// withSeen anota quando o PS4 faz qualquer requisicao (o app KST abrindo,
// um download). E o "online" da interface: nao fica sondando o console.
func withSeen(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := getCfg(); c.PS4IP != "" && clientIP(r) == c.PS4IP {
			seenMu.Lock()
			ps4Seen = now()
			seenMu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

type statusResp struct {
	Configured bool    `json:"configured"`
	Root       string  `json:"root"`
	PS4IP      string  `json:"ps4_ip"`
	RPIPort    int     `json:"rpi_port"`     // so para a tela de config nao perder o valor ao salvar
	PS4SeenAgo float64 `json:"ps4_seen_ago"` // segundos; -1 se nunca
	ServerURL  string  `json:"server_url"`   // como o PS4 enxerga este servidor
}

func handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	c := getCfg()
	s := statusResp{Configured: c.Root != "", Root: c.Root, PS4IP: c.PS4IP, RPIPort: c.RPIPort, PS4SeenAgo: -1}

	seenMu.Lock()
	if !ps4Seen.IsZero() {
		s.PS4SeenAgo = now().Sub(ps4Seen).Seconds()
	}
	seenMu.Unlock()

	ip := "127.0.0.1"
	if c.PS4IP != "" {
		ip = outboundIP(c.PS4IP)
	} else if ips := localIPs(); len(ips) > 0 {
		ip = ips[0]
	}
	s.ServerURL = fmt.Sprintf("http://%s:%d", ip, serverPort)
	writeJSON(w, http.StatusOK, s)
}

// handleAPIProbe tenta abrir conexao com o BinLoader do PS4 (so conecta e
// fecha, sem enviar nada). Corpo opcional {"ps4_ip": "..."}; sem ele usa o
// IP salvo. So por acao do usuario: nao e chamado em loop.
func handleAPIProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	var req struct {
		PS4IP string `json:"ps4_ip"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req) // corpo vazio vale
	ip := req.PS4IP
	if ip == "" {
		ip = getCfg().PS4IP
	}
	if net.ParseIP(ip) == nil {
		writeJSONError(w, http.StatusBadRequest, "informe um IP valido do PS4")
		return
	}

	var lastErr error
	for _, p := range probePorts {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(p)), probeTimeout)
		if err != nil {
			lastErr = err
			continue
		}
		conn.Close()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "port": p})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":    false,
		"error": fmt.Sprintf("BinLoader nao respondeu em %s (portas %v): %v", ip, probePorts, lastErr),
	})
}
