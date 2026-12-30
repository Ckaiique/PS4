// Beacon: anuncia este servidor na LAN por UDP broadcast a cada 2 segundos,
// para o app KST - Loja do PS4 descobrir IP e porta automaticamente, sem
// hardcode no .pkg. Pacote: "KST1|<porta_http>|<nome_do_pc>".
//
// Manda em todos os broadcasts das interfaces IPv4 UP (Wi-Fi + Ethernet,
// VMs), nao so a da rota default. Se falhar em todas, cai pro 255.255.255.255
// global como ultima tentativa.
package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"time"
)

const beaconPort = 27500

// startBeacon sobe o beacon em background. Chamar depois do servidor abrir.
func startBeacon(httpPort int) {
	name, _ := os.Hostname()
	if name == "" {
		name = "KST-Server"
	}
	payload := []byte(fmt.Sprintf("KST1|%d|%s", httpPort, name))

	pc, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		log.Printf("beacon UDP: desligado (%v)", err)
		return
	}
	if err := enableBroadcast(pc); err != nil {
		// Nao e fatal: em alguns SOs o WriteTo para broadcast funciona
		// sem SO_BROADCAST, so avisa.
		log.Printf("beacon UDP: SO_BROADCAST falhou (%v); seguindo mesmo assim", err)
	}
	log.Printf("beacon UDP: anunciando porta %d como %q em :%d (a cada 2s)",
		httpPort, name, beaconPort)

	go func() {
		defer pc.Close()
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			sendBeacon(pc, payload)
			<-tick.C
		}
	}()
}

// sendBeacon envia o pacote no broadcast de cada interface IPv4 UP (nao
// loopback). Interfaces sem endereco util sao ignoradas.
func sendBeacon(pc net.PacketConn, payload []byte) {
	ifaces, err := net.Interfaces()
	if err != nil {
		pc.WriteTo(payload, &net.UDPAddr{IP: net.IPv4bcast, Port: beaconPort})
		return
	}
	sent := 0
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
			mask := n.Mask
			if len(mask) != net.IPv4len {
				continue
			}
			bcast := make(net.IP, net.IPv4len)
			for i := 0; i < net.IPv4len; i++ {
				bcast[i] = ip4[i] | ^mask[i]
			}
			if _, err := pc.WriteTo(payload, &net.UDPAddr{IP: bcast, Port: beaconPort}); err == nil {
				sent++
			}
		}
	}
	if sent == 0 {
		pc.WriteTo(payload, &net.UDPAddr{IP: net.IPv4bcast, Port: beaconPort})
	}
}
