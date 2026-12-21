package main

// A contagem 3, 2, 1 no Windows: duas janelas por cima de tudo, que deixam o
// mouse passar e não roubam o foco. Uma escurece a tela inteira de leve; a
// outra é o painel do meio, redesenhado a cada quadro (contagem_desenho.go) e
// entregue ao Windows com a transparência por pixel (UpdateLayeredWindow).

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	u32 = syscall.NewLazyDLL("user32.dll")
	g32 = syscall.NewLazyDLL("gdi32.dll")
	k32 = syscall.NewLazyDLL("kernel32.dll")
	shc = syscall.NewLazyDLL("shcore.dll")

	pRegisterClassEx            = u32.NewProc("RegisterClassExW")
	pCreateWindowEx             = u32.NewProc("CreateWindowExW")
	pDestroyWindow              = u32.NewProc("DestroyWindow")
	pDefWindowProc              = u32.NewProc("DefWindowProcW")
	pShowWindow                 = u32.NewProc("ShowWindow")
	pSetLayeredWindowAttributes = u32.NewProc("SetLayeredWindowAttributes")
	pUpdateLayeredWindow        = u32.NewProc("UpdateLayeredWindow")
	pPeekMessage                = u32.NewProc("PeekMessageW")
	pTranslateMessage           = u32.NewProc("TranslateMessage")
	pDispatchMessage            = u32.NewProc("DispatchMessageW")
	pGetDC                      = u32.NewProc("GetDC")
	pReleaseDC                  = u32.NewProc("ReleaseDC")
	pEnumDisplayMonitors        = u32.NewProc("EnumDisplayMonitors")
	pGetMonitorInfo             = u32.NewProc("GetMonitorInfoW")
	pSetThreadDpiAwareness      = u32.NewProc("SetThreadDpiAwarenessContext")
	pGetDpiForMonitor           = shc.NewProc("GetDpiForMonitor")
	pMonitorFromPoint           = u32.NewProc("MonitorFromPoint")
	pCreateCompatibleDC         = g32.NewProc("CreateCompatibleDC")
	pCreateDIBSection           = g32.NewProc("CreateDIBSection")
	pSelectObject               = g32.NewProc("SelectObject")
	pDeleteObject               = g32.NewProc("DeleteObject")
	pDeleteDC                   = g32.NewProc("DeleteDC")
	pGetStockObject             = g32.NewProc("GetStockObject")
	pGetModuleHandle            = k32.NewProc("GetModuleHandleW")
)

const (
	wsPopup         = 0x80000000
	wsExLayered     = 0x00080000
	wsExTransparent = 0x00000020
	wsExTopmost     = 0x00000008
	wsExToolwindow  = 0x00000080
	wsExNoactivate  = 0x08000000
	swShowNoActive  = 4
	lwaAlpha        = 2
	ulwAlpha        = 2
	pmRemove        = 1
	acSrcAlpha      = 1
	monitorPrimario = 1
	escurecer       = 0.32 // quanto a tela escurece atrás do painel
)

type retangulo struct{ Esq, Cima, Dir, Baixo int32 }

type ponto struct{ X, Y int32 }

type infoDoMonitor struct {
	Tamanho  uint32
	Monitor  retangulo
	Trabalho retangulo
	Marcas   uint32
}

type classeDeJanela struct {
	Tamanho   uint32
	Estilo    uint32
	Procedure uintptr
	ExtraCls  int32
	ExtraJan  int32
	Instancia uintptr
	Icone     uintptr
	Cursor    uintptr
	Fundo     uintptr
	Menu      *uint16
	Nome      *uint16
	IconePeq  uintptr
}

type mensagem struct {
	Janela  uintptr
	Codigo  uint32
	W, L    uintptr
	Hora    uint32
	Ponto   ponto
	Privado uint32
}

type cabecalhoDeBitmap struct {
	Tamanho       uint32
	Largura       int32
	Altura        int32
	Planos        uint16
	Bits          uint16
	Compressao    uint32
	TamanhoImagem uint32
	XPorMetro     int32
	YPorMetro     int32
	CoresUsadas   uint32
	CoresImport   uint32
	Cor           uint32
}

