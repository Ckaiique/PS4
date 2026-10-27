// Package installer envia PKGs para o PS4 jailbreakado sem precisar de nenhum
// app aberto no console. O caminho:
//
//  1. Carregar um payload pequeno (16 KB) no BinLoader do GoldHEN (porta 9090
//     por padrao). O payload foi retirado do projeto DirectPackageInstaller
//     (marcussacana/DirectPackageInstaller) e esta embutido aqui.
//  2. O payload roda em contexto de kernel e conecta de volta no PC, numa
//     porta TCP que escolhemos. Essa porta vai gravada no proprio payload
//     antes de enviar (patch de IP+porta sobre uma assinatura de bytes 0xB4).
//  3. Pela conexao de volta, mandamos uma mensagem binaria "New Package" com
//     a URL do PKG, nome, content id, tipo e tamanho. O payload entao fala
//     com o servico BGFT do console e dispara a instalacao em background.
//
// Protocolo portado do PayloadService.cs do DPI.
package installer

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"
)

//go:embed payload.bin
var payloadBin []byte

// Sentinela de 6 bytes que o payload traz onde o IP (4) + porta (2) do PC
// devem ser gravados. Mesma marca usada pelo DPI.
var patchMarker = []byte{0xB4, 0xB4, 0xB4, 0xB4, 0xB4, 0xB4}

// DefaultBinLoaderPorts sao as portas em que o BinLoader pode estar
// escutando, na ordem testada. 9090 e o default do
// GoldHEN; 9021 e 9020 cobrem versoes antigas e MiraLoader.
var DefaultBinLoaderPorts = []int{9090, 9021, 9020}

// PkgInfo descreve um pacote para o payload. Todos os campos vem do proprio
// PKG, menos a URL (que depende de onde o fileserver vai expor o arquivo).
type PkgInfo struct {
	URL          string // de onde o PS4 baixa o PKG, ex. http://192.168.0.67:8080/foo.pkg
	FriendlyName string // nome exibido na notificacao do sistema (TITLE do param.sfo)
	ContentID    string // ex. IV0000-KSTT00001_00-ALVODETESTE00000
	PkgType      string // BGFT content type, ex. "PS4GD" para game digital
	PackageSize  int64  // tamanho do arquivo em bytes
	IconData     []byte // icon0.png em bytes (pode ser nil / vazio)
}

// Config junta tudo que a chamada precisa saber.
type Config struct {
	PS4IP string // IP do console
	PCIP  string // IP deste PC na mesma rede do console
	Info  PkgInfo

	// BinLoaderPort, se != 0, substitui a lista default (9090/9021/9020).
	BinLoaderPort int

	// ServicePort, se != 0, forca a porta local que o payload vai conectar.
	// 0 deixa o SO escolher.
	ServicePort int

	// DialTimeout e o tempo max tentando conectar no BinLoader. Default 3s.
	DialTimeout time.Duration

	// AcceptTimeout e o tempo max esperando o payload conectar de volta.
	// Default 15s (o payload demora alguns segundos para subir).
	AcceptTimeout time.Duration

	// Log recebe mensagens de progresso. Pode ser nil.
	Log func(string)
}

func (c *Config) log(s string) {
	if c.Log != nil {
		c.Log(s)
	}
}

// Install executa o fluxo completo: envia o payload, aceita a volta, manda
// o comando "New Package" e retorna. Em sucesso, a instalacao ja esta em
// andamento no console; nao bloqueia esperando ela terminar.
func Install(cfg Config) error {
	if cfg.PS4IP == "" {
		return errors.New("installer: PS4IP vazio")
	}
	if cfg.PCIP == "" {
		return errors.New("installer: PCIP vazio")
	}
	if cfg.Info.URL == "" {
		return errors.New("installer: URL do PKG vazia")
	}
	if cfg.Info.ContentID == "" {
		return errors.New("installer: ContentID vazio")
	}
	if cfg.Info.PkgType == "" {
		return errors.New("installer: PkgType vazio (ex. PS4GD)")
	}
	if cfg.Info.PackageSize <= 0 {
		return errors.New("installer: PackageSize deve ser > 0")
	}
	if cfg.DialTimeout == 0 {
		cfg.DialTimeout = 3 * time.Second
	}
	if cfg.AcceptTimeout == 0 {
		cfg.AcceptTimeout = 15 * time.Second
	}

	// 1. Abre o listener local onde o payload vai conectar.
	listenAddr := fmt.Sprintf("%s:%d", cfg.PCIP, cfg.ServicePort)
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		// Se nao conseguir no IP especifico, tenta em 0.0.0.0 para contornar
		// adaptadores multiplos ou IP ainda nao bindavel.
		ln, err = net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", cfg.ServicePort))
		if err != nil {
			return fmt.Errorf("installer: nao abriu listener local: %w", err)
		}
	}
	defer ln.Close()

	localPort := ln.Addr().(*net.TCPAddr).Port
	cfg.log(fmt.Sprintf("servico local escutando em %s (porta %d)", ln.Addr(), localPort))

	// 2. Prepara copia do payload com nosso IP+porta no lugar da marca 0xB4.
	patched, err := patchPayload(cfg.PCIP, uint16(localPort))
	if err != nil {
		return err
	}

	// 3. Conecta no BinLoader e envia o payload.
	if err := sendPayload(cfg, patched); err != nil {
		return err
	}
	cfg.log(fmt.Sprintf("payload enviado (%d bytes); aguardando o PS4 conectar de volta...", len(patched)))

	// 4. Aceita a conexao de volta.
	deadline := time.Now().Add(cfg.AcceptTimeout)
	if tcpLn, ok := ln.(*net.TCPListener); ok {
		_ = tcpLn.SetDeadline(deadline)
	}
	conn, err := ln.Accept()
	if err != nil {
		return fmt.Errorf("installer: PS4 nao conectou de volta em %s: %w", cfg.AcceptTimeout, err)
	}
	defer conn.Close()
	cfg.log(fmt.Sprintf("PS4 conectou de %s; enviando dados do PKG...", conn.RemoteAddr()))

	// 5. Monta e envia a mensagem "New Package".
	msg := buildNewPackageMsg(cfg.Info)
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(msg); err != nil {
		return fmt.Errorf("installer: falha enviando comando de instalacao: %w", err)
	}
	cfg.log(fmt.Sprintf("comando de instalacao enviado (%d bytes). A instalacao segue em background no PS4.", len(msg)))
	return nil
}

