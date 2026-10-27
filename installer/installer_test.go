package installer

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func validInfo() PkgInfo {
	return PkgInfo{
		URL:          "http://127.0.0.1:8080/jogo.pkg",
		FriendlyName: "Jogo",
		ContentID:    "IV0000-TEST00001_00-JOGOTESTE0000000",
		PkgType:      "PS4GD",
		PackageSize:  1234,
		IconData:     []byte("png"),
	}
}

func TestPatchPayload(t *testing.T) {
	off := indexBytes(payloadBin, patchMarker)
	if off < 0 {
		t.Fatal("payload embutido sem a marca 0xB4*6")
	}
	out, err := patchPayload("192.168.0.67", 0xABCD)
	if err != nil {
		t.Fatalf("patchPayload: %v", err)
	}
	if len(out) != len(payloadBin) {
		t.Fatalf("tamanho mudou: %d -> %d", len(payloadBin), len(out))
	}
	want := []byte{192, 168, 0, 67, 0xAB, 0xCD}
	if !bytes.Equal(out[off:off+6], want) {
		t.Errorf("patch = % X, esperado % X", out[off:off+6], want)
	}
	// O resto fica igual e o payload original nao e alterado.
	if !bytes.Equal(out[:off], payloadBin[:off]) || !bytes.Equal(out[off+6:], payloadBin[off+6:]) {
		t.Errorf("bytes fora da marca foram alterados")
	}
	if indexBytes(payloadBin, patchMarker) != off {
		t.Errorf("o payload embutido foi modificado pelo patch")
	}
}

func TestPatchPayloadIPInvalido(t *testing.T) {
	for _, ip := range []string{"", "abc", "999.1.1.1", "::1"} {
		if _, err := patchPayload(ip, 1); err == nil {
			t.Errorf("patchPayload(%q) deveria falhar", ip)
		}
	}
}

func TestPatchPayloadSemMarca(t *testing.T) {
	orig := payloadBin
	defer func() { payloadBin = orig }()
	payloadBin = []byte("payload sem a marca")
	if _, err := patchPayload("10.0.0.1", 1); err == nil || !strings.Contains(err.Error(), "assinatura") {
		t.Errorf("erro = %v, esperado 'assinatura'", err)
	}
}

// decodeMsg le a mensagem "New Package" no formato de buildNewPackageMsg.
func decodeMsg(t *testing.T, b []byte) (op uint32, fields []string, size uint32, icon []byte) {
	t.Helper()
	r := bytes.NewReader(b)
	u32 := func() uint32 {
		var v uint32
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			t.Fatalf("mensagem truncada: %v", err)
		}
		return v
	}
	str := func() []byte {
		n := u32()
		buf := make([]byte, n)
		if _, err := io.ReadFull(r, buf); err != nil {
			t.Fatalf("campo truncado: %v", err)
		}
		return buf
	}
	op = u32()
	for i := 0; i < 4; i++ {
		fields = append(fields, string(str()))
	}
	size = u32()
	icon = str()
	if r.Len() != 0 {
		t.Fatalf("sobraram %d bytes na mensagem", r.Len())
	}
	return
}

func TestBuildNewPackageMsg(t *testing.T) {
	info := validInfo()
	op, fields, size, icon := decodeMsg(t, buildNewPackageMsg(info))
	if op != 1 {
		t.Errorf("opcode = %d, esperado 1", op)
	}
	want := []string{info.URL, info.FriendlyName, info.ContentID, info.PkgType}
	for i := range want {
		if fields[i] != want[i] {
			t.Errorf("campo %d = %q, esperado %q", i, fields[i], want[i])
		}
	}
	if size != 1234 {
		t.Errorf("size = %d", size)
	}
	if string(icon) != "png" {
		t.Errorf("icone = %q", icon)
	}
}

func TestBuildNewPackageMsgSemIconeETamanhoGrande(t *testing.T) {
	info := validInfo()
	info.IconData = nil
	info.PackageSize = 5<<30 + 7 // 5 GiB + 7: vai truncado para 32 bits, como no DPI
	_, _, size, icon := decodeMsg(t, buildNewPackageMsg(info))
	if len(icon) != 0 {
		t.Errorf("sem icone deveria mandar tamanho 0")
	}
	if size != uint32(info.PackageSize) {
		t.Errorf("size = %d, esperado %d (truncado)", size, uint32(info.PackageSize))
	}
}

func TestIndexBytes(t *testing.T) {
	cases := []struct {
		h, n string
		want int
	}{
		{"abcdef", "cd", 2},
		{"abcdef", "ab", 0},
		{"abcdef", "ef", 4},
		{"abcdef", "xy", -1},
		{"ab", "abc", -1},
		{"abc", "", -1},
		{"aab", "ab", 1},
	}
	for _, c := range cases {
		if got := indexBytes([]byte(c.h), []byte(c.n)); got != c.want {
			t.Errorf("indexBytes(%q, %q) = %d, esperado %d", c.h, c.n, got, c.want)
		}
	}
}

