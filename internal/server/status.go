// Estado do servidor para a interface: se ha pasta configurada, o IP do PS4,
// quando o PS4 falou com este servidor pela ultima vez e o endereco que ele
// usa para baixar. Mais o teste manual do BinLoader.
package server

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
)

// withSeen anota quando o PS4 faz qualquer requisicao (o app KST abrindo,
// um download). E o "online" da interface: nao fica sondando o console.
func (s *Server) withSeen(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c := s.cfg.Get(); c.PS4IP != "" && clientIP(r) == c.PS4IP {
			s.seenMu.Lock()
			s.ps4Seen = s.now()
			s.seenMu.Unlock()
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
	HostURL    string  `json:"host_url"`     // host do exploit na porta 80; "" se desligado
	Destrava   bool    `json:"destrava"`     // true quando a rota /destrava/ esta disponivel
}

func (s *Server) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	c := s.cfg.Get()
	st := statusResp{Configured: c.Root != "", Root: c.Root, PS4IP: c.PS4IP, RPIPort: c.RPIPort, PS4SeenAgo: -1, Destrava: s.temDestrava()}

	s.seenMu.Lock()
	if !s.ps4Seen.IsZero() {
		st.PS4SeenAgo = s.now().Sub(s.ps4Seen).Seconds()
	}
	s.seenMu.Unlock()

	ip := "127.0.0.1"
	if c.PS4IP != "" {
		ip = outboundIP(c.PS4IP)
	} else if ips := localIPs(); len(ips) > 0 {
		ip = ips[0]
	}
	st.ServerURL = fmt.Sprintf("http://%s:%d", ip, s.port)
	switch {
	case s.hostPort == 80:
		st.HostURL = fmt.Sprintf("http://%s/", ip)
	case s.hostPort > 0:
		st.HostURL = fmt.Sprintf("http://%s:%d/", ip, s.hostPort)
	}
	writeJSON(w, http.StatusOK, st)
}

// handleAPIProbe tenta abrir conexao com o BinLoader do PS4 (so conecta e
// fecha, sem enviar nada). Corpo opcional {"ps4_ip": "..."}; sem ele usa o
// IP salvo. So por acao do usuario: nao e chamado em loop.
func (s *Server) handleAPIProbe(w http.ResponseWriter, r *http.Request) {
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
		ip = s.cfg.Get().PS4IP
	}
	if net.ParseIP(ip) == nil {
		writeJSONError(w, http.StatusBadRequest, "informe um IP valido do PS4")
		return
	}

	var lastErr error
	for _, p := range s.probePorts {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(p)), s.probeTimeout)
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
		"error": fmt.Sprintf("BinLoader nao respondeu em %s (portas %v): %v", ip, s.probePorts, lastErr),
	})
}
