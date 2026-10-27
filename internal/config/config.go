// Package config guarda a configuracao do servidor (pasta dos jogos, IP do
// PS4, porta do Remote PKG Installer) num config.json e a entrega com
// seguranca entre goroutines.
package config

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
)

// DefaultRPIPort e a porta do Remote PKG Installer do port OOSDK (o
// original do flatz usa 12800).
const DefaultRPIPort = 12801

type Config struct {
	Root    string `json:"root"`
	PS4IP   string `json:"ps4_ip"`
	RPIPort int    `json:"rpi_port"`
}

// Normalize apara espacos e corrige a porta fora da faixa.
func (c Config) Normalize() Config {
	c.Root = strings.TrimSpace(c.Root)
	c.PS4IP = strings.TrimSpace(c.PS4IP)
	if c.RPIPort <= 0 || c.RPIPort > 65535 {
		c.RPIPort = DefaultRPIPort
	}
	return c
}

// Store e a config em memoria mais o arquivo onde ela e salva.
type Store struct {
	mu   sync.RWMutex
	c    Config
	path string
}

// Open carrega o config.json de path. Arquivo ausente ou invalido nao e
// erro: comeca com os padroes (o invalido e avisado no log).
func Open(path string) *Store {
	s := &Store{c: Config{RPIPort: DefaultRPIPort}, path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		log.Printf("config.json invalido, ignorando: %v", err)
		return s
	}
	s.c = c
	return s
}

// Path e o caminho do config.json.
func (s *Store) Path() string { return s.path }

// Get devolve uma copia da config atual.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.c
}

// Save troca a config em memoria e grava o arquivo. Em erro de gravacao a
// config em memoria ja foi trocada (vale ate reiniciar).
func (s *Store) Save(c Config) error {
	s.mu.Lock()
	s.c = c
	s.mu.Unlock()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path, data, 0644); err != nil {
		return fmt.Errorf("gravando %s: %w", s.path, err)
	}
	return nil
}
