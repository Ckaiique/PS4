// Package server e o servidor HTTP do ps4fileserver: a interface web, a API
// que o app KST do PS4 consome, os downloads dos .pkg (com progresso) e a
// instalacao pelo BinLoader do GoldHEN.
//
// Rotas:
//
//	/                interface (web/), e fora da raiz os arquivos da pasta
//	/_ui/            app.css e app.js da interface
//	/_arquivos       listagem da pasta raiz (interface antiga)
//	/_config         pagina de config antiga (GET) e salvar config (POST)
//	/_test           testa o Remote PKG Installer (legado)
//	/_install        instala pelo Remote PKG Installer (legado)
//	/_install_v2     instala pelo BinLoader, resposta em texto
//	/api/games       lista de PKGs                      (app do PS4)
//	/api/icon        icon0.png de um PKG                (app do PS4)
//	/api/cover       capa em RGBA cru, redimensionada   (app do PS4)
//	/api/install     instala pelo BinLoader, em JSON    (app do PS4)
//	/api/status      config e ultimo contato do PS4
//	/api/transfers   downloads em andamento
//	/api/probe       testa a porta do BinLoader
package server

import (
	"io/fs"
	"net/http"
	"sync"
	"time"

	"kst-tools/internal/config"
	"kst-tools/internal/installer"
)

type Server struct {
	cfg      *config.Store
	port     int   // porta deste servidor, para montar as URLs que o PS4 baixa
	hostPort int   // porta do host do exploit (0 = desligado); so informativo
	web      fs.FS // index.html, app.css, app.js

	// Dependencias externas; os testes trocam.
	install      func(installer.Config) error
	now          func() time.Time
	probePorts   []int
	probeTimeout time.Duration

	covers  coverCache
	pkgInfo pkgInfoCache
	meta    metaCache
	xfers   transfers

	seenMu  sync.Mutex
	ps4Seen time.Time // ultima requisicao vinda do IP do PS4
}

func New(cfg *config.Store, port int, web fs.FS) *Server {
	s := &Server{
		cfg:          cfg,
		port:         port,
		web:          web,
		install:      installer.Install,
		now:          time.Now,
		probePorts:   installer.DefaultBinLoaderPorts,
		probeTimeout: 1500 * time.Millisecond,
		covers:       coverCache{max: coverCacheMax},
		pkgInfo:      pkgInfoCache{max: pkgCacheMax},
	}
	s.xfers.now = func() time.Time { return s.now() }
	return s
}

// SetHostPort informa que o host do exploit esta rodando nessa porta, para a
// interface mostrar o endereco.
func (s *Server) SetHostPort(port int) { s.hostPort = port }

// Handler devolve todas as rotas, ja com o registro de contato do PS4.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/_config", s.handleConfig)
	mux.HandleFunc("/_test", s.handleTestRPI)
	mux.HandleFunc("/_install", s.handleInstallRPI)
	mux.HandleFunc("/_install_v2", s.handleInstallV2)
	mux.HandleFunc("/api/games", s.handleAPIGames)
	mux.HandleFunc("/api/icon", s.handleAPIIcon)
	mux.HandleFunc("/api/cover", s.handleAPICover)
	mux.HandleFunc("/api/install", s.handleAPIInstall)
	mux.HandleFunc("/api/status", s.handleAPIStatus)
	mux.HandleFunc("/api/transfers", s.handleAPITransfers)
	mux.HandleFunc("/api/probe", s.handleAPIProbe)
	mux.HandleFunc("/api/scan-ps4", s.handleAPIScanPS4)
	mux.HandleFunc("/api/browse", s.handleAPIBrowse)
	mux.HandleFunc("/api/folder-icon", s.handleAPIFolderIcon)
	mux.Handle("/_ui/", s.handleUIAsset())
	mux.HandleFunc("/_arquivos", s.handleFilesRoot)
	mux.HandleFunc("/", s.handleRoot)
	return s.withSeen(mux)
}
