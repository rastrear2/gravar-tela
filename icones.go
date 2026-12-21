package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
)

var (
	corParado  = color.NRGBA{0x5f, 0x63, 0x68, 0xff} // cinza
	corGravar  = color.NRGBA{0xe5, 0x39, 0x35, 0xff} // vermelho
	corApagado = color.NRGBA{0xf2, 0xa1, 0x9f, 0xff} // vermelho claro (o pisca)
)

// desenharIcone: um anel com uma bolinha no meio, o símbolo de gravar.
func desenharIcone(lado int, cor color.NRGBA, fundoBranco bool) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, lado, lado))
	c := float64(lado) / 2
	raioFora := c * 0.94
	espessura := c * 0.16
	raioBola := c * 0.5
	for y := 0; y < lado; y++ {
		for x := 0; x < lado; x++ {
			d := math.Hypot(float64(x)+0.5-c, float64(y)+0.5-c)
			if fundoBranco {
				if a := suave(raioFora, d); a > 0 {
					img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, a})
				}
			}
			anel := min(suave(raioFora, d), 255-suave(raioFora-espessura, d))
			bola := suave(raioBola, d)
			if a := max(anel, bola); a > 0 {
				p := cor
				if fundoBranco {
					// mistura sobre o branco
					f := float64(a) / 255
					p = color.NRGBA{
						uint8(float64(cor.R)*f + 255*(1-f)),
						uint8(float64(cor.G)*f + 255*(1-f)),
						uint8(float64(cor.B)*f + 255*(1-f)),
						max(a, suave(raioFora, d)),
					}
				} else {
					p.A = a
				}
				img.SetNRGBA(x, y, p)
			}
		}
	}
	return img
}

func pngDe(img image.Image) []byte {
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// icoDe empacota PNGs num .ico (o Windows Vista em diante aceita PNG dentro).
func icoDe(imgs ...image.Image) []byte {
	var cab, dados bytes.Buffer
	binary.Write(&cab, binary.LittleEndian, [3]uint16{0, 1, uint16(len(imgs))})
	deslocamento := 6 + 16*len(imgs)
	for _, img := range imgs {
		p := pngDe(img)
		lado := img.Bounds().Dx()
		l := uint8(lado)
		if lado >= 256 {
			l = 0
		}
		cab.Write([]byte{l, l, 0, 0})
		binary.Write(&cab, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&cab, binary.LittleEndian, [2]uint32{uint32(len(p)), uint32(deslocamento)})
		deslocamento += len(p)
		dados.Write(p)
	}
	cab.Write(dados.Bytes())
	return cab.Bytes()
}

// iconeDaBandeja: o formato que a bandeja de cada sistema aceita.
func iconeDaBandeja(cor color.NRGBA) []byte {
	if runtime.GOOS == "windows" {
		return icoDe(desenharIcone(16, cor, false), desenharIcone(32, cor, false), desenharIcone(48, cor, false))
	}
	return pngDe(desenharIcone(36, cor, false))
}

// gerarIcones escreve os ícones do app e do instalador (usado pelos scripts
// de empacotamento: `gravar-tela -gerar-icones <pasta>`).
func gerarIcones(pasta string) error {
	os.MkdirAll(filepath.Join(pasta, "icone.iconset"), 0o755)
	for _, t := range []struct {
		nome string
		lado int
	}{
		{"icon_16x16.png", 16}, {"icon_16x16@2x.png", 32}, {"icon_32x32.png", 32}, {"icon_32x32@2x.png", 64},
		{"icon_128x128.png", 128}, {"icon_128x128@2x.png", 256}, {"icon_256x256.png", 256},
		{"icon_256x256@2x.png", 512}, {"icon_512x512.png", 512}, {"icon_512x512@2x.png", 1024},
	} {
		if err := os.WriteFile(filepath.Join(pasta, "icone.iconset", t.nome), pngDe(desenharIcone(t.lado, corGravar, true)), 0o644); err != nil {
			return err
		}
	}
	ico := icoDe(desenharIcone(16, corGravar, true), desenharIcone(32, corGravar, true), desenharIcone(48, corGravar, true), desenharIcone(256, corGravar, true))
	return os.WriteFile(filepath.Join(pasta, "gravar-tela.ico"), ico, 0o644)
}
