package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Com PROVA_DA_CONTAGEM=<pasta>, grava os quadros em PNG para olhar.
func TestDesenhoDaContagem(t *testing.T) {
	pasta := os.Getenv("PROVA_DA_CONTAGEM")
	for _, c := range []struct {
		nome string
		t    float64
	}{{"3-inicio", 0.05}, {"3-meio", 0.5}, {"2", 1.6}, {"1-fim", 2.9}, {"gravando", 3.4}} {
		q, _, fim := instanteDaContagem(c.t, 3)
		if fim {
			t.Fatalf("%s: acabou cedo", c.nome)
		}
		img := desenharContagem(640, 2, q)
		if img.NRGBAAt(320, 4).A == 0 {
			t.Fatalf("%s: o painel não foi desenhado", c.nome)
		}
		if pasta != "" {
			salvarPNG(t, filepath.Join(pasta, "contagem-"+c.nome+".png"), img)
		}
	}
	if _, _, fim := instanteDaContagem(3.7, 3); !fim {
		t.Fatal("a contagem não termina")
	}
}

func salvarPNG(t *testing.T, caminho string, img image.Image) {
	f, err := os.Create(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func TestAvisoDaSelecao(t *testing.T) {
	img := desenharAviso(1.5)
	if img.Rect.Dx() != 1020 || img.Rect.Dy() != 165 {
		t.Fatalf("tamanho %v", img.Rect)
	}
	if pasta := os.Getenv("PROVA_DA_CONTAGEM"); pasta != "" {
		f, _ := os.Create(filepath.Join(pasta, "aviso-selecao.png"))
		png.Encode(f, img)
		f.Close()
	}
}
