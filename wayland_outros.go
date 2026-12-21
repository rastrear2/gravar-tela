//go:build !linux

package main

import "errors"

// Fora do Linux não há Wayland: a tela vem da captura de cada sistema.

func capturaPeloPortal() bool { return false }

func escolherPeloPortal() (string, error) {
	return "", errors.New("só no Linux com Wayland")
}

func tituloDaEscolhaGuardada() string { return tituloDoPortal(nil) }

func descreverCaptura() string { return "" }
