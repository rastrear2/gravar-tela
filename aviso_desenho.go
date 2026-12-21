package main

import (
	"image"
	"math"
)

// desenharAviso: o "arraste para escolher" num retângulo escuro arredondado.
func desenharAviso(escala float64) *image.NRGBA {
	carregarFontes()
	w, h := int(math.Round(680*escala)), int(math.Round(110*escala))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	raio := 18 * escala
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			d := distanciaAoRetanguloRedondo(float64(x)+0.5, float64(y)+0.5, float64(w), float64(h), raio)
			if a := limitar(0.5 - d); a > 0 {
				pintar(img, x, y, [4]float64{20, 20, 26, 0.78 * a})
			}
		}
	}
	escreverNoMeio(img, fonteForte, 24*escala, "Clique numa janela ou arraste para escolher a área", float64(w)/2, float64(h)*0.38, [4]float64{255, 255, 255, 1})
	escreverNoMeio(img, fonteMeia, 16*escala, "Esc ou o botão direito cancelam", float64(w)/2, float64(h)*0.72, [4]float64{255, 255, 255, 0.75})
	return img
}

// colarAviso põe o aviso por cima do fundo escuro, já no formato do Windows
// (azul, verde, vermelho, alfa, com a cor multiplicada pelo alfa).
func colarAviso(pixels []byte, stride, vw, vh int, img *image.NRGBA, ax, ay int) {
	b := img.Rect
	for y := 0; y < b.Dy(); y++ {
		ty := ay + y
		if ty < 0 || ty >= vh {
			continue
		}
		for x := 0; x < b.Dx(); x++ {
			tx := ax + x
			if tx < 0 || tx >= vw {
				continue
			}
			i := img.PixOffset(x, y)
			a := float64(img.Pix[i+3]) / 255
			if a == 0 {
				continue
			}
			j := ty*stride + tx*4
			// "por cima" do escuro: cor do aviso + fundo × (1 − alfa)
			fundoA := float64(pixels[j+3]) / 255
			outA := a + fundoA*(1-a)
			pixels[j] = byte(float64(img.Pix[i+2]) * a)
			pixels[j+1] = byte(float64(img.Pix[i+1]) * a)
			pixels[j+2] = byte(float64(img.Pix[i]) * a)
			pixels[j+3] = byte(math.Round(outA * 255))
		}
	}
}
