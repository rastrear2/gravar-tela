package main

// A seleção de área no Linux (X11): uma janela por cima da tela inteira com
// a foto dela escurecida (assim funciona com ou sem compositor). Sob o mouse,
// a janela aberta fica destacada em azul e um clique a escolhe; arrastar
// escolhe um retângulo livre. Esc ou o botão direito cancelam.

import (
	"fmt"
	"os"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const (
	menorLado  = 24  // em pixels: menos que isso é clique, não seleção
	alfaEscuro = 102 // quanto a tela escurece (de 255)
)

var (
	corAzul   = [4]byte{0xFF, 0x84, 0x0A, 0xFF} // #0A84FF, em azul, verde, vermelho
	corBranca = [4]byte{0xFF, 0xFF, 0xFF, 0xFF}
)

// selecionarArea cobre a tela e espera a escolha. Volta ok=false no Esc, no
// botão direito ou quando não dá para abrir a seleção.
func selecionarArea() (int, Area, bool) {
	if sessaoWayland(os.Getenv) {
		alertar("Gravar Tela", avisoDaAreaNoWayland)
		return 0, Area{}, false
	}
	ms := listarMonitores()
	if len(ms) == 0 {
		return 0, Area{}, false
	}
	s, err := abrirX()
	if err != nil {
		registrar(fmt.Sprintf("seleção de área: sem o X (%v)", err))
		return 0, Area{}, false
	}
	defer s.fechar()
	if !s.raizEm32Bits() {
		registrar("seleção de área: a tela não é de 24 bits")
		return 0, Area{}, false
	}
	W, H := int(s.tela.WidthInPixels), int(s.tela.HeightInPixels)
	tudo := caixa{0, 0, W, H}
	passo := W * 4

	janelas := s.janelasAbertas() // antes de a seleção existir
	original, err := s.capturar(tudo)
	if err != nil {
		registrar(fmt.Sprintf("seleção de área: não consegui ler a tela (%v)", err))
		return 0, Area{}, false
	}
	escuro := make([]byte, len(original))
	for i, v := range original {
		escuro[i] = byte(uint32(v) * (255 - alfaEscuro) / 255)
	}
	quadro := make([]byte, len(original))

	// O aviso no alto do monitor principal, para não cobrir a janela destacada.
	aviso := desenharAviso(s.escala())
	aw, ah := aviso.Rect.Dx(), aviso.Rect.Dy()
	ax := ms[0].Esquerda + (ms[0].Largura-aw)/2
	ay := ms[0].Topo + ms[0].Altura*14/100
	caixaDoAviso := caixa{ax, ay, ax + aw, ay + ah}

	// O estado da seleção. As coordenadas são da tela do X (a janela fica em 0, 0).
	var (
		arrastando, pronto, cancelado bool
		iniX, iniY, fimX, fimY        int
		destaque                      caixa
		temDestaque                   bool
		escolhido                     caixa
	)
	// visivel: o retângulo aceso agora, a cor e a grossura da borda, e se o aviso aparece.
	visivel := func() (caixa, [4]byte, int, bool) {
		x0, x1 := min(iniX, fimX), max(iniX, fimX)
		y0, y1 := min(iniY, fimY), max(iniY, fimY)
		if arrastando && x1-x0 >= 2 && y1-y0 >= 2 {
			return caixa{x0, y0, x1, y1}, corBranca, 2, false
		}
		if temDestaque {
			return destaque, corAzul, 3, true
		}
		return caixa{}, corAzul, 0, true
	}
	compor := func(r caixa) {
		r = r.cortar(tudo)
		if r.vazia() {
			return
		}
		acesa, cor, grossura, comAviso := visivel()
		acesa = acesa.cortar(tudo)
		for y := r.Y0; y < r.Y1; y++ {
			linha := y * passo
			copy(quadro[linha+r.X0*4:linha+r.X1*4], escuro[linha+r.X0*4:linha+r.X1*4])
			if acesa.vazia() || y < acesa.Y0 || y >= acesa.Y1 {
				continue
			}
			x0, x1 := max(r.X0, acesa.X0), min(r.X1, acesa.X1)
			if x0 >= x1 {
				continue
			}
			copy(quadro[linha+x0*4:linha+x1*4], original[linha+x0*4:linha+x1*4])
			// A borda por dentro do retângulo (por fora sumiria na beira do monitor).
			pintarDe := func(a, b int) {
				for x := max(a, x0); x < min(b, x1); x++ {
					copy(quadro[linha+x*4:linha+x*4+4], cor[:])
				}
			}
			if y < acesa.Y0+grossura || y >= acesa.Y1-grossura {
				pintarDe(acesa.X0, acesa.X1)
			} else {
				pintarDe(acesa.X0, acesa.X0+grossura)
				pintarDe(acesa.X1-grossura, acesa.X1)
			}
		}
		if !comAviso {
			return
		}
		a := r.cortar(caixaDoAviso)
		for y := a.Y0; y < a.Y1; y++ {
			for x := a.X0; x < a.X1; x++ {
				k := aviso.PixOffset(x-ax, y-ay)
				alfa := uint32(aviso.Pix[k+3])
				if alfa == 0 {
					continue
				}
				i := y*passo + x*4
				for c, origem := range [3]int{2, 1, 0} { // azul, verde, vermelho
					quadro[i+c] = byte((uint32(aviso.Pix[k+origem])*alfa + uint32(quadro[i+c])*(255-alfa)) / 255)
				}
			}
		}
	}

	cursor := s.cursorEmCruz()
	j, err := s.criarJanela(0, 0, W, H, false,
		xproto.EventMaskButtonPress|xproto.EventMaskButtonRelease|xproto.EventMaskPointerMotion|xproto.EventMaskKeyPress,
		cursor, true)
	if err != nil {
		registrar(fmt.Sprintf("seleção de área: %v", err))
		return 0, Area{}, false
	}
	defer j.destruir()
	// O que está sob o mouse já aparece aceso.
	if p, err := xproto.QueryPointer(s.X, s.raiz).Reply(); err == nil && p != nil {
		destaque, temDestaque = destaqueNoPonto(janelas, ms, int(p.RootX), int(p.RootY))
	}
	compor(tudo)
	j.desenhar(quadro, passo, tudo)
	j.mostrar()
	esc := s.teclaDoEsc()
	if !s.agarrar(j.id, cursor) {
		registrar("seleção de área: outro programa está segurando o mouse")
		return 0, Area{}, false
	}
	defer xproto.UngrabKeyboard(s.X, xproto.TimeCurrentTime)
	defer xproto.UngrabPointer(s.X, xproto.TimeCurrentTime)
	registrar(fmt.Sprintf("seleção de área: aberta em %d×%d, %d janelas", W, H, len(janelas)))

	eventos := make(chan xgb.Event, 256)
	parou := make(chan struct{})
	defer close(parou)
	go func() {
		defer close(eventos)
		for {
			ev, erro := s.X.WaitForEvent()
			if ev == nil && erro == nil {
				return // a conexão fechou
			}
			if ev == nil {
				// Erro de um pedido sem resposta: o primeiro vai para o registro.
				if !s.errou {
					s.errou = true
					registrar(fmt.Sprintf("seleção de área: erro do X: %v", erro))
				}
				continue
			}
			select {
			case eventos <- ev:
			case <-parou:
				return
			}
		}
	}()

	tratar := func(ev xgb.Event) {
		switch e := ev.(type) {
		case xproto.ButtonPressEvent:
			if e.Detail == 1 {
				arrastando = true
				iniX, iniY, fimX, fimY = int(e.RootX), int(e.RootY), int(e.RootX), int(e.RootY)
			}
		case xproto.MotionNotifyEvent:
			if arrastando {
				fimX, fimY = int(e.RootX), int(e.RootY)
			} else {
				destaque, temDestaque = destaqueNoPonto(janelas, ms, int(e.RootX), int(e.RootY))
			}
		case xproto.ButtonReleaseEvent:
			switch {
			case e.Detail == 3:
				cancelado = true
			case e.Detail == 1 && arrastando:
				arrastando = false
				fimX, fimY = int(e.RootX), int(e.RootY)
				switch {
				case abs(fimX-iniX) >= menorLado && abs(fimY-iniY) >= menorLado:
					escolhido = caixa{min(iniX, fimX), min(iniY, fimY), max(iniX, fimX), max(iniY, fimY)}
					pronto = true
				case temDestaque:
					// Clique sem arrastar: vale a janela (ou o monitor) destacada.
					escolhido, pronto = destaque, true
				}
			}
		case xproto.KeyPressEvent:
			if e.Detail == esc {
				cancelado = true
			}
		}
	}

	antes, _, _, avisoAntes := visivel()
	for !pronto && !cancelado {
		ev, ok := <-eventos
		if !ok {
			cancelado = true
			break
		}
		tratar(ev)
		for mais := true; mais && !pronto && !cancelado; {
			select {
			case ev, ok := <-eventos:
				if !ok {
					cancelado = true
					break
				}
				tratar(ev)
			default:
				mais = false
			}
		}
		if pronto || cancelado {
			break
		}
		agora, _, _, avisoAgora := visivel()
		if agora == antes && avisoAgora == avisoAntes {
			continue
		}
		sujo := antes.juntar(agora)
		if avisoAgora != avisoAntes {
			sujo = sujo.juntar(caixaDoAviso)
		}
		compor(sujo)
		j.desenhar(quadro, passo, sujo)
		antes, avisoAntes = agora, avisoAgora
	}
	if cancelado {
		registrar("seleção de área: cancelada")
		return 0, Area{}, false
	}
	tela, a, ok := areaNoMonitor(ms, escolhido)
	registrar(fmt.Sprintf("seleção de área: tela %d, %+v (ok=%v)", tela, a, ok))
	return tela, a, ok
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// agarrar pega o mouse e o teclado só para a seleção. O menu da bandeja que
// acabou de fechar pode estar segurando o mouse por um instante: tenta de novo
// por até 2 s. Sem o teclado ainda dá (o botão direito cancela).
func (s *sessaoX) agarrar(j xproto.Window, cursor xproto.Cursor) bool {
	mouse, teclado := false, false
	limite := time.Now().Add(2 * time.Second)
	for time.Now().Before(limite) {
		if !mouse {
			r, err := xproto.GrabPointer(s.X, false, j,
				uint16(xproto.EventMaskButtonPress|xproto.EventMaskButtonRelease|xproto.EventMaskPointerMotion),
				xproto.GrabModeAsync, xproto.GrabModeAsync, xproto.WindowNone, cursor, xproto.TimeCurrentTime).Reply()
			mouse = err == nil && r != nil && r.Status == xproto.GrabStatusSuccess
		}
		if !teclado {
			r, err := xproto.GrabKeyboard(s.X, false, j, xproto.TimeCurrentTime, xproto.GrabModeAsync, xproto.GrabModeAsync).Reply()
			teclado = err == nil && r != nil && r.Status == xproto.GrabStatusSuccess
		}
		if mouse && teclado {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return mouse
}

// janelasAbertas: as janelas comuns, da da frente para a de trás, na
// posição delas na tela do X, com a moldura do gerenciador de janelas e sem
// a sombra invisível das janelas do GTK. Ficam de fora as minimizadas, os
// painéis e a área de trabalho.
func (s *sessaoX) janelasAbertas() []caixa {
	lista := s.prop32(s.raiz, "_NET_CLIENT_LIST_STACKING") // de trás para a frente
	if len(lista) == 0 {
		lista = s.prop32(s.raiz, "_NET_CLIENT_LIST")
	}
	tem := func(vs []uint32, a xproto.Atom) bool {
		for _, v := range vs {
			if a != 0 && xproto.Atom(v) == a {
				return true
			}
		}
		return false
	}
	escondida := s.atomo("_NET_WM_STATE_HIDDEN")
	painel, mesa := s.atomo("_NET_WM_WINDOW_TYPE_DOCK"), s.atomo("_NET_WM_WINDOW_TYPE_DESKTOP")
	eu := uint32(os.Getpid())
	var js []janelaDeApp
	for i := len(lista) - 1; i >= 0; i-- {
		w := xproto.Window(lista[i])
		at, err := xproto.GetWindowAttributes(s.X, w).Reply()
		if err != nil || at == nil || at.MapState != xproto.MapStateViewable {
			continue
		}
		if tem(s.prop32(w, "_NET_WM_STATE"), escondida) {
			continue
		}
		if tipos := s.prop32(w, "_NET_WM_WINDOW_TYPE"); tem(tipos, painel) || tem(tipos, mesa) {
			continue
		}
		var app uint32
		if p := s.prop32(w, "_NET_WM_PID"); len(p) > 0 {
			app = p[0]
		}
		if app != 0 && app == eu {
			continue
		}
		g, err := xproto.GetGeometry(s.X, xproto.Drawable(w)).Reply()
		if err != nil || g == nil {
			continue
		}
		t, err := xproto.TranslateCoordinates(s.X, w, s.raiz, 0, 0).Reply()
		if err != nil || t == nil {
			continue
		}
		c := caixa{int(t.DstX), int(t.DstY), int(t.DstX) + int(g.Width), int(t.DstY) + int(g.Height)}
		if f := s.prop32(w, "_NET_FRAME_EXTENTS"); len(f) == 4 { // esquerda, direita, cima, baixo
			c = caixa{c.X0 - int(f[0]), c.Y0 - int(f[2]), c.X1 + int(f[1]), c.Y1 + int(f[3])}
		}
		if f := s.prop32(w, "_GTK_FRAME_EXTENTS"); len(f) == 4 {
			c = caixa{c.X0 + int(f[0]), c.Y0 + int(f[2]), c.X1 - int(f[1]), c.Y1 - int(f[3])}
		}
		if c.X1-c.X0 >= 80 && c.Y1-c.Y0 >= 60 {
			js = append(js, janelaDeApp{Caixa: c, App: app})
		}
	}
	return tirarPecas(js)
}
