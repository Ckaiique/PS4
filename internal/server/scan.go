// Procura PS4s na LAN: tenta conectar em TCP nas portas que o BinLoader e o
// Remote PKG Installer usam, varrendo o /24 de cada interface local. Qualquer
// host que responder numa delas vira candidato.
package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kst-tools/internal/installer"
)

// Portas probadas por IP: FTP do GoldHEN (quase sempre aberto, bom sinal) +
// BinLoader (GoldHEN) + Remote PKG Installer.
var ps4ScanPorts = append(append([]int{2121}, installer.DefaultBinLoaderPorts...), 12800, 12801)

type ps4Found struct {
	IP    string `json:"ip"`
	Ports []int  `json:"ports"`
}

type ps4ScanResp struct {
	Found     []ps4Found `json:"found"`
	Scanned   int        `json:"scanned"`
	ElapsedMs int        `json:"elapsed_ms"`
}

// handleAPIScanPS4 varre o /24 e devolve a lista. GET; sem corpo.
func (s *Server) handleAPIScanPS4(w http.ResponseWriter, r *http.Request) {
	// Teto conservador para o scan nao travar a UI por muito tempo.
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	targets, self := localSubnetTargets()
	start := time.Now()

	var (
		mu    sync.Mutex
		found = map[string][]int{}
	)
	sem := make(chan struct{}, 256)
	var wg sync.WaitGroup

	for _, ip := range targets {
		for _, p := range ps4ScanPorts {
			wg.Add(1)
			sem <- struct{}{}
			go func(ip string, p int) {
				defer wg.Done()
				defer func() { <-sem }()
				if ctx.Err() != nil {
					return
				}
				d := net.Dialer{Timeout: 300 * time.Millisecond}
				conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(p)))
				if err != nil {
					return
				}
				conn.Close()
				mu.Lock()
				found[ip] = append(found[ip], p)
				mu.Unlock()
			}(ip, p)
		}
	}
	wg.Wait()

	// Nunca devolve o proprio PC como "PS4".
	for ip := range self {
		delete(found, ip)
	}

	resp := ps4ScanResp{
		Scanned:   len(targets),
		ElapsedMs: int(time.Since(start).Milliseconds()),
		Found:     []ps4Found{},
	}
	for ip, ps := range found {
		sort.Ints(ps)
		resp.Found = append(resp.Found, ps4Found{IP: ip, Ports: ps})
	}
	sort.Slice(resp.Found, func(i, j int) bool { return resp.Found[i].IP < resp.Found[j].IP })

	writeJSON(w, http.StatusOK, resp)
}

// localSubnetTargets devolve os IPs do /24 das interfaces IPv4 UP
// (nao-loopback), e o conjunto dos IPs do proprio PC para excluir depois.
// So varre interfaces cuja mascara e >= /24, para o scan nao explodir num
// /16 ou menor. A rede que alcanca a internet (rota padrao) vem PRIMEIRO,
// porque e onde o PS4 quase sempre esta — assim ele e achado em segundos
// mesmo com varias placas de rede (virtuais, VPN) no PC.
func localSubnetTargets() (targets []string, self map[string]bool) {
	self = map[string]bool{}
	seen := map[string]bool{}

	// Prefixo /24 da interface de saida: a rede a varrer primeiro.
	priority := ""
	if ob := net.ParseIP(outboundIP("8.8.8.8")); ob != nil {
		if o4 := ob.To4(); o4 != nil {
			priority = fmt.Sprintf("%d.%d.%d.", o4[0], o4[1], o4[2])
		}
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, self
	}

	// Enfileira os 254 hosts do /24 que contem este IP, sem repetir.
	expand := func(ip4 net.IP, out *[]string) {
		self[ip4.String()] = true
		for i := 1; i <= 254; i++ {
			t := net.IPv4(ip4[0], ip4[1], ip4[2], byte(i)).String()
			if seen[t] {
				continue
			}
			seen[t] = true
			*out = append(*out, t)
		}
	}

	var pri, rest []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := n.IP.To4()
			if ip4 == nil {
				continue
			}
			ones, bits := n.Mask.Size()
			if bits != 32 || ones < 24 {
				continue
			}
			// Faixa CGNAT 100.64.0.0/10 (Tailscale e afins): nao e rede de
			// casa, so faz o scan perder tempo. Marca como "proprio" e pula.
			if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
				self[ip4.String()] = true
				continue
			}
			if priority != "" && strings.HasPrefix(ip4.String(), priority) {
				expand(ip4, &pri)
			} else {
				expand(ip4, &rest)
			}
		}
	}
	return append(pri, rest...), self
}
