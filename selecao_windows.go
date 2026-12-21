package main

// A seleção de área no Windows: uma janela por cima de todos os monitores,
// escurecida, onde a pessoa arrasta um retângulo. O desenho é feito aqui, em
// memória, e entregue com transparência por pixel (UpdateLayeredWindow).
// Dentro do retângulo o alfa é 1 e não 0: pixel de alfa 0 deixa o clique
// passar para a janela de baixo.

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	dwm                       = syscall.NewLazyDLL("dwmapi.dll")
	pDwmGetWindowAttribute    = dwm.NewProc("DwmGetWindowAttribute")
	pEnumWindows              = u32.NewProc("EnumWindows")
	pIsWindowVisible          = u32.NewProc("IsWindowVisible")
	pIsIconic                 = u32.NewProc("IsIconic")
	pGetWindowLongPtr         = u32.NewProc("GetWindowLongPtrW")
	pGetWindowRect            = u32.NewProc("GetWindowRect")
	pGetClassName             = u32.NewProc("GetClassNameW")
	pGetWindowThreadProcessId = u32.NewProc("GetWindowThreadProcessId")
	pGetCurrentProcessId      = k32.NewProc("GetCurrentProcessId")
	pLoadCursor               = u32.NewProc("LoadCursorW")
	pSetCapture               = u32.NewProc("SetCapture")
	pReleaseCapture           = u32.NewProc("ReleaseCapture")
	pSetForegroundWindow      = u32.NewProc("SetForegroundWindow")
	pSetFocus                 = u32.NewProc("SetFocus")
)

const (
	wmKeyDown     = 0x0100
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	vkEscape      = 0x1B
	swShow        = 5
	idcCross      = 32515
	menorLado     = 24 // em pixels: menos que isso é clique, não seleção
	alfaEscuro    = 102
)

// estadoDaSelecao é mexido só pelo fio da janela (o procedimento roda dentro
// do DispatchMessage do mesmo laço), então não precisa de trava. Os pontos e
// retângulos são relativos ao canto da janela da seleção.
var sel struct {
	arrastando, pronto, cancelado, mudou bool
	ini, fim                             ponto
	// O que está sob o mouse: a janela da frente ou, fora delas, o monitor.
	destaque          retangulo
	temDestaque, eJan bool
	escolhido         retangulo
	// Lidos antes de a seleção abrir.
	janelas   []retangulo
	monitores []Monitor
	origem    ponto
}

// destacarEm acha o que fica sob o ponto (relativo à janela da seleção).
func destacarEm(x, y int32) {
	gx, gy := x+sel.origem.X, y+sel.origem.Y
	dentro := func(r retangulo) bool { return gx >= r.Esq && gx < r.Dir && gy >= r.Cima && gy < r.Baixo }
	sel.temDestaque = false
	for _, j := range sel.janelas {
		if dentro(j) {
			sel.destaque, sel.temDestaque, sel.eJan = j, true, true
			break
		}
	}
	for _, m := range sel.monitores {
		r := retangulo{int32(m.Esquerda), int32(m.Topo), int32(m.Esquerda + m.Largura), int32(m.Topo + m.Altura)}
		if !dentro(r) {
			continue
		}
		if !sel.temDestaque {
			sel.destaque, sel.temDestaque, sel.eJan = r, true, false
		}
		// A janela fica cortada no monitor do mouse.
		d := &sel.destaque
		d.Esq, d.Cima = max(d.Esq, r.Esq), max(d.Cima, r.Cima)
		d.Dir, d.Baixo = min(d.Dir, r.Dir), min(d.Baixo, r.Baixo)
	}
	if sel.temDestaque {
		d := &sel.destaque
		d.Esq, d.Dir, d.Cima, d.Baixo = d.Esq-sel.origem.X, d.Dir-sel.origem.X, d.Cima-sel.origem.Y, d.Baixo-sel.origem.Y
	}
	sel.mudou = true
}

// janelasAbertas: as janelas comuns, da da frente para a de trás, em pixels
// da área de trabalho.
type janelaAchada struct {
	r   retangulo
	app uint32
}

