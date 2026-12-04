//go:build !windows

package main

// Versión para otros sistemas: solo sirve para probar la app fuera de Windows.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"syscall"
)

const platformName = "otro"

func protectSecret(p []byte) ([]byte, string, error) { return p, "ninguno", nil }

func unprotectSecret(d []byte, _ string) ([]byte, error) { return d, nil }

func showMessage(title, text string, _ bool) {
	log.Printf("%s: %s", title, text)
	fmt.Fprintln(os.Stderr, title+": "+text)
}

func workArea() (int, int, int, int, bool) { return 0, 0, 0, 0, false }

func startVoiceTyping() error { return errors.New("El dictado de Windows solo existe en Windows.") }

func findBrowser() string { return os.Getenv("TRADUCTOR_BROWSER") }

func openURL(u string) error {
	log.Println("abrir:", u)
	if p, err := exec.LookPath("xdg-open"); err == nil {
		return exec.Command(p, u).Start()
	}
	return nil
}

func systemWallpaper() string {
	if p := os.Getenv("TRADUCTOR_WALLPAPER"); fileExists(p) {
		return p
	}
	return ""
}

func findOllama() (string, string) {
	if os.Getenv("TRADUCTOR_BUSCAR_OLLAMA") == "0" { // pruebas: como si no estuviera instalado
		return "", ""
	}
	if p, err := exec.LookPath("ollama"); err == nil {
		return "", p
	}
	return "", ""
}

func ollamaStarters() (app, serve func() error) {
	_, cli := findOllama()
	if cli == "" {
		return nil, nil
	}
	return nil, func() error {
		cmd := exec.Command(cli, "serve")
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
}

// freeSpace: bytes libres para este usuario en el disco de esa carpeta.
func freeSpace(dir string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

const canInstallOllama = false

func downloadedOllamaSetup() string                { return "" }
func verifyOllamaSetup(string) error               { return errors.New("solo en Windows") }
func runOllamaSetup(context.Context, string) error { return errors.New("solo en Windows") }