var (
	classeUma  sync.Once
	nomeClasse *uint16
	instancia  uintptr
	procJanela = syscall.NewCallback(func(h, m, w, l uintptr) uintptr { r, _, _ := pDefWindowProc.Call(h, m, w, l); return r })
)

func registrarClasse() {
	classeUma.Do(func() {
		nomeClasse, _ = syscall.UTF16PtrFromString("GravarTelaContagem")
		instancia, _, _ = pGetModuleHandle.Call(0)
		preto, _, _ := pGetStockObject.Call(4) // BLACK_BRUSH
		c := classeDeJanela{Procedure: procJanela, Instancia: instancia, Fundo: preto, Nome: nomeClasse}
		c.Tamanho = uint32(unsafe.Sizeof(c))
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&c)))
	})
}

type monitorAchado struct {
	h  uintptr
	mi infoDoMonitor
}

// listarMonitor é criado uma vez só: o Windows limita quantos callbacks um
// programa pode criar.
var (
	monitoresMu   sync.Mutex
	monitores     []monitorAchado
	listarMonitor = syscall.NewCallback(func(h, hdc, r, l uintptr) uintptr {
		var mi infoDoMonitor
		mi.Tamanho = uint32(unsafe.Sizeof(mi))
		pGetMonitorInfo.Call(h, uintptr(unsafe.Pointer(&mi)))
		monitores = append(monitores, monitorAchado{h, mi})
		return 1
	})
)

// listarMonitores: os monitores em pixels de verdade, o principal primeiro e
// os outros da esquerda para a direita (a mesma ordem do menu).
func listarMonitores() []Monitor {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if pSetThreadDpiAwareness.Find() == nil {
		antes, _, _ := pSetThreadDpiAwareness.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
		defer pSetThreadDpiAwareness.Call(antes)
	}
	monitoresMu.Lock()
	monitores = monitores[:0]
	pEnumDisplayMonitors.Call(0, 0, listarMonitor, 0)
	achados := append([]monitorAchado(nil), monitores...)
	monitoresMu.Unlock()
	sort.SliceStable(achados, func(i, j int) bool {
		pi, pj := achados[i].mi.Marcas&monitorPrimario != 0, achados[j].mi.Marcas&monitorPrimario != 0
		if pi != pj {
			return pi
		}
		if achados[i].mi.Monitor.Esq != achados[j].mi.Monitor.Esq {
			return achados[i].mi.Monitor.Esq < achados[j].mi.Monitor.Esq
		}
		return achados[i].mi.Monitor.Cima < achados[j].mi.Monitor.Cima
	})
	ms := make([]Monitor, 0, len(achados))
	for i, a := range achados {
		r := a.mi.Monitor
		w, h := int(r.Dir-r.Esq), int(r.Baixo-r.Cima)
		ms = append(ms, Monitor{
			Nome:    fmt.Sprintf("Monitor %d · %d×%d", i+1, w, h),
			Largura: w, Altura: h, Esquerda: int(r.Esq), Topo: int(r.Cima),
			Principal: a.mi.Marcas&monitorPrimario != 0,
			ID:        uint32(r.Esq)*7919 + uint32(r.Cima),
		})
	}
	return ms
}

// escalaDoMonitor: 1 = 96 dpi. Chamada com o fio já em pixels de verdade.
func escalaDoMonitor(m Monitor) float64 {
	if pGetDpiForMonitor.Find() != nil {
		return 1
	}
	cx, cy := int32(m.Esquerda+m.Largura/2), int32(m.Topo+m.Altura/2)
	h, _, _ := pMonitorFromPoint.Call(uintptr(uint32(cx))|uintptr(uint32(cy))<<32, 2) // MONITOR_DEFAULTTONEAREST
	var dx, dy uint32
	if r, _, _ := pGetDpiForMonitor.Call(h, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); r == 0 && dx > 0 {
		return float64(dx) / 96
	}
	return 1
}

// monitorDaTela: o retângulo (em pixels) e a escala do monitor que vai ser
// gravado.
func monitorDaTela(tela int) (retangulo, float64) {
	ms := listarMonitores()
	if len(ms) == 0 {
		return retangulo{0, 0, 1920, 1080}, 1
	}
	if tela >= len(ms) {
		tela = 0
	}
	m := ms[tela]
	return retangulo{int32(m.Esquerda), int32(m.Topo), int32(m.Esquerda + m.Largura), int32(m.Topo + m.Altura)}, escalaDoMonitor(m)
}

