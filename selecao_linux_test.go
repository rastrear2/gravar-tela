package main

// Testes de verdade no X11: a contagem abre e some, e a seleção de área
// responde ao mouse e ao teclado (falsos, pela extensão XTEST). Precisam de
// uma tela (DISPLAY): no GitHub Actions, o Xvfb do workflow linux.yml. Sem
// tela, são pulados.

import (
	"math"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

func conexaoDeTeste(t *testing.T) *xgb.Conn {
	t.Helper()
	if os.Getenv("DISPLAY") == "" {
		t.Skip("sem DISPLAY")
	}
	X, err := xgb.NewConn()
	if err != nil {
		t.Skipf("sem o X: %v", err)
	}
	t.Cleanup(X.Close)
	return X
}

// janelasDoGravarTela: as janelas da contagem e da seleção que estão na tela.
func janelasDoGravarTela(t *testing.T, X *xgb.Conn) int {
	raiz := xproto.Setup(X).DefaultScreen(X).Root
	arvore, err := xproto.QueryTree(X, raiz).Reply()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, j := range arvore.Children {
		at, err := xproto.GetWindowAttributes(X, j).Reply()
		if err != nil || at.MapState != xproto.MapStateViewable || !at.OverrideRedirect {
			continue
		}
		p, err := xproto.GetProperty(X, false, j, xproto.AtomWmName, xproto.AtomString, 0, 64).Reply()
		if err == nil && string(p.Value) == "Gravar Tela" {
			n++
		}
	}
	return n
}

func esperarSelecao(t *testing.T, X *xgb.Conn) {
	t.Helper()
	limite := time.Now().Add(10 * time.Second)
	for janelasDoGravarTela(t, X) == 0 {
		if time.Now().After(limite) {
			t.Fatal("a seleção não apareceu")
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(400 * time.Millisecond) // o tempo de pegar o mouse e o teclado
}

func falso(t *testing.T, X *xgb.Conn, tipo, detalhe byte, x, y int) {
	t.Helper()
	raiz := xproto.Setup(X).DefaultScreen(X).Root
	if err := xtest.FakeInputChecked(X, tipo, detalhe, 0, raiz, int16(x), int16(y), 0).Check(); err != nil {
		t.Fatal(err)
	}
	X.Sync()
	time.Sleep(60 * time.Millisecond)
}

type resultadoDaSelecao struct {
	tela int
	area Area
	ok   bool
}

func selecionarAoFundo() chan resultadoDaSelecao {
	r := make(chan resultadoDaSelecao, 1)
	go func() {
		tela, a, ok := selecionarArea()
		r <- resultadoDaSelecao{tela, a, ok}
	}()
	return r
}

func esperarResultado(t *testing.T, r chan resultadoDaSelecao) resultadoDaSelecao {
	t.Helper()
	select {
	case v := <-r:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("a seleção não terminou")
	}
	return resultadoDaSelecao{}
}

func TestX11Monitores(t *testing.T) {
	conexaoDeTeste(t)
	ms := listarMonitores()
	for i, m := range ms {
		t.Logf("monitor %d: %s, %d×%d em %d,%d", i, m.Rotulo(), m.Largura, m.Altura, m.Esquerda, m.Topo)
	}
	if len(ms) == 0 || !ms[0].Principal {
		t.Fatalf("monitores: %+v", ms)
	}
	if quer, _ := strconv.Atoi(os.Getenv("GRAVAR_TELA_MONITORES")); quer > 0 && len(ms) != quer {
		t.Fatalf("achou %d monitores, o Xvfb tem %d", len(ms), quer)
	}
}

func TestX11Contagem(t *testing.T) {
	X := conexaoDeTeste(t)
	if os.Getenv("GRAVAR_TELA_COMPOSITOR") != "" {
		// O workflow liga um compositor: a contagem tem de ir pelo caminho
		// transparente (visual de 32 bits), e não pelo da foto.
		s, err := abrirX()
		if err != nil {
			t.Fatal(err)
		}
		_, argb := s.visualARGB()
		comp := s.temCompositor()
		s.fechar()
		if !argb || !comp {
			t.Fatalf("compositor %v, visual de 32 bits %v", comp, argb)
		}
	}
	comeco := time.Now()
	mostrarContagem(1, 0, &Area{0.1, 0.1, 0.3, 0.3})
	if d := time.Since(comeco); d < time.Second || d > 5*time.Second {
		t.Errorf("a contagem de 1 s levou %v", d)
	}
	if n := janelasDoGravarTela(t, X); n != 0 {
		t.Errorf("sobraram %d janelas da contagem", n)
	}
}

func TestX11SelecaoArrastando(t *testing.T) {
	X := conexaoDeTeste(t)
	if xtest.Init(X) != nil {
		t.Skip("sem XTEST")
	}
	m := listarMonitores()[0]
	r := selecionarAoFundo()
	esperarSelecao(t, X)
	x0, y0 := m.Esquerda+100, m.Topo+100
	falso(t, X, xproto.MotionNotify, 0, x0, y0)
	falso(t, X, xproto.ButtonPress, 1, x0, y0)
	falso(t, X, xproto.MotionNotify, 0, x0+250, y0+150)
	falso(t, X, xproto.MotionNotify, 0, x0+500, y0+400)
	falso(t, X, xproto.ButtonRelease, 1, x0+500, y0+400)
	v := esperarResultado(t, r)
	quer := Area{100 / float64(m.Largura), 100 / float64(m.Altura), 500 / float64(m.Largura), 400 / float64(m.Altura)}
	if !v.ok || v.tela != 0 || !perto(v.area, quer) {
		t.Fatalf("seleção %+v, queria tela 0 e %+v", v, quer)
	}
	if n := janelasDoGravarTela(t, X); n != 0 {
		t.Errorf("sobraram %d janelas da seleção", n)
	}
}

func TestX11SelecaoEsc(t *testing.T) {
	X := conexaoDeTeste(t)
	if xtest.Init(X) != nil {
		t.Skip("sem XTEST")
	}
	s, err := abrirX()
	if err != nil {
		t.Fatal(err)
	}
	esc := s.teclaDoEsc()
	s.fechar()
	r := selecionarAoFundo()
	esperarSelecao(t, X)
	falso(t, X, xproto.KeyPress, byte(esc), 0, 0)
	falso(t, X, xproto.KeyRelease, byte(esc), 0, 0)
	if v := esperarResultado(t, r); v.ok {
		t.Fatalf("o Esc não cancelou: %+v", v)
	}
}

// Um clique sem arrastar escolhe a janela sob o mouse. Precisa de um
// gerenciador de janelas (a lista _NET_CLIENT_LIST); sem ele, é pulado.
func TestX11SelecaoCliqueNaJanela(t *testing.T) {
	X := conexaoDeTeste(t)
	if xtest.Init(X) != nil {
		t.Skip("sem XTEST")
	}
	tela := xproto.Setup(X).DefaultScreen(X)
	j, _ := xproto.NewWindowId(X)
	xproto.CreateWindow(X, tela.RootDepth, j, tela.Root, 300, 200, 500, 300, 0, xproto.WindowClassInputOutput,
		tela.RootVisual, xproto.CwBackPixel, []uint32{0x336699})
	nome := "janela de teste"
	xproto.ChangeProperty(X, xproto.PropModeReplace, j, xproto.AtomWmName, xproto.AtomString, 8, uint32(len(nome)), []byte(nome))
	xproto.MapWindow(X, j)
	defer xproto.DestroyWindow(X, j)

	s, err := abrirX()
	if err != nil {
		t.Fatal(err)
	}
	limite := time.Now().Add(5 * time.Second)
	gerenciada := false
	for !gerenciada && time.Now().Before(limite) {
		for _, w := range s.prop32(s.raiz, "_NET_CLIENT_LIST") {
			gerenciada = gerenciada || xproto.Window(w) == j
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.fechar()
	if !gerenciada {
		t.Skip("sem gerenciador de janelas")
	}
	time.Sleep(300 * time.Millisecond)
	pos, err := xproto.TranslateCoordinates(X, j, tela.Root, 0, 0).Reply()
	if err != nil {
		t.Fatal(err)
	}
	cliente := caixa{int(pos.DstX), int(pos.DstY), int(pos.DstX) + 500, int(pos.DstY) + 300}

	r := selecionarAoFundo()
	esperarSelecao(t, X)
	cx, cy := (cliente.X0+cliente.X1)/2, (cliente.Y0+cliente.Y1)/2
	falso(t, X, xproto.MotionNotify, 0, cx, cy)
	falso(t, X, xproto.ButtonPress, 1, cx, cy)
	falso(t, X, xproto.ButtonRelease, 1, cx, cy)
	v := esperarResultado(t, r)
	if !v.ok {
		t.Fatal("o clique não escolheu nada")
	}
	m := listarMonitores()[v.tela]
	escolhida := caixa{
		m.Esquerda + int(math.Round(v.area.X*float64(m.Largura))), m.Topo + int(math.Round(v.area.Y*float64(m.Altura))),
		m.Esquerda + int(math.Round((v.area.X+v.area.L)*float64(m.Largura))), m.Topo + int(math.Round((v.area.Y+v.area.A)*float64(m.Altura))),
	}
	t.Logf("janela %+v, escolhida %+v", cliente, escolhida)
	if !cliente.dentroDe(escolhida) || escolhida.X1-escolhida.X0 > 500+100 || escolhida.Y1-escolhida.Y0 > 300+100 {
		t.Fatalf("o clique escolheu %+v, e a janela é %+v (com a moldura)", escolhida, cliente)
	}
}

func perto(a, b Area) bool {
	const e = 0.002
	return math.Abs(a.X-b.X) < e && math.Abs(a.Y-b.Y) < e && math.Abs(a.L-b.L) < e && math.Abs(a.A-b.A) < e
}
