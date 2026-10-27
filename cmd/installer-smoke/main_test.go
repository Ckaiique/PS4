package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ps4fileserver/internal/installer"
)

func fake(t *testing.T, err error) *installer.Config {
	t.Helper()
	got := new(installer.Config)
	old := install
	install = func(c installer.Config) error {
		*got = c
		c.Log("passo")
		return err
	}
	t.Cleanup(func() { install = old })
	return got
}

func TestRunFaltamArgumentos(t *testing.T) {
	fake(t, nil)
	var out bytes.Buffer
	err := run([]string{"-ps4", "1.2.3.4"}, &out)
	if err == nil || !strings.Contains(err.Error(), "faltam") {
		t.Errorf("erro = %v", err)
	}
	if !strings.Contains(out.String(), "-url") {
		t.Errorf("deveria mostrar o uso:\n%s", out.String())
	}
}

func TestRunFlagInvalida(t *testing.T) {
	fake(t, nil)
	if err := run([]string{"-nao-existe"}, &bytes.Buffer{}); err == nil {
		t.Errorf("flag desconhecida deveria dar erro")
	}
}

func TestRunComSize(t *testing.T) {
	got := fake(t, nil)
	var out bytes.Buffer
	err := run([]string{"-ps4", "1.2.3.4", "-pc", "5.6.7.8", "-url", "http://5.6.7.8:8080/a.pkg",
		"-size", "99", "-name", "Nome", "-cid", "CID", "-type", "PS4AC", "-binloader", "9021"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	want := installer.Config{PS4IP: "1.2.3.4", PCIP: "5.6.7.8", BinLoaderPort: 9021,
		Info: installer.PkgInfo{URL: "http://5.6.7.8:8080/a.pkg", FriendlyName: "Nome",
			ContentID: "CID", PkgType: "PS4AC", PackageSize: 99}}
	got.Log = nil
	if got.PS4IP != want.PS4IP || got.PCIP != want.PCIP || got.BinLoaderPort != want.BinLoaderPort ||
		got.Info.URL != want.Info.URL || got.Info.FriendlyName != want.Info.FriendlyName ||
		got.Info.ContentID != want.Info.ContentID || got.Info.PkgType != want.Info.PkgType ||
		got.Info.PackageSize != want.Info.PackageSize {
		t.Errorf("config = %+v, esperado %+v", *got, want)
	}
	if !strings.Contains(out.String(), "[installer] passo") || !strings.Contains(out.String(), "ok") {
		t.Errorf("saida:\n%s", out.String())
	}
}

func TestRunMedeTamanhoPeloArquivo(t *testing.T) {
	got := fake(t, nil)
	p := filepath.Join(t.TempDir(), "x.pkg")
	os.WriteFile(p, make([]byte, 1234), 0644)
	var out bytes.Buffer
	err := run([]string{"-ps4", "1.2.3.4", "-pc", "5.6.7.8", "-url", "u", "-size", "1", "-file", p}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if got.Info.PackageSize != 1234 {
		t.Errorf("tamanho = %d, esperado 1234 (o -file vence o -size)", got.Info.PackageSize)
	}
	if !strings.Contains(out.String(), "1234 bytes") {
		t.Errorf("saida:\n%s", out.String())
	}
}

func TestRunArquivoInvalido(t *testing.T) {
	fake(t, nil)
	dir := t.TempDir()
	if err := run([]string{"-file", filepath.Join(dir, "nao.pkg")}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "nao conseguiu abrir") {
		t.Errorf("arquivo inexistente: %v", err)
	}
	if err := run([]string{"-file", dir}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "nao e arquivo regular") {
		t.Errorf("pasta no -file: %v", err)
	}
}

func TestRunInstallFalha(t *testing.T) {
	fake(t, errors.New("sem BinLoader"))
	err := run([]string{"-ps4", "1", "-pc", "2", "-url", "u", "-size", "1"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "sem BinLoader") {
		t.Errorf("erro = %v", err)
	}
}