// patchPayload cria uma copia do payload embutido com o IP (4 bytes big-endian
// na ordem natural) e a porta (2 bytes big-endian) gravados sobre a sentinela.
// Big-endian para a porta e o que o DPI faz (BitConverter.GetBytes(port).Reverse()
// em C# equivale a serializar em BE).
func patchPayload(ip string, port uint16) ([]byte, error) {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return nil, fmt.Errorf("installer: IP invalido: %q", ip)
	}
	v4 := parsed.To4()
	if v4 == nil {
		return nil, fmt.Errorf("installer: IP nao e IPv4: %q", ip)
	}

	out := make([]byte, len(payloadBin))
	copy(out, payloadBin)

	off := indexBytes(out, patchMarker)
	if off < 0 {
		return nil, errors.New("installer: assinatura 0xB4*6 nao encontrada no payload (payload corrompido?)")
	}

	// IP ocupa 4 bytes, porta os 2 seguintes = total 6 bytes (mesma marca).
	copy(out[off:off+4], v4)
	binary.BigEndian.PutUint16(out[off+4:off+6], port)
	return out, nil
}

// sendPayload tenta conectar numa das portas de BinLoader e manda o payload
// inteiro de uma vez.
func sendPayload(cfg Config, data []byte) error {
	ports := DefaultBinLoaderPorts
	if cfg.BinLoaderPort != 0 {
		ports = []int{cfg.BinLoaderPort}
	}

	var lastErr error
	for _, p := range ports {
		addr := net.JoinHostPort(cfg.PS4IP, strconv.Itoa(p))
		cfg.log(fmt.Sprintf("conectando no BinLoader em %s", addr))
		conn, err := net.DialTimeout("tcp", addr, cfg.DialTimeout)
		if err != nil {
			lastErr = err
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err = conn.Write(data)
		_ = conn.Close()
		if err != nil {
			return fmt.Errorf("installer: envio do payload em %s falhou: %w", addr, err)
		}
		return nil
	}
	return fmt.Errorf("installer: nao conectou em nenhuma porta do BinLoader (%v): %w",
		ports, lastErr)
}

// buildNewPackageMsg serializa o comando "New Package" no formato esperado
// pelo payload (ver PayloadService.cs::SendPKGPayload do DPI).
//
// Layout (little-endian para todos os uint32):
//
//	u32 opcode   = 1   (1 = novo pacote; 0 seria "exit")
//	u32 urlLen   + bytes
//	u32 nameLen  + bytes
//	u32 idLen    + bytes
//	u32 typeLen  + bytes
//	u32 pkgSize  (truncado para 32 bits, como o DPI faz)
//	u32 iconLen  + bytes (0 se nao houver icone)
func buildNewPackageMsg(info PkgInfo) []byte {
	var buf []byte
	appendU32 := func(v uint32) {
		var tmp [4]byte
		binary.LittleEndian.PutUint32(tmp[:], v)
		buf = append(buf, tmp[:]...)
	}
	appendField := func(s string) {
		b := []byte(s)
		appendU32(uint32(len(b)))
		buf = append(buf, b...)
	}

	appendU32(1) // opcode: new package
	appendField(info.URL)
	appendField(info.FriendlyName)
	appendField(info.ContentID)
	appendField(info.PkgType)

	// PackageSize vai como u32 — igual ao DPI. Para PKGs > 4 GiB isso
	// trunca; o PS4 ainda assim baixa o arquivo inteiro.
	appendU32(uint32(info.PackageSize))

	if len(info.IconData) == 0 {
		appendU32(0)
	} else {
		appendU32(uint32(len(info.IconData)))
		buf = append(buf, info.IconData...)
	}
	return buf
}

// indexBytes e um Index simples sem alocar; evita importar bytes so para isso.
func indexBytes(haystack, needle []byte) int {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return -1
	}
	for i := 0; i <= len(haystack)-len(needle); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

