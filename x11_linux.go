package main

// O pedaço comum da contagem e da seleção no Linux: a conversa com o X11 em
// Go puro (github.com/jezek/xgb), sem cgo. As janelas são override-redirect
// (o gerenciador de janelas não põe moldura nem mexe nelas) e o conteúdo
// mora num pixmap que é o fundo da janela: o próprio X repinta quando algo
// passa por cima, sem piscar.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xproto"
)

// sessaoX é uma conexão com o X e o que a contagem e a seleção precisam dela.
type sessaoX struct {
	X       *xgb.Conn
	tela    *xproto.ScreenInfo
	raiz    xproto.Window
	maximo  int // bytes de imagem por pedido (o X recusa pedido maior)
	atomos  map[string]xproto.Atom
	comForm bool // a extensão SHAPE, para o clique atravessar a contagem
	errou   bool // já registrou um erro do X
}

func abrirX() (*sessaoX, error) {
	X, err := xgb.NewConn()
	if err != nil {
		return nil, err
	}
	setup := xproto.Setup(X)
	tela := setup.DefaultScreen(X)
	if setup.ImageByteOrder != xproto.ImageOrderLSBFirst {
		X.Close()
		return nil, errors.New("o X usa a ordem de bytes MSB, que o Gravar Tela não desenha")
	}
	s := &sessaoX{X: X, tela: tela, raiz: tela.Root, atomos: map[string]xproto.Atom{}}
	// O tamanho do pedido vem em palavras de 4 bytes; 64 bytes de folga para
	// o cabeçalho do PutImage.
	s.maximo = int(setup.MaximumRequestLength)*4 - 64
	s.comForm = shape.Init(X) == nil
	return s, nil
}

// fechar espera o X apagar as janelas (o vídeo não pode pegar a contagem
// sumindo) e fecha a conexão.
func (s *sessaoX) fechar() {
	s.X.Sync()
	s.X.Close()
}

// descartarEventos tira da fila o que chegou sem ninguém esperar (a fila
// cheia travaria a conexão). O primeiro erro do X vai para o registro.
func (s *sessaoX) descartarEventos(onde string) {
	for {
		ev, err := s.X.PollForEvent()
		if ev == nil && err == nil {
			return
		}
		if err != nil && !s.errou {
			s.errou = true
			registrar(fmt.Sprintf("%s: erro do X: %v", onde, err))
		}
	}
}

func (s *sessaoX) atomo(nome string) xproto.Atom {
	if a, ok := s.atomos[nome]; ok {
		return a
	}
	r, err := xproto.InternAtom(s.X, false, uint16(len(nome)), nome).Reply()
	if err != nil || r == nil {
		return 0
	}
	s.atomos[nome] = r.Atom
	return r.Atom
}

// prop32 lê uma propriedade de valores de 32 bits (janelas, átomos, números).
func (s *sessaoX) prop32(j xproto.Window, nome string) []uint32 {
	a := s.atomo(nome)
	if a == 0 {
		return nil
	}
	r, err := xproto.GetProperty(s.X, false, j, a, xproto.GetPropertyTypeAny, 0, 1<<16).Reply()
	if err != nil || r == nil || r.Format != 32 {
		return nil
	}
	v := make([]uint32, 0, len(r.Value)/4)
	for i := 0; i+4 <= len(r.Value); i += 4 {
		v = append(v, xgb.Get32(r.Value[i:]))
	}
	return v
}

// texto lê uma propriedade de texto (como os recursos do X).
func (s *sessaoX) texto(j xproto.Window, nome string) string {
	a := s.atomo(nome)
	if a == 0 {
		return ""
	}
	r, err := xproto.GetProperty(s.X, false, j, a, xproto.GetPropertyTypeAny, 0, 1<<16).Reply()
	if err != nil || r == nil || r.Format != 8 {
		return ""
	}
	return string(r.Value)
}

// escala: 1 = 96 dpi, pelo Xft.dpi que o GNOME e o KDE gravam na tela.
func (s *sessaoX) escala() float64 {
	return escalaDoXft(s.texto(s.raiz, "RESOURCE_MANAGER"))
}

// temCompositor: há um compositor (a transparência por pixel funciona)?
func (s *sessaoX) temCompositor() bool {
	r, err := xproto.GetSelectionOwner(s.X, s.atomo(fmt.Sprintf("_NET_WM_CM_S%d", s.X.DefaultScreen))).Reply()
	return err == nil && r != nil && r.Owner != 0
}

// visualARGB: o visual de 32 bits com alfa, quando o X tem.
func (s *sessaoX) visualARGB() (xproto.Visualid, bool) {
	for _, d := range s.tela.AllowedDepths {
		if d.Depth != 32 {
			continue
		}
		for _, v := range d.Visuals {
			if v.Class == xproto.VisualClassTrueColor && v.RedMask == 0xff0000 && v.GreenMask == 0xff00 && v.BlueMask == 0xff {
				return v.VisualId, true
			}
		}
	}
	return 0, false
}