var (
	achadasNoWindows []janelaAchada
	euMesmo          uint32
	listarJanela     = syscall.NewCallback(func(h, l uintptr) uintptr {
		if v, _, _ := pIsWindowVisible.Call(h); v == 0 {
			return 1
		}
		if m, _, _ := pIsIconic.Call(h); m != 0 {
			return 1
		}
		estiloEx, _, _ := pGetWindowLongPtr.Call(h, ^uintptr(19)) // GWL_EXSTYLE (-20)
		if estiloEx&wsExToolwindow != 0 {
			return 1
		}
		// Janela "escondida" pelo próprio Windows (apps da loja suspensos,
		// outras áreas de trabalho virtuais).
		var oculta int32
		if pDwmGetWindowAttribute.Find() == nil {
			pDwmGetWindowAttribute.Call(h, 14, uintptr(unsafe.Pointer(&oculta)), 4) // DWMWA_CLOAKED
		}
		if oculta != 0 {
			return 1
		}
		var nome [64]uint16
		pGetClassName.Call(h, uintptr(unsafe.Pointer(&nome[0])), 64)
		switch syscall.UTF16ToString(nome[:]) {
		case "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Progman", "WorkerW":
			return 1
		}
		var app uint32
		pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&app)))
		if app == euMesmo {
			return 1
		}
		// O retângulo visível de verdade (sem a sombra invisível do Windows 10/11).
		var r retangulo
		ok := false
		if pDwmGetWindowAttribute.Find() == nil {
			res, _, _ := pDwmGetWindowAttribute.Call(h, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)) // DWMWA_EXTENDED_FRAME_BOUNDS
			ok = res == 0
		}
		if !ok {
			pGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
		}
		if r.Dir-r.Esq >= 80 && r.Baixo-r.Cima >= 60 {
			achadasNoWindows = append(achadasNoWindows, janelaAchada{r, app})
		}
		return 1
	})
)

// janelasAbertas: chamada com o fio já em pixels de verdade.
func janelasAbertas() []retangulo {
	id, _, _ := pGetCurrentProcessId.Call()
	euMesmo = uint32(id)
	achadasNoWindows = achadasNoWindows[:0]
	pEnumWindows.Call(listarJanela, 0)
	// Janela inteira dentro de outra do mesmo app é peça dela: vale a de fora.
	var r []retangulo
	for _, j := range achadasNoWindows {
		peca := false
		for _, o := range achadasNoWindows {
			if o.app == j.app && o.r != j.r && o.r.Esq <= j.r.Esq && o.r.Cima <= j.r.Cima && o.r.Dir >= j.r.Dir && o.r.Baixo >= j.r.Baixo {
				peca = true
				break
			}
		}
		if !peca {
			r = append(r, j.r)
		}
	}
	return r
}

var (
	classeSelecaoUma  sync.Once
	nomeClasseSelecao *uint16
	procSelecao       = syscall.NewCallback(func(h, m, w, l uintptr) uintptr {
		x, y := int32(int16(l&0xffff)), int32(int16((l>>16)&0xffff))
		switch m {
		case wmLButtonDown:
			pSetCapture.Call(h)
			sel.arrastando, sel.ini, sel.fim, sel.mudou = true, ponto{x, y}, ponto{x, y}, true
			return 0
		case wmMouseMove:
			if sel.arrastando {
				sel.fim, sel.mudou = ponto{x, y}, true
			} else {
				destacarEm(x, y)
			}
			return 0
		case wmLButtonUp:
			if sel.arrastando {
				pReleaseCapture.Call()
				sel.arrastando, sel.fim = false, ponto{x, y}
				switch {
				case abs32(sel.fim.X-sel.ini.X) >= menorLado && abs32(sel.fim.Y-sel.ini.Y) >= menorLado:
					sel.escolhido = retangulo{min(sel.ini.X, sel.fim.X), min(sel.ini.Y, sel.fim.Y), max(sel.ini.X, sel.fim.X), max(sel.ini.Y, sel.fim.Y)}
					sel.pronto = true
				case sel.temDestaque:
					// Clique sem arrastar: vale a janela (ou o monitor) destacada.
					sel.escolhido, sel.pronto = sel.destaque, true
				default:
					sel.ini, sel.mudou = sel.fim, true
				}
			}
			return 0
		case wmRButtonUp:
			sel.cancelado = true
			return 0
		case wmKeyDown:
			if w == vkEscape {
				sel.cancelado = true
				return 0
			}
		}
		r, _, _ := pDefWindowProc.Call(h, m, w, l)
		return r
	})
)

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func registrarClasseSelecao() {
	classeSelecaoUma.Do(func() {
		registrarClasse() // a instância
		nomeClasseSelecao, _ = syscall.UTF16PtrFromString("GravarTelaSelecao")
		cruz, _, _ := pLoadCursor.Call(0, idcCross)
		c := classeDeJanela{Procedure: procSelecao, Instancia: instancia, Cursor: cruz, Nome: nomeClasseSelecao}
		c.Tamanho = uint32(unsafe.Sizeof(c))
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&c)))
	})
}

