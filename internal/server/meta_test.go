package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultCategory(t *testing.T) {
	cases := map[string]string{
		"jogo.pkg":                "PS4",
		"PS4/x.pkg":               "PS4",
		"jogos/x.pkg":             "PS4",
		"Games/a/b.pkg":           "PS4",
		"emuladores/x.pkg":        "Emuladores",
		"Emulators/x.pkg":         "Emuladores",
		"EMU/x.pkg":               "Emuladores",
		"ferramentas/x.pkg":       "Utilitarios",
		"utilitarios/x.pkg":       "Utilitarios",
		"Tools/x.pkg":             "Utilitarios",
		"apps/x.pkg":              "Utilitarios",
		"_loja/KST.pkg":           "Utilitarios",
		"qualquer coisa/x.pkg":    "PS4",
		"emuladores-velhos/x.pkg": "PS4", // so o nome exato da pasta conta
	}
	for id, want := range cases {
		if got := defaultCategory(id); got != want {
			t.Errorf("defaultCategory(%q) = %q, esperado %q", id, got, want)
		}
	}
}

func str(s string) *string { return &s }

func TestApplyMeta(t *testing.T) {
	meta := map[string]metaEntry{
		"a.pkg":             {Category: str("Emuladores")},
		"b.pkg":             {Description: str("so descricao")},
		"ferramentas/c.pkg": {Category: str(""), Description: str("")},
	}
	cases := []struct {
		id, cat, desc string
	}{
		{"a.pkg", "Emuladores", ""},
		{"b.pkg", "PS4", "so descricao"},
		{"ferramentas/c.pkg", "", ""}, // vazio explicito sobrescreve
		{"ferramentas/d.pkg", "Utilitarios", ""},
	}
	for _, c := range cases {
		e := gameEntry{ID: c.id, Description: "antiga"}
		if c.id != "b.pkg" {
			e.Description = ""
		}
		applyMeta(&e, meta)
		if e.Category != c.cat || e.Description != c.desc {
			t.Errorf("%s: %q/%q, esperado %q/%q", c.id, e.Category, e.Description, c.cat, c.desc)
		}
	}
	e := gameEntry{ID: "x.pkg"}
	applyMeta(&e, nil)
	if e.Category != "PS4" {
		t.Errorf("sem meta.json: categoria %q", e.Category)
	}
}

func TestLoadMeta(t *testing.T) {
	var m metaCache
	root := t.TempDir()
	p := filepath.Join(root, "meta.json")

	if got := m.load(root); got != nil {
		t.Fatalf("sem meta.json deveria ser nil; veio %v", got)
	}

	write := func(content string, mtime time.Time) {
		t.Helper()
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, mtime, mtime)
	}
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	write(`{"a.pkg":{"description":"um"}}`, t0)
	got := m.load(root)
	if got["a.pkg"].Description == nil || *got["a.pkg"].Description != "um" {
		t.Fatalf("nao leu o meta.json: %v", got)
	}

	// Mesmo mtime: usa o que ja leu, mesmo com o arquivo trocado.
	write(`{"a.pkg":{"description":"dois"}}`, t0)
	if d := m.load(root)["a.pkg"].Description; *d != "um" {
		t.Errorf("com o mesmo mtime deveria usar o cache; veio %q", *d)
	}

	// Mtime novo: rele.
	write(`{"a.pkg":{"description":"dois"}}`, t0.Add(time.Minute))
	if d := m.load(root)["a.pkg"].Description; *d != "dois" {
		t.Errorf("com mtime novo deveria reler; veio %q", *d)
	}

	// JSON invalido: vira nil (e nao derruba nada).
	write(`{quebrado`, t0.Add(2*time.Minute))
	if got := m.load(root); got != nil {
		t.Errorf("json invalido deveria dar nil; veio %v", got)
	}

	// Apagado: volta a nil.
	os.Remove(p)
	if got := m.load(root); got != nil {
		t.Errorf("depois de apagar deveria dar nil; veio %v", got)
	}
}

func TestLoadMetaIlegivel(t *testing.T) {
	var m metaCache
	root := t.TempDir()
	// Uma pasta chamada meta.json: o Stat funciona, a leitura falha.
	if err := os.Mkdir(filepath.Join(root, "meta.json"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := m.load(root); got != nil {
		t.Errorf("meta.json ilegivel deveria dar nil; veio %v", got)
	}
}