// raizEm32Bits: a tela comum é de 24 bits guardados em 4 bytes por pixel
// (azul, verde, vermelho, sobra)? É o caso de qualquer placa atual.
func (s *sessaoX) raizEm32Bits() bool {
	if s.tela.RootDepth != 24 && s.tela.RootDepth != 32 {
		return false
	}
	for _, f := range xproto.Setup(s.X).PixmapFormats {
		if f.Depth == s.tela.RootDepth {
			return f.BitsPerPixel == 32
		}
	}
	return false
}

// janelaX é uma janela com o conteúdo num pixmap de fundo.
type janelaX struct {
	s           *sessaoX
	id          xproto.Window
	fundo       xproto.Pixmap
	gc          xproto.Gcontext
	profundid   byte
	largura, al int
}

// criarJanela abre uma janela override-redirect. argb: com o visual de 32
// bits (transparência por pixel, só com compositor). eventos: o que a janela
// quer receber (0 = nada). cursor: 0 = o de sempre. comImagem: o conteúdo é
// uma imagem (o pixmap de fundo); sem ela, a janela é de uma cor só.
func (s *sessaoX) criarJanela(x, y, w, h int, argb bool, eventos uint32, cursor xproto.Cursor, comImagem bool) (*janelaX, error) {
	profundidade, visual := s.tela.RootDepth, s.tela.RootVisual
	var mapa xproto.Colormap
	if argb {
		v, ok := s.visualARGB()
		if !ok {
			return nil, errors.New("sem visual de 32 bits")
		}
		profundidade, visual = 32, v
		var err error
		if mapa, err = xproto.NewColormapId(s.X); err != nil {
			return nil, err
		}
		xproto.CreateColormap(s.X, xproto.ColormapAllocNone, mapa, s.raiz, visual)
	}
	j := &janelaX{s: s, profundid: profundidade, largura: w, al: h}
	var err error
	if j.id, err = xproto.NewWindowId(s.X); err != nil {
		return nil, err
	}
	mascara := uint32(xproto.CwBackPixel | xproto.CwBorderPixel | xproto.CwOverrideRedirect | xproto.CwEventMask)
	valores := []uint32{0, 0, 1, eventos}
	if argb {
		mascara |= xproto.CwColormap
		valores = append(valores, uint32(mapa))
	}
	if cursor != 0 {
		mascara |= xproto.CwCursor
		valores = append(valores, uint32(cursor))
	}
	if err := xproto.CreateWindowChecked(s.X, profundidade, j.id, s.raiz, int16(x), int16(y), uint16(w), uint16(h), 0,
		xproto.WindowClassInputOutput, visual, mascara, valores).Check(); err != nil {
		return nil, err
	}
	if comImagem {
		if j.fundo, err = xproto.NewPixmapId(s.X); err != nil {
			return nil, err
		}
		if j.gc, err = xproto.NewGcontextId(s.X); err != nil {
			return nil, err
		}
		if err := xproto.CreatePixmapChecked(s.X, profundidade, j.fundo, xproto.Drawable(j.id), uint16(w), uint16(h)).Check(); err != nil {
			xproto.DestroyWindow(s.X, j.id)
			return nil, err
		}
		xproto.CreateGC(s.X, j.gc, xproto.Drawable(j.fundo), 0, nil)
		xproto.ChangeWindowAttributes(s.X, j.id, xproto.CwBackPixmap, []uint32{uint32(j.fundo)})
	}
	// O nome e a classe, para quem for investigar (xprop, xwininfo), e o
	// pedido para o compositor não desligar a composição por causa dela.
	nome := "Gravar Tela"
	xproto.ChangeProperty(s.X, xproto.PropModeReplace, j.id, xproto.AtomWmName, xproto.AtomString, 8, uint32(len(nome)), []byte(nome))
	classe := "gravar-tela\x00Gravar Tela\x00"
	xproto.ChangeProperty(s.X, xproto.PropModeReplace, j.id, xproto.AtomWmClass, xproto.AtomString, 8, uint32(len(classe)), []byte(classe))
	if a := s.atomo("_NET_WM_BYPASS_COMPOSITOR"); a != 0 {
		v := make([]byte, 4)
		xgb.Put32(v, 2)
		xproto.ChangeProperty(s.X, xproto.PropModeReplace, j.id, a, xproto.AtomCardinal, 32, 1, v)
	}
	return j, nil
}

// deixarOMousePassar: a janela não pega clique nem movimento (a região de
// entrada vazia, pela extensão SHAPE).
func (j *janelaX) deixarOMousePassar() {
	if j.s.comForm {
		shape.Rectangles(j.s.X, shape.SoSet, shape.SkInput, xproto.ClipOrderingUnsorted, j.id, 0, 0, nil)
	}
}

