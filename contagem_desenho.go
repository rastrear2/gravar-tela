package main

// O desenho da contagem 3, 2, 1 feito em Go puro, quadro a quadro: o painel
// escuro de cantos redondos, o anel vermelho que se esvazia, o número e, no
// fim, "● Gravando". O Windows e o Linux usam este desenho; o Mac tem a
// versão do AppKit (contagem/contagem.swift), com o vidro de verdade.

import (
	"image"
	"image/color"
	"math"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// quadroDaContagem é o estado de um instante da animação.
type quadroDaContagem struct {
	Numero    int     // o número na tela; 0 = "Gravando"
	Progresso float64 // quanto do anel ainda está aceso (1 → 0)
	Escala    float64 // o pulo do número (1,35 → 1)
	Opacidade float64 // o número aparecendo (0 → 1)
}

// instanteDaContagem: o quadro no tempo t de uma contagem de n segundos e o
// quanto a janela inteira está visível. fim = true quando acabou.
func instanteDaContagem(t float64, n int) (q quadroDaContagem, visivel float64, fim bool) {
	const pulo, aparecer, gravando, sumir = 0.35, 0.25, 0.45, 0.2
	visivel = math.Min(1, t/0.15)
	if t < float64(n) {
		k := math.Floor(t)
		u := t - k
		q.Numero = n - int(k)
		q.Progresso = 1 - u
		q.Escala = 1.35 - 0.35*saidaSuave(math.Min(1, u/pulo))
		q.Opacidade = math.Min(1, u/aparecer)
		return q, visivel, false
	}
	u := t - float64(n)
	q.Escala = 1.35 - 0.35*saidaSuave(math.Min(1, u/pulo))
	q.Opacidade = math.Min(1, u/aparecer)
	if u > gravando {
		visivel = math.Max(0, 1-(u-gravando)/sumir)
	}
	return q, visivel, u >= gravando+sumir
}

func saidaSuave(x float64) float64 { return 1 - (1-x)*(1-x) }

var (
	fontesUma             sync.Once
	fonteForte, fonteMeia *opentype.Font
)

func carregarFontes() {
	fontesUma.Do(func() {
		fonteForte, _ = opentype.Parse(gobold.TTF)
		fonteMeia, _ = opentype.Parse(gomedium.TTF)
	})
}

// desenharContagem: o painel de lado×lado pixels; s é a escala da tela (1 =
// 96 dpi). O painel tem 320 pontos de lado.
func desenharContagem(lado int, s float64, q quadroDaContagem) *image.NRGBA {
	carregarFontes()
	img := image.NewNRGBA(image.Rect(0, 0, lado, lado))
	L := float64(lado)
	raioCanto := 64 * s

	// O painel: escuro, quase opaco, um brilho leve em cima e um fio claro na borda.
	for y := 0; y < lado; y++ {
		for x := 0; x < lado; x++ {
			d := distanciaAoRetanguloRedondo(float64(x)+0.5, float64(y)+0.5, L, L, raioCanto)
			dentro := limitar(0.5 - d)
			if dentro <= 0 {
				continue
			}
			claro := 0.05 * (1 - float64(y)/L)
			r := 26 + 255*claro
			cor := [4]float64{r, r, r + 4, 0.88}
			if borda := limitar(1.2*s - math.Abs(d+0.6*s)); borda > 0 {
				cor = misturar(cor, [4]float64{255, 255, 255, 0.16}, borda)
			}
			cor[3] *= dentro
			pintar(img, x, y, cor)
		}
	}

	cx, cy := L/2, L/2-14*s
	if q.Numero > 0 {
		raio, largura := 104*s, 10*s
		fim := q.Progresso * 2 * math.Pi
		inicioX, inicioY := cx, cy-raio
		fimX, fimY := cx+raio*math.Sin(fim), cy-raio*math.Cos(fim)
		for y := int(cy - raio - largura); y <= int(cy+raio+largura); y++ {
			for x := int(cx - raio - largura); x <= int(cx+raio+largura); x++ {
				px, py := float64(x)+0.5, float64(y)+0.5
				dx, dy := px-cx, py-cy
				d := math.Hypot(dx, dy)
				naTrilha := limitar(largura/2 - math.Abs(d-raio) + 0.5)
				if naTrilha > 0 {
					somar(img, x, y, [4]float64{255, 255, 255, 0.14 * naTrilha})
				}
				// O arco aceso vai do topo, no sentido do relógio, até `fim`,
				// com as pontas redondas.
				angulo := math.Atan2(dx, -dy)
				if angulo < 0 {
					angulo += 2 * math.Pi
				}
				dist := math.Abs(d - raio)
				if angulo > fim {
					dist = math.Min(math.Hypot(px-inicioX, py-inicioY), math.Hypot(px-fimX, py-fimY))
				}
				if q.Progresso <= 0 {
					continue
				}
				if aceso := limitar(largura/2 - dist + 0.5); aceso > 0 {
					somar(img, x, y, [4]float64{255, 69, 58, aceso})
				}
			}
		}
		escreverNoMeio(img, fonteForte, 120*s*q.Escala, string(rune('0'+q.Numero%10)), cx, cy, [4]float64{255, 255, 255, q.Opacidade})
		escreverNoMeio(img, fonteMeia, 16*s, "A gravação começa em", cx, L-33*s, [4]float64{255, 255, 255, 0.75})
		return img
	}

	// "● Gravando": a bola vermelha com um halo, e o texto embaixo.
	bx, by := cx, L/2-40*s
	raioBola := 34 * s * q.Escala
	for y := int(by - 3*raioBola); y <= int(by+3*raioBola); y++ {
		for x := int(bx - 3*raioBola); x <= int(bx+3*raioBola); x++ {
			if x < 0 || y < 0 || x >= lado || y >= lado {
				continue
			}
			d := math.Hypot(float64(x)+0.5-bx, float64(y)+0.5-by)
			if halo := math.Exp(-math.Pow(math.Max(0, d-raioBola)/(14*s), 2)) * 0.7; halo > 0.01 && d > raioBola-1 {
				somar(img, x, y, [4]float64{255, 40, 30, halo * q.Opacidade})
			}
			if bola := limitar(raioBola - d + 0.5); bola > 0 {
				somar(img, x, y, [4]float64{255, 59, 48, bola * q.Opacidade})
			}
		}
	}
	escreverNoMeio(img, fonteForte, 30*s, "Gravando", cx, L/2+42*s, [4]float64{255, 255, 255, q.Opacidade})
	return img
}

// distanciaAoRetanguloRedondo: negativa dentro, positiva fora.
func distanciaAoRetanguloRedondo(x, y, w, h, r float64) float64 {
	qx := math.Abs(x-w/2) - (w/2 - r)
	qy := math.Abs(y-h/2) - (h/2 - r)
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

func limitar(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func misturar(a, b [4]float64, t float64) [4]float64 {
	t *= b[3]
	return [4]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t, a[3] + (1-a[3])*t}
}

func pintar(img *image.NRGBA, x, y int, c [4]float64) {
	img.SetNRGBA(x, y, color.NRGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), uint8(255 * c[3])})
}