func TestInstallValidacao(t *testing.T) {
	cases := []struct {
		name string
		mod  func(c *Config)
		want string
	}{
		{"sem PS4IP", func(c *Config) { c.PS4IP = "" }, "PS4IP vazio"},
		{"sem PCIP", func(c *Config) { c.PCIP = "" }, "PCIP vazio"},
		{"sem URL", func(c *Config) { c.Info.URL = "" }, "URL do PKG vazia"},
		{"sem ContentID", func(c *Config) { c.Info.ContentID = "" }, "ContentID vazio"},
		{"sem PkgType", func(c *Config) { c.Info.PkgType = "" }, "PkgType vazio"},
		{"tamanho zero", func(c *Config) { c.Info.PackageSize = 0 }, "PackageSize"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := Config{PS4IP: "127.0.0.1", PCIP: "127.0.0.1", Info: validInfo()}
			tc.mod(&c)
			if err := Install(c); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("erro = %v, esperado contendo %q", err, tc.want)
			}
		})
	}
}

// fakeBinLoader imita o BinLoader + payload: recebe o payload, le o IP e a
// porta gravados na marca e, se connectBack, conecta de volta e entrega o
// que receber em got.
type fakeBinLoader struct {
	port int
	got  chan []byte
	errc chan error
}

func startFakeBinLoader(t *testing.T, connectBack bool) *fakeBinLoader {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeBinLoader{
		port: ln.Addr().(*net.TCPAddr).Port,
		got:  make(chan []byte, 1),
		errc: make(chan error, 1),
	}
	off := indexBytes(payloadBin, patchMarker)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			f.errc <- err
			return
		}
		payload, err := io.ReadAll(conn) // o installer fecha depois de enviar
		conn.Close()
		if err != nil {
			f.errc <- err
			return
		}
		if len(payload) != len(payloadBin) {
			f.errc <- io.ErrUnexpectedEOF
			return
		}
		if !connectBack {
			f.got <- nil
			return
		}
		ip := net.IP(payload[off : off+4])
		port := binary.BigEndian.Uint16(payload[off+4 : off+6])
		back, err := net.Dial("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(int(port))))
		if err != nil {
			f.errc <- err
			return
		}
		msg, err := io.ReadAll(back) // o installer fecha depois de enviar
		back.Close()
		if err != nil {
			f.errc <- err
			return
		}
		f.got <- msg
	}()
	return f
}

func TestInstallFluxoCompleto(t *testing.T) {
	bl := startFakeBinLoader(t, true)
	var logs []string
	c := Config{
		PS4IP:         "127.0.0.1",
		PCIP:          "127.0.0.1",
		Info:          validInfo(),
		BinLoaderPort: bl.port,
		AcceptTimeout: 5 * time.Second,
		Log:           func(s string) { logs = append(logs, s) },
	}
	if err := Install(c); err != nil {
		t.Fatalf("Install: %v\nlog: %v", err, logs)
	}
	select {
	case msg := <-bl.got:
		if !bytes.Equal(msg, buildNewPackageMsg(c.Info)) {
			t.Errorf("mensagem recebida pelo 'PS4' difere da esperada")
		}
	case err := <-bl.errc:
		t.Fatalf("BinLoader falso: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("BinLoader falso nao recebeu a mensagem")
	}
	if len(logs) < 4 {
		t.Errorf("esperava log de cada etapa; veio %v", logs)
	}
}

func TestInstallPS4NaoConectaDeVolta(t *testing.T) {
	bl := startFakeBinLoader(t, false)
	c := Config{
		PS4IP:         "127.0.0.1",
		PCIP:          "127.0.0.1",
		Info:          validInfo(),
		BinLoaderPort: bl.port,
		AcceptTimeout: 200 * time.Millisecond,
	}
	start := time.Now()
	err := Install(c)
	if err == nil || !strings.Contains(err.Error(), "nao conectou de volta") {
		t.Fatalf("erro = %v, esperado 'nao conectou de volta'", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("AcceptTimeout nao foi respeitado (%v)", time.Since(start))
	}
}

func TestInstallSemBinLoader(t *testing.T) {
	// Porta que acabou de ser liberada: nada escuta nela.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	c := Config{
		PS4IP:         "127.0.0.1",
		PCIP:          "127.0.0.1",
		Info:          validInfo(),
		BinLoaderPort: port,
		DialTimeout:   500 * time.Millisecond,
	}
	err = Install(c)
	if err == nil || !strings.Contains(err.Error(), "nenhuma porta do BinLoader") {
		t.Errorf("erro = %v, esperado 'nenhuma porta do BinLoader'", err)
	}
}

func TestInstallListenerCaiPara0000(t *testing.T) {
	// 192.0.2.1 (TEST-NET) nao e um IP desta maquina: o Listen nele falha e o
	// installer deve cair para 0.0.0.0. Sem BinLoader, termina no envio.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	var logs []string
	c := Config{
		PS4IP:         "127.0.0.1",
		PCIP:          "192.0.2.1",
		Info:          validInfo(),
		BinLoaderPort: port,
		DialTimeout:   500 * time.Millisecond,
		Log:           func(s string) { logs = append(logs, s) },
	}
	_ = Install(c)
	if len(logs) == 0 || !(strings.Contains(logs[0], "0.0.0.0") || strings.Contains(logs[0], "[::]")) {
		t.Errorf("esperava listener em 0.0.0.0; log: %v", logs)
	}
}

func TestInstallPCIPNaoIPv4(t *testing.T) {
	c := Config{PS4IP: "127.0.0.1", PCIP: "localhost", Info: validInfo()}
	if err := Install(c); err == nil || !strings.Contains(err.Error(), "IP invalido") {
		t.Errorf("erro = %v, esperado 'IP invalido'", err)
	}
}

func TestConfigLogNil(t *testing.T) {
	var c Config
	c.log("nao deve entrar em panico")
}