func (j *janelaX) mostrar() {
	xproto.MapWindow(j.s.X, j.id)
	xproto.ConfigureWindow(j.s.X, j.id, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
}

func (j *janelaX) destruir() {
	xproto.DestroyWindow(j.s.X, j.id)
	if j.fundo != 0 {
		xproto.FreePixmap(j.s.X, j.fundo)
		xproto.FreeGC(j.s.X, j.gc)
	}
}

// pintar: a janela inteira de uma cor (no visual de 32 bits, o alfa vai no
// byte de cima, com a cor já multiplicada por ele).
func (j *janelaX) pintar(pixel uint32) {
	xproto.ChangeWindowAttributes(j.s.X, j.id, xproto.CwBackPixel, []uint32{pixel})
	xproto.ClearArea(j.s.X, false, j.id, 0, 0, 0, 0)
}

// desenhar copia um pedaço da imagem (4 bytes por pixel, azul, verde,
// vermelho, alfa, linha a linha com `passo` bytes) para o fundo da janela,
// na posição (x, y), e manda o X repintar esse pedaço.
func (j *janelaX) desenhar(img []byte, passo int, r caixa) {
	if j.fundo == 0 {
		return
	}
	r = r.cortar(caixa{0, 0, j.largura, j.al})
	if r.vazia() {
		return
	}
	w := r.X1 - r.X0
	linhas := max(1, j.s.maximo/(w*4))
	buf := make([]byte, 0, min(linhas, r.Y1-r.Y0)*w*4)
	for y := r.Y0; y < r.Y1; y += linhas {
		n := min(linhas, r.Y1-y)
		buf = buf[:0]
		for k := 0; k < n; k++ {
			i := (y+k)*passo + r.X0*4
			buf = append(buf, img[i:i+w*4]...)
		}
		xproto.PutImage(j.s.X, xproto.ImageFormatZPixmap, xproto.Drawable(j.fundo), j.gc,
			uint16(w), uint16(n), int16(r.X0), int16(y), 0, j.profundid, buf)
	}
	xproto.ClearArea(j.s.X, false, j.id, int16(r.X0), int16(r.Y0), uint16(w), uint16(r.Y1-r.Y0))
}

// capturar lê um pedaço da tela como está agora (4 bytes por pixel, azul,
// verde, vermelho, sobra), em faixas para não estourar o tamanho da resposta.
func (s *sessaoX) capturar(r caixa) ([]byte, error) {
	w, h := r.X1-r.X0, r.Y1-r.Y0
	img := make([]byte, 0, w*h*4)
	linhas := max(1, (4<<20)/(w*4))
	for y := r.Y0; y < r.Y1; y += linhas {
		n := min(linhas, r.Y1-y)
		rep, err := xproto.GetImage(s.X, xproto.ImageFormatZPixmap, xproto.Drawable(s.raiz),
			int16(r.X0), int16(y), uint16(w), uint16(n), 0xffffffff).Reply()
		if err != nil {
			return nil, err
		}
		if len(rep.Data) < w*n*4 {
			return nil, fmt.Errorf("a captura veio com %d bytes, esperava %d", len(rep.Data), w*n*4)
		}
		img = append(img, rep.Data[:w*n*4]...)
	}
	return img, nil
}

// teclaDoEsc: o código da tecla Esc no teclado atual (9 em quase todos).
func (s *sessaoX) teclaDoEsc() xproto.Keycode {
	setup := xproto.Setup(s.X)
	n := byte(setup.MaxKeycode-setup.MinKeycode) + 1
	r, err := xproto.GetKeyboardMapping(s.X, setup.MinKeycode, n).Reply()
	if err == nil && r != nil && r.KeysymsPerKeycode > 0 {
		por := int(r.KeysymsPerKeycode)
		for i, k := range r.Keysyms {
			if k == 0xff1b { // XK_Escape
				return setup.MinKeycode + xproto.Keycode(i/por)
			}
		}
	}
	return 9
}

// cursorEmCruz: o cursor de mira da fonte de cursores do X (XC_crosshair).
func (s *sessaoX) cursorEmCruz() xproto.Cursor {
	fonte, err := xproto.NewFontId(s.X)
	if err != nil {
		return 0
	}
	if xproto.OpenFontChecked(s.X, fonte, 6, "cursor").Check() != nil {
		return 0
	}
	defer xproto.CloseFont(s.X, fonte)
	c, err := xproto.NewCursorId(s.X)
	if err != nil {
		return 0
	}
	if xproto.CreateGlyphCursorChecked(s.X, c, fonte, fonte, 34, 35, 0, 0, 0, 0xffff, 0xffff, 0xffff).Check() != nil {
		return 0
	}
	return c
}

// nomeDoAtomo, para os nomes dos monitores.
func (s *sessaoX) nomeDoAtomo(a xproto.Atom) string {
	r, err := xproto.GetAtomName(s.X, a).Reply()
	if err != nil || r == nil {
		return ""
	}
	return strings.TrimSpace(r.Name)
}
