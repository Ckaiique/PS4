package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenSemArquivo(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "config.json"))
	if got := s.Get(); got != (Config{RPIPort: DefaultRPIPort}) {
		t.Errorf("sem arquivo: %+v", got)
	}
}

func TestOpenJSONInvalido(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte("{quebrado"), 0644)
	if got := Open(p).Get(); got != (Config{RPIPort: DefaultRPIPort}) {
		t.Errorf("json invalido deveria cair nos padroes: %+v", got)
	}
}

func TestSaveEReabre(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	s := Open(p)
	want := Config{Root: `D:\jogos`, PS4IP: "10.0.0.5", RPIPort: 12800}
	if err := s.Save(want); err != nil {
		t.Fatal(err)
	}
	if s.Get() != want {
		t.Errorf("em memoria: %+v", s.Get())
	}
	if got := Open(p).Get(); got != want {
		t.Errorf("relido do arquivo: %+v", got)
	}
	if s.Path() != p {
		t.Errorf("Path = %q", s.Path())
	}
}

func TestSaveFalhaAoGravar(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "nao-existe", "config.json"))
	c := Config{Root: "x", RPIPort: 1}
	if err := s.Save(c); err == nil {
		t.Errorf("pasta inexistente deveria dar erro")
	}
	if s.Get() != c {
		t.Errorf("a config em memoria vale mesmo sem gravar: %+v", s.Get())
	}
}

func TestNormalize(t *testing.T) {
	cases := []struct{ in, want Config }{
		{Config{Root: "  D:\\a ", PS4IP: " 1.2.3.4 ", RPIPort: 12800}, Config{Root: "D:\\a", PS4IP: "1.2.3.4", RPIPort: 12800}},
		{Config{RPIPort: 0}, Config{RPIPort: DefaultRPIPort}},
		{Config{RPIPort: -1}, Config{RPIPort: DefaultRPIPort}},
		{Config{RPIPort: 70000}, Config{RPIPort: DefaultRPIPort}},
		{Config{RPIPort: 65535}, Config{RPIPort: 65535}},
	}
	for _, c := range cases {
		if got := c.in.Normalize(); got != c.want {
			t.Errorf("Normalize(%+v) = %+v, esperado %+v", c.in, got, c.want)
		}
	}
}