func criarJanela(x, y, w, h int32) uintptr {
	estilo := uintptr(wsExLayered | wsExTransparent | wsExTopmost | wsExToolwindow | wsExNoactivate)
	j, _, _ := pCreateWindowEx.Call(estilo, uintptr(unsafe.Pointer(nomeClasse)), 0, wsPopup,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instancia, 0)
	return j
}

// mostrarContagem mostra o 3, 2, 1 e só volta quando as janelas sumiram.
// Com a área, o painel fica no meio dela.
func mostrarContagem(segundos, tela int, area *Area) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if pSetThreadDpiAwareness.Find() == nil {
		pSetThreadDpiAwareness.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4): pixels de verdade
	}
	registrarClasse()
	mon, escala := monitorDaTela(tela)
	lado := int32(math.Round(320 * escala))
	cx, cy := float64(mon.Esq+mon.Dir)/2, float64(mon.Cima+mon.Baixo)/2
	if area != nil {
		w, h := float64(mon.Dir-mon.Esq), float64(mon.Baixo-mon.Cima)
		cx, cy = float64(mon.Esq)+(area.X+area.L/2)*w, float64(mon.Cima)+(area.Y+area.A/2)*h
	}
	px := int32(math.Round(cx)) - lado/2
	py := int32(math.Round(cy)) - lado/2

	sombra := criarJanela(mon.Esq, mon.Cima, mon.Dir-mon.Esq, mon.Baixo-mon.Cima)
	painel := criarJanela(px, py, lado, lado)
	if sombra == 0 || painel == 0 {
		return
	}
	defer pDestroyWindow.Call(sombra)
	defer pDestroyWindow.Call(painel)

	tela0, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, tela0)
	memoria, _, _ := pCreateCompatibleDC.Call(tela0)
	defer pDeleteDC.Call(memoria)
	cab := cabecalhoDeBitmap{Largura: lado, Altura: -lado, Planos: 1, Bits: 32}
	cab.Tamanho = 40
	var bits unsafe.Pointer
	bitmap, _, _ := pCreateDIBSection.Call(tela0, uintptr(unsafe.Pointer(&cab)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 || bits == nil {
		return
	}
	defer pDeleteObject.Call(bitmap)
	antigo, _, _ := pSelectObject.Call(memoria, bitmap)
	defer pSelectObject.Call(memoria, antigo)
	pixels := unsafe.Slice((*byte)(bits), int(lado)*int(lado)*4)

	pSetLayeredWindowAttributes.Call(sombra, 0, 0, lwaAlpha)
	pShowWindow.Call(sombra, swShowNoActive)
	mostrou := false

	inicio := time.Now()
	for {
		q, visivel, fim := instanteDaContagem(time.Since(inicio).Seconds(), segundos)
		if fim {
			return
		}
		img := desenharContagem(int(lado), escala, q)
		// O Windows quer azul, verde, vermelho, alfa, com a cor já multiplicada pelo alfa.
		for i := 0; i < len(pixels); i += 4 {
			r, g, b, a := uint32(img.Pix[i]), uint32(img.Pix[i+1]), uint32(img.Pix[i+2]), uint32(img.Pix[i+3])
			pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = byte(b*a/255), byte(g*a/255), byte(r*a/255), byte(a)
		}
		origem := ponto{0, 0}
		destino := ponto{px, py}
		tamanho := ponto{lado, lado}
		mistura := uint32(math.Round(255*visivel))<<16 | acSrcAlpha<<24 // BLENDFUNCTION
		pUpdateLayeredWindow.Call(painel, tela0, uintptr(unsafe.Pointer(&destino)), uintptr(unsafe.Pointer(&tamanho)),
			memoria, uintptr(unsafe.Pointer(&origem)), 0, uintptr(unsafe.Pointer(&mistura)), ulwAlpha)
		if !mostrou {
			pShowWindow.Call(painel, swShowNoActive)
			mostrou = true
		}
		pSetLayeredWindowAttributes.Call(sombra, 0, uintptr(math.Round(255*escurecer*visivel)), lwaAlpha)

		var m mensagem
		for {
			r, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
		time.Sleep(15 * time.Millisecond)
	}
}
