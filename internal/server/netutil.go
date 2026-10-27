package server

import (
	"net"
	"net/http"
	"sort"
)

// localIPs lista os IPv4 desta maquina (sem loopback nem link-local).
func localIPs() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() || ipnet.IP.IsLinkLocalUnicast() {
			continue
		}
		if ip4 := ipnet.IP.To4(); ip4 != nil {
			out = append(out, ip4.String())
		}
	}
	sort.Strings(out)
	return out
}

// LocalIPs e o localIPs para o main mostrar os enderecos ao iniciar.
func LocalIPs() []string { return localIPs() }

// outboundIP descobre qual IP local roteia ate o destino, para montar uma
// URL que o PS4 consiga alcancar mesmo com varios adaptadores no PC.
func outboundIP(target string) string {
	conn, err := net.Dial("udp", net.JoinHostPort(target, "80"))
	if err != nil {
		if ips := localIPs(); len(ips) > 0 {
			return ips[0]
		}
		return "127.0.0.1"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
