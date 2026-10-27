// Acompanha os downloads de .pkg que o PS4 faz deste servidor, para a
// interface mostrar progresso, velocidade e tempo restante. O PS4 baixa em
// partes (requisicoes com Range, as vezes em paralelo), entao os bytes de
// todas as requisicoes do mesmo cliente para o mesmo PKG somam num registro.
package main

import (
	"net"
	"net/http"
	"net/url"
	"sort"
	"sync"
	"time"

	"ps4fileserver/installer"
)

const (
	xferIdle = 15 * time.Second // sem bytes por esse tempo: "parado"
	xferKeep = 30 * time.Minute // some da lista depois disso sem atividade
)

// now e o relogio; os testes trocam por um controlado.
var now = time.Now

type transfer struct {
	ID      string    `json:"id"` // caminho relativo do PKG
	Name    string    `json:"name"`
	IconURL string    `json:"icon_url"`
	Client  string    `json:"client"`
	Size    int64     `json:"size"`
	Sent    int64     `json:"sent"`  // bytes enviados (soma das requisicoes, limitada a Size)
	Speed   float64   `json:"speed"` // bytes/s na ultima janela de ~1 s
	Started time.Time `json:"started"`
	Updated time.Time `json:"updated"`
	Done    bool      `json:"done"`
	Active  bool      `json:"active"` // calculado na listagem

	winStart time.Time
	winSent  int64
}

var (
	xferMu sync.Mutex
	xfers  = map[string]*transfer{}
)

// trackTransfer devolve o registro do download de id por client, criando
// um novo se nao houver ou se o anterior ja terminou.
func trackTransfer(id, local, client string, size int64) *transfer {
	key := client + "|" + id
	xferMu.Lock()
	t := xfers[key]
	if t != nil && !t.Done {
		xferMu.Unlock()
		return t
	}
	xferMu.Unlock()

	// Le o nome fora do lock: abre o arquivo.
	name, icon := id, ""
	if info, err := installer.ReadPkgInfo(local); err == nil {
		name = info.FriendlyName
		if len(info.IconData) > 0 {
			icon = "/api/icon?path=" + url.QueryEscape(id)
		}
	}

	xferMu.Lock()
	defer xferMu.Unlock()
	if t := xfers[key]; t != nil && !t.Done {
		return t // outra requisicao criou enquanto liamos
	}
	ts := now()
	t = &transfer{ID: id, Name: name, IconURL: icon, Client: client, Size: size,
		Started: ts, Updated: ts, winStart: ts}
	xfers[key] = t
	return t
}

func (t *transfer) add(n int) {
	xferMu.Lock()
	defer xferMu.Unlock()
	ts := now()
	t.Sent += int64(n)
	if t.Sent >= t.Size {
		t.Sent = t.Size
		t.Done = true
	}
	t.Updated = ts
	if el := ts.Sub(t.winStart); el >= time.Second {
		t.Speed = float64(t.Sent-t.winSent) / el.Seconds()
		t.winStart, t.winSent = ts, t.Sent
	}
}

// listTransfers devolve copias dos registros recentes, mais novos primeiro,
// e descarta os antigos.
func listTransfers() []transfer {
	xferMu.Lock()
	defer xferMu.Unlock()
	ts := now()
	out := make([]transfer, 0, len(xfers))
	for k, t := range xfers {
		idle := ts.Sub(t.Updated)
		if idle > xferKeep {
			delete(xfers, k)
			continue
		}
		c := *t
		c.Active = !c.Done && idle < xferIdle
		if !c.Active {
			c.Speed = 0
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	return out
}

// countingWriter conta os bytes do corpo enviados ao cliente.
type countingWriter struct {
	http.ResponseWriter
	t *transfer
}

func (c countingWriter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	if n > 0 {
		c.t.add(n)
	}
	return n, err
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func handleAPITransfers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, listTransfers())
}