// somar põe a cor c (com a opacidade c[3]) por cima do que já está lá.
func somar(img *image.NRGBA, x, y int, c [4]float64) {
	if !(image.Point{x, y}.In(img.Rect)) || c[3] <= 0 {
		return
	}
	f := img.NRGBAAt(x, y)
	fa := float64(f.A) / 255
	a := c[3] + fa*(1-c[3])
	if a <= 0 {
		return
	}
	mix := func(cc float64, fc uint8) uint8 {
		return uint8((cc*c[3] + float64(fc)*fa*(1-c[3])) / a)
	}
	img.SetNRGBA(x, y, color.NRGBA{mix(c[0], f.R), mix(c[1], f.G), mix(c[2], f.B), uint8(255 * a)})
}

// escreverNoMeio: o texto centrado em (cx, cy), pelo meio da altura das letras.
func escreverNoMeio(img *image.NRGBA, f *opentype.Font, tamanho float64, texto string, cx, cy float64, cor [4]float64) {
	if f == nil || cor[3] <= 0 || tamanho < 1 {
		return
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: tamanho, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return
	}
	defer face.Close()
	caixa, _ := font.BoundString(face, texto)
	largura := (caixa.Max.X - caixa.Min.X).Ceil()
	altura := (caixa.Max.Y - caixa.Min.Y).Ceil()
	if largura <= 0 || altura <= 0 {
		return
	}
	mascara := image.NewAlpha(image.Rect(0, 0, largura+2, altura+2))
	d := font.Drawer{Dst: mascara, Src: image.Opaque, Face: face,
		Dot: fixed.Point26_6{X: -caixa.Min.X + fixed.I(1), Y: -caixa.Min.Y + fixed.I(1)}}
	d.DrawString(texto)
	x0 := int(math.Round(cx - float64(largura+2)/2))
	y0 := int(math.Round(cy - float64(altura+2)/2))
	for y := 0; y < altura+2; y++ {
		for x := 0; x < largura+2; x++ {
			if a := mascara.AlphaAt(x, y).A; a > 0 {
				somar(img, x0+x, y0+y, [4]float64{cor[0], cor[1], cor[2], cor[3] * float64(a) / 255})
			}
		}
	}
}