// selecionarArea cobre os monitores e espera o retângulo. Volta ok=false no
// Esc ou no botão direito.
func selecionarArea() (int, Area, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if pSetThreadDpiAwareness.Find() == nil {
		pSetThreadDpiAwareness.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2: pixels de verdade
	}
	registrarClasseSelecao()
	ms := listarMonitores()
	if len(ms) == 0 {
		return 0, Area{}, false
	}
	janelas := janelasAbertas() // antes de a seleção existir: ela fica de fora
	// A área de trabalho inteira: a soma dos monitores.
	vx, vy, vx2, vy2 := ms[0].Esquerda, ms[0].Topo, ms[0].Esquerda+ms[0].Largura, ms[0].Topo+ms[0].Altura
	for _, m := range ms[1:] {
		vx, vy = min(vx, m.Esquerda), min(vy, m.Topo)
		vx2, vy2 = max(vx2, m.Esquerda+m.Largura), max(vy2, m.Topo+m.Altura)
	}
	vw, vh := vx2-vx, vy2-vy

	estilo := uintptr(wsExLayered | wsExTopmost | wsExToolwindow)
	janela, _, _ := pCreateWindowEx.Call(estilo, uintptr(unsafe.Pointer(nomeClasseSelecao)), 0, wsPopup,
		uintptr(int32(vx)), uintptr(int32(vy)), uintptr(vw), uintptr(vh), 0, 0, instancia, 0)
	if janela == 0 {
		return 0, Area{}, false
	}
	defer pDestroyWindow.Call(janela)

	tela0, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, tela0)
	memoria, _, _ := pCreateCompatibleDC.Call(tela0)
	defer pDeleteDC.Call(memoria)
	cab := cabecalhoDeBitmap{Largura: int32(vw), Altura: -int32(vh), Planos: 1, Bits: 32}
	cab.Tamanho = 40
	var bits unsafe.Pointer
	bitmap, _, _ := pCreateDIBSection.Call(tela0, uintptr(unsafe.Pointer(&cab)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		return 0, Area{}, false
	}
	defer pDeleteObject.Call(bitmap)
	antigo, _, _ := pSelectObject.Call(memoria, bitmap)
	defer pSelectObject.Call(memoria, antigo)
	pixels := unsafe.Slice((*byte)(bits), vw*vh*4)

	// As linhas prontas, copiadas inteiras (é bem mais rápido que pixel a pixel).
	linhaEscura := make([]byte, vw*4)
	linhaClara := make([]byte, vw*4)
	linhaBranca := make([]byte, vw*4)
	for i := 0; i < vw*4; i += 4 {
		linhaEscura[i+3] = alfaEscuro
		linhaClara[i+3] = 1
		linhaBranca[i], linhaBranca[i+1], linhaBranca[i+2], linhaBranca[i+3] = 255, 255, 255, 255
	}

	// O aviso no meio do monitor principal, desenhado uma vez.
	principal := ms[0]
	escala := escalaDoMonitor(principal)
	aviso := desenharAviso(escala)
	// No alto do monitor principal, para não cobrir a janela destacada.
	ax := principal.Esquerda - vx + (principal.Largura-aviso.Rect.Dx())/2
	ay := principal.Topo - vy + principal.Altura*14/100
	linhaAzul := make([]byte, vw*4)
	for i := 0; i < vw*4; i += 4 {
		linhaAzul[i], linhaAzul[i+1], linhaAzul[i+2], linhaAzul[i+3] = 255, 132, 10, 255 // #0A84FF
	}

	desenhar := func() {
		stride := vw * 4
		for y := 0; y < vh; y++ {
			copy(pixels[y*stride:(y+1)*stride], linhaEscura)
		}
		x0, x1 := int(min(sel.ini.X, sel.fim.X)), int(max(sel.ini.X, sel.fim.X))
		y0, y1 := int(min(sel.ini.Y, sel.fim.Y)), int(max(sel.ini.Y, sel.fim.Y))
		arrastando := sel.arrastando && x1-x0 >= 2 && y1-y0 >= 2
		borda, grossura := linhaBranca, 2
		if !arrastando {
			if !sel.temDestaque {
				colarAviso(pixels, stride, vw, vh, aviso, ax, ay)
				return
			}
			d := sel.destaque
			x0, x1, y0, y1 = int(d.Esq), int(d.Dir), int(d.Cima), int(d.Baixo)
			borda, grossura = linhaAzul, 3
		}
		x0, x1, y0, y1 = max(0, x0), min(vw, x1), max(0, y0), min(vh, y1)
		if x1-x0 < 2 || y1-y0 < 2 {
			return
		}
		for y := y0; y < y1; y++ {
			copy(pixels[y*stride+x0*4:y*stride+x1*4], linhaClara)
		}
		// A borda por dentro do retângulo (por fora sumiria na beira do monitor).
		for k := 0; k < grossura; k++ {
			for _, y := range []int{y0 + k, y1 - 1 - k} {
				copy(pixels[y*stride+x0*4:y*stride+x1*4], borda[:(x1-x0)*4])
			}
			for y := y0; y < y1; y++ {
				for _, x := range []int{x0 + k, x1 - 1 - k} {
					copy(pixels[y*stride+x*4:y*stride+x*4+4], borda[:4])
				}
			}
		}
		if !arrastando {
			colarAviso(pixels, stride, vw, vh, aviso, ax, ay)
		}
	}
	entregar := func() {
		origem := ponto{0, 0}
		destino := ponto{int32(vx), int32(vy)}
		tamanho := ponto{int32(vw), int32(vh)}
		mistura := uint32(255)<<16 | acSrcAlpha<<24 // BLENDFUNCTION
		pUpdateLayeredWindow.Call(janela, tela0, uintptr(unsafe.Pointer(&destino)), uintptr(unsafe.Pointer(&tamanho)),
			memoria, uintptr(unsafe.Pointer(&origem)), 0, uintptr(unsafe.Pointer(&mistura)), ulwAlpha)
	}

	sel.arrastando, sel.pronto, sel.cancelado, sel.mudou = false, false, false, false
	sel.ini, sel.fim, sel.temDestaque = ponto{}, ponto{}, false
	sel.janelas, sel.monitores, sel.origem = janelas, ms, ponto{int32(vx), int32(vy)}
	desenhar()
	entregar()
	pShowWindow.Call(janela, swShow)
	pSetForegroundWindow.Call(janela)
	pSetFocus.Call(janela)

	var m mensagem
	for !sel.pronto && !sel.cancelado {
		for {
			r, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
		if sel.mudou {
			sel.mudou = false
			desenhar()
			entregar()
		}
		time.Sleep(10 * time.Millisecond)
	}
	if sel.cancelado {
		return 0, Area{}, false
	}

	// O retângulo na área de trabalho, e o monitor onde fica o meio dele.
	e := sel.escolhido
	x0, x1 := vx+int(e.Esq), vx+int(e.Dir)
	y0, y1 := vy+int(e.Cima), vy+int(e.Baixo)
	cx, cy := (x0+x1)/2, (y0+y1)/2
	tela := 0
	for i, mo := range ms {
		if cx >= mo.Esquerda && cx < mo.Esquerda+mo.Largura && cy >= mo.Topo && cy < mo.Topo+mo.Altura {
			tela = i
		}
	}
	mo := ms[tela]
	// Só o pedaço que cabe nesse monitor.
	x0, x1 = max(x0, mo.Esquerda), min(x1, mo.Esquerda+mo.Largura)
	y0, y1 = max(y0, mo.Topo), min(y1, mo.Topo+mo.Altura)
	w, h := float64(mo.Largura), float64(mo.Altura)
	a := Area{
		X: float64(x0-mo.Esquerda) / w, Y: float64(y0-mo.Topo) / h,
		L: float64(x1-x0) / w, A: float64(y1-y0) / h,
	}
	if !areaValida(a) {
		return 0, Area{}, false
	}
	return tela, a, true
}
