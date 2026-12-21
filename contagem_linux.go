package main

// A contagem 3, 2, 1 no Linux (X11): o mesmo desenho do Windows
// (contagem_desenho.go), numa janela por cima de tudo que deixa o mouse
// passar. Com compositor, duas janelas de 32 bits, uma que escurece o
// monitor de leve e o painel com transparência por pixel. Sem compositor não
// há transparência: o painel é pintado sobre uma foto do pedaço da tela que
// ele cobre, e o monitor não escurece.

import (
	"fmt"
	"math"
	"os"
	"time"
)

const escurecer = 0.32 // quanto a tela escurece atrás do painel

// mostrarContagem mostra o 3, 2, 1 e só volta quando as janelas sumiram.
// Com a área, o painel fica no meio dela. No Wayland, a janela vai pelo
// XWayland (o Mutter e o KWin a põem por cima de tudo); sem ele, a contagem
// fica no ícone e numa notificação.
func mostrarContagem(segundos, tela int, area *Area) {
	if capturaPeloPortal() && os.Getenv("DISPLAY") == "" {
		contarSemJanela(segundos)
		return
	}
	s, err := abrirX()
	if err != nil {
		registrar(fmt.Sprintf("contagem: sem o X (%v)", err))
		if capturaPeloPortal() {
			contarSemJanela(segundos)
		}
		return
	}
	defer s.fechar()
	if !s.raizEm32Bits() {
		registrar("contagem: a tela não é de 24 bits; grava sem a contagem")
		return
	}
	W, H := int(s.tela.WidthInPixels), int(s.tela.HeightInPixels)
	m := Monitor{Largura: W, Altura: H}
	if ms := listarMonitores(); tela < len(ms) {
		m = ms[tela]
	}
	escala := s.escala()
	lado := int(math.Round(320 * escala))
	cx, cy := float64(m.Esquerda)+float64(m.Largura)/2, float64(m.Topo)+float64(m.Altura)/2
	if area != nil {
		cx = float64(m.Esquerda) + (area.X+area.L/2)*float64(m.Largura)
		cy = float64(m.Topo) + (area.Y+area.A/2)*float64(m.Altura)
	}
	px := min(max(0, int(math.Round(cx))-lado/2), max(0, W-lado))
	py := min(max(0, int(math.Round(cy))-lado/2), max(0, H-lado))
	inteiro := caixa{0, 0, lado, lado}
	buf := make([]byte, lado*lado*4)

	_, temARGB := s.visualARGB()
	if s.temCompositor() && temARGB {
		sombra, err := s.criarJanela(m.Esquerda, m.Topo, m.Largura, m.Altura, true, 0, 0, false)
		if err != nil {
			registrar(fmt.Sprintf("contagem: %v", err))
			return
		}
		defer sombra.destruir()
		painel, err := s.criarJanela(px, py, lado, lado, true, 0, 0, true)
		if err != nil {
			registrar(fmt.Sprintf("contagem: %v", err))
			return
		}
		defer painel.destruir()
		sombra.deixarOMousePassar()
		painel.deixarOMousePassar()
		sombra.pintar(0)
		quadro := func(q quadroDaContagem, visivel float64) {
			img := desenharContagem(lado, escala, q)
			// O X quer azul, verde, vermelho, alfa, com a cor multiplicada
			// pelo alfa (é o que o compositor espera).
			for i := 0; i < len(buf); i += 4 {
				a := uint32(float64(img.Pix[i+3]) * visivel)
				buf[i], buf[i+1], buf[i+2], buf[i+3] = byte(uint32(img.Pix[i+2])*a/255), byte(uint32(img.Pix[i+1])*a/255), byte(uint32(img.Pix[i])*a/255), byte(a)
			}
			painel.desenhar(buf, lado*4, inteiro)
			sombra.pintar(uint32(math.Round(255*escurecer*visivel)) << 24)
		}
		animar(s, segundos, quadro, func() { sombra.mostrar(); painel.mostrar() })
		return
	}

	// Sem compositor: a foto do que está atrás do painel, e o painel por cima.
	fundo, err := s.capturar(caixa{px, py, px + lado, py + lado})
	if err != nil {
		registrar(fmt.Sprintf("contagem: não consegui ler a tela (%v)", err))
		return
	}
	painel, err := s.criarJanela(px, py, lado, lado, false, 0, 0, true)
	if err != nil {
		registrar(fmt.Sprintf("contagem: %v", err))
		return
	}
	defer painel.destruir()
	painel.deixarOMousePassar()
	quadro := func(q quadroDaContagem, visivel float64) {
		img := desenharContagem(lado, escala, q)
		for i := 0; i < len(buf); i += 4 {
			a := float64(img.Pix[i+3]) / 255 * visivel
			for k, c := range [3]int{2, 1, 0} { // azul, verde, vermelho
				buf[i+k] = byte(float64(img.Pix[i+c])*a + float64(fundo[i+k])*(1-a))
			}
			buf[i+3] = 255
		}
		painel.desenhar(buf, lado*4, inteiro)
	}
	animar(s, segundos, quadro, painel.mostrar)
}

// animar desenha os quadros da contagem até ela acabar. O primeiro quadro é
// desenhado antes de as janelas aparecerem, para não piscar o vazio.
func animar(s *sessaoX, segundos int, quadro func(quadroDaContagem, float64), mostrar func()) {
	inicio := time.Now()
	mostrou := false
	for {
		q, visivel, fim := instanteDaContagem(time.Since(inicio).Seconds(), segundos)
		if fim {
			break
		}
		quadro(q, visivel)
		if !mostrou {
			mostrar()
			mostrou = true
		}
		s.X.Sync()
		s.descartarEventos("contagem")
		time.Sleep(15 * time.Millisecond)
	}
}

// contarSemJanela: o 3, 2, 1 sem janela. A notificação é passageira (não
// fica na lista do sistema) e sai no começo, para já ter sumido quando a
// gravação começar.
func contarSemJanela(segundos int) {
	avisarDePassagem("Gravar Tela", fmt.Sprintf("A gravação começa em %d s", segundos), segundos)
	for n := segundos; n > 0; n-- {
		if contando != nil {
			contando(n)
		}
		time.Sleep(time.Second)
	}
}
