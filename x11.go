package main

// As contas do Linux que não dependem do Linux: a sessão (X11 ou Wayland), os
// argumentos do ffmpeg, a leitura do xrandr e do EDID, a pasta dos vídeos, a
// janela sob o mouse e a área em frações do monitor. Ficam num arquivo sem
// sufixo de sistema para os testes rodarem em qualquer computador; quem as usa
// é o plataforma_linux.go, o monitores_linux.go e o selecao_linux.go.

import (
	"bufio"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// avisoDoWayland é o texto do alerta quando a sessão é Wayland: o x11grab só
// enxerga as janelas que rodam pelo XWayland, e o resto da tela sai preto.
const avisoDoWayland = "Esta versão do Gravar Tela grava a tela em sessões X11 (Xorg), e a sua sessão é Wayland. " +
	"No Wayland o sistema não deixa um programa capturar a tela desse jeito: o vídeo sairia preto.\n\n" +
	"Para gravar: encerre a sessão e, na tela de login, clique no seu nome e depois na engrenagem no canto " +
	"de baixo à direita. Escolha \"Ubuntu em Xorg\" (ou \"GNOME em Xorg\") e entre de novo.\n\n" +
	"A gravação no Wayland vem numa próxima versão."

// sessaoWayland: a sessão gráfica é Wayland? Vale o XDG_SESSION_TYPE; sem ele
// (aberto de um terminal fora da sessão), o WAYLAND_DISPLAY: a sessão X pura
// não tem esse.
func sessaoWayland(getenv func(string) string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv("XDG_SESSION_TYPE"))) {
	case "wayland":
		return true
	case "x11":
		return false
	}
	return getenv("WAYLAND_DISPLAY") != ""
}

// argsDoX11grab: a entrada do ffmpeg para um monitor, pela posição dele na
// tela do X (que soma todos os monitores): ":0+1920,0".
func argsDoX11grab(display string, m Monitor) []string {
	if display == "" {
		display = ":0"
	}
	return []string{"-thread_queue_size", "512", "-f", "x11grab", "-framerate", "30", "-draw_mouse", "1",
		"-video_size", fmt.Sprintf("%dx%d", m.Largura, m.Altura),
		"-i", fmt.Sprintf("%s+%d,%d", display, m.Esquerda, m.Topo)}
}

// argsDoMicrofonePulse: o microfone padrão do sistema, pelo PulseAudio (no
// PipeWire, pelo pipewire-pulse, que vem instalado nas distribuições atuais).
func argsDoMicrofonePulse() []string {
	return []string{"-thread_queue_size", "1024", "-f", "pulse", "-i", "default"}
}

// argsDaCameraV4L2: a webcam no formato que ela já usa (sem forçar tamanho,
// que nem toda câmera aceita); o círculo do vídeo é pequeno.
func argsDaCameraV4L2(dispositivo string) []string {
	return []string{"-thread_queue_size", "512", "-f", "v4l2", "-i", dispositivo}
}

// temMicrofoneNoPactl: na saída de "pactl list short sources", há alguma
// entrada que não seja o "monitor" de uma saída de som (o que toca no alto-
// falante não é microfone)?
func temMicrofoneNoPactl(saida string) bool {
	for _, l := range strings.Split(saida, "\n") {
		campos := strings.Fields(l)
		if len(campos) >= 2 && !strings.HasSuffix(campos[1], ".monitor") {
			return true
		}
	}
	return false
}

// cameraV4L2 é uma entrada de /sys/class/video4linux.
type cameraV4L2 struct {
	Dispositivo string // /dev/video0
	Nome        string // o que está em .../name
	Indice      int    // o que está em .../index: 0 é a imagem; 1, os metadados
}

// escolherCamera: a primeira câmera de verdade (índice 0, sem as virtuais do
// v4l2loopback e do OBS), na ordem dos números.
func escolherCamera(cs []cameraV4L2) string {
	numero := func(d string) int {
		n, _ := strconv.Atoi(strings.TrimPrefix(filepath.Base(d), "video"))
		return n
	}
	sort.SliceStable(cs, func(i, j int) bool { return numero(cs[i].Dispositivo) < numero(cs[j].Dispositivo) })
	for _, c := range cs {
		nome := strings.ToLower(c.Nome)
		virtual := strings.Contains(nome, "loopback") || strings.Contains(nome, "dummy") ||
			strings.Contains(nome, "virtual") || strings.Contains(nome, "obs")
		if c.Indice == 0 && !virtual {
			return c.Dispositivo
		}
	}
	return ""
}

// monitorDoXrandr é uma linha do "xrandr --listmonitors".
var monitorDoXrandr = regexp.MustCompile(`^\s*\d+:\s+([+*]*)(\S+)\s+(\d+)/\d+x(\d+)/\d+([+-]\d+)([+-]\d+)(?:\s+(\S+))?`)

// monitorX é um monitor como o X informa, antes de ganhar o nome do menu.
type monitorX struct {
	Conector        string // eDP-1, HDMI-1, DP-2
	Modelo          string // do EDID, quando houver
	Largura, Altura int
	Esquerda, Topo  int
	Principal       bool
}

// lerXrandr lê a saída do "xrandr --listmonitors":
//
//	Monitors: 2
//	 0: +*eDP-1 1920/344x1080/194+0+0  eDP-1
//	 1: +HDMI-1 2560/597x1440/336+1920+0  HDMI-1
func lerXrandr(saida string) []monitorX {
	var ms []monitorX
	s := bufio.NewScanner(strings.NewReader(saida))
	for s.Scan() {
		m := monitorDoXrandr.FindStringSubmatch(s.Text())
		if m == nil {
			continue
		}
		w, _ := strconv.Atoi(m[3])
		h, _ := strconv.Atoi(m[4])
		x, _ := strconv.Atoi(m[5])
		y, _ := strconv.Atoi(m[6])
		conector := m[2]
		if m[7] != "" && m[7] != "none" {
			conector = m[7]
		}
		ms = append(ms, monitorX{Conector: conector, Largura: w, Altura: h, Esquerda: x, Topo: y,
			Principal: strings.Contains(m[1], "*")})
	}
	return ms
}

// modeloDoEDID: o nome do monitor gravado nele (o descritor 0xFC do EDID),
// como "DELL U2720Q". Vazio quando não há.
func modeloDoEDID(edid []byte) string {
	if len(edid) < 128 {
		return ""
	}
	for d := 54; d+18 <= 126; d += 18 {
		b := edid[d : d+18]
		if b[0] == 0 && b[1] == 0 && b[2] == 0 && b[3] == 0xFC {
			nome := string(b[5:18])
			if i := strings.IndexByte(nome, '\n'); i >= 0 {
				nome = nome[:i]
			}
			return strings.TrimSpace(nome)
		}
	}
	return ""
}

// telaEmbutida: o conector da tela do próprio notebook.
func telaEmbutida(conector string) bool {
	c := strings.ToLower(conector)
	return strings.HasPrefix(c, "edp") || strings.HasPrefix(c, "lvds") || strings.HasPrefix(c, "dsi")
}

// monitoresDoX ordena como nas outras plataformas (o principal primeiro, os
// outros da esquerda para a direita) e dá o nome do menu: "Tela do notebook",
// o modelo do EDID ou "Monitor N · L×A (conector)".
func monitoresDoX(xs []monitorX) []Monitor {
	xs = append([]monitorX(nil), xs...)
	sort.SliceStable(xs, func(i, j int) bool {
		if xs[i].Principal != xs[j].Principal {
			return xs[i].Principal
		}
		if xs[i].Esquerda != xs[j].Esquerda {
			return xs[i].Esquerda < xs[j].Esquerda
		}
		return xs[i].Topo < xs[j].Topo
	})
	temPrincipal := false
	for _, x := range xs {
		temPrincipal = temPrincipal || x.Principal
	}
	ms := make([]Monitor, 0, len(xs))
	for i, x := range xs {
		tamanho := fmt.Sprintf("%d×%d", x.Largura, x.Altura)
		var nome string
		switch {
		case telaEmbutida(x.Conector):
			nome = "Tela do notebook · " + tamanho
		case x.Modelo != "":
			nome = "Monitor " + x.Modelo + " · " + tamanho
		case x.Conector != "":
			nome = fmt.Sprintf("Monitor %d · %s (%s)", i+1, tamanho, x.Conector)
		default:
			nome = fmt.Sprintf("Monitor %d · %s", i+1, tamanho)
		}
		ms = append(ms, Monitor{
			Nome: nome, Largura: x.Largura, Altura: x.Altura, Esquerda: x.Esquerda, Topo: x.Topo,
			// Sem monitor principal marcado (Xvfb, alguns acessos remotos),
			// o da esquerda faz esse papel.
			Principal: x.Principal || (!temPrincipal && i == 0),
			Embuti:    telaEmbutida(x.Conector),
			ID:        uint32(x.Esquerda)*7919 + uint32(x.Topo),
		})
	}
	return ms
}

// pastaDeVideosDoXDG lê a linha XDG_VIDEOS_DIR do ~/.config/user-dirs.dirs
// (a pasta "Vídeos" no idioma do sistema). Vazio quando não há, ou quando ela
// aponta para a própria pasta pessoal (o jeito de desligar a pasta).
func pastaDeVideosDoXDG(conteudo, home string) string {
	for _, l := range strings.Split(conteudo, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "XDG_VIDEOS_DIR=") {
			continue
		}
		v := strings.Trim(strings.TrimPrefix(l, "XDG_VIDEOS_DIR="), `"`)
		v = strings.ReplaceAll(v, "$HOME", home)
		if !filepath.IsAbs(v) || filepath.Clean(v) == filepath.Clean(home) {
			return ""
		}
		return filepath.Clean(v)
	}
	return ""
}

// escalaDoXft: a escala da tela pelo Xft.dpi dos recursos do X (o GNOME e o
// KDE gravam 192 em 200%). 1 quando não há.
func escalaDoXft(recursos string) float64 {
	for _, l := range strings.Split(recursos, "\n") {
		chave, valor, ok := strings.Cut(l, ":")
		if !ok || strings.TrimSpace(chave) != "Xft.dpi" {
			continue
		}
		if dpi, err := strconv.ParseFloat(strings.TrimSpace(valor), 64); err == nil && dpi >= 96 {
			return dpi / 96
		}
	}
	return 1
}

// caixa é um retângulo em pixels da tela do X: x0 e y0 entram, x1 e y1 não.
type caixa struct{ X0, Y0, X1, Y1 int }

func (c caixa) vazia() bool       { return c.X1 <= c.X0 || c.Y1 <= c.Y0 }
func (c caixa) tem(x, y int) bool { return x >= c.X0 && x < c.X1 && y >= c.Y0 && y < c.Y1 }
func (c caixa) dentroDe(o caixa) bool {
	return o.X0 <= c.X0 && o.Y0 <= c.Y0 && o.X1 >= c.X1 && o.Y1 >= c.Y1
}

func (c caixa) cortar(o caixa) caixa {
	return caixa{max(c.X0, o.X0), max(c.Y0, o.Y0), min(c.X1, o.X1), min(c.Y1, o.Y1)}
}

// juntar: a menor caixa que cobre as duas (a vazia não conta).
func (c caixa) juntar(o caixa) caixa {
	if c.vazia() {
		return o
	}
	if o.vazia() {
		return c
	}
	return caixa{min(c.X0, o.X0), min(c.Y0, o.Y0), max(c.X1, o.X1), max(c.Y1, o.Y1)}
}

func caixaDoMonitor(m Monitor) caixa {
	return caixa{m.Esquerda, m.Topo, m.Esquerda + m.Largura, m.Topo + m.Altura}
}

// janelaDeApp: uma janela aberta e o programa dono dela (o _NET_WM_PID).
type janelaDeApp struct {
	Caixa caixa
	App   uint32
}

// tirarPecas: janela inteira dentro de outra do mesmo programa é peça dela
// (uma caixa de diálogo, um painel solto): vale a de fora. A ordem, da da
// frente para a de trás, é mantida.
func tirarPecas(js []janelaDeApp) []caixa {
	var r []caixa
	for _, j := range js {
		peca := false
		for _, o := range js {
			if j.App != 0 && o.App == j.App && o.Caixa != j.Caixa && j.Caixa.dentroDe(o.Caixa) {
				peca = true
				break
			}
		}
		if !peca {
			r = append(r, j.Caixa)
		}
	}
	return r
}

// destaqueNoPonto: o que fica sob o mouse, a janela da frente ou, fora das
// janelas, o monitor; sempre cortado no monitor do mouse.
func destaqueNoPonto(janelas []caixa, ms []Monitor, x, y int) (caixa, bool) {
	var d caixa
	achou := false
	for _, j := range janelas {
		if j.tem(x, y) {
			d, achou = j, true
			break
		}
	}
	for _, m := range ms {
		r := caixaDoMonitor(m)
		if !r.tem(x, y) {
			continue
		}
		if !achou {
			return r, true
		}
		return d.cortar(r), true
	}
	return d, achou
}

// areaNoMonitor: o monitor onde fica o meio do retângulo e o pedaço dele que
// cabe nesse monitor, em frações (como as outras plataformas devolvem).
func areaNoMonitor(ms []Monitor, c caixa) (int, Area, bool) {
	if len(ms) == 0 || c.vazia() {
		return 0, Area{}, false
	}
	cx, cy := (c.X0+c.X1)/2, (c.Y0+c.Y1)/2
	tela := 0
	for i, m := range ms {
		if caixaDoMonitor(m).tem(cx, cy) {
			tela = i
		}
	}
	m := ms[tela]
	r := c.cortar(caixaDoMonitor(m))
	if r.vazia() {
		return 0, Area{}, false
	}
	w, h := float64(m.Largura), float64(m.Altura)
	a := Area{
		X: float64(r.X0-m.Esquerda) / w, Y: float64(r.Y0-m.Topo) / h,
		L: float64(r.X1-r.X0) / w, A: float64(r.Y1-r.Y0) / h,
	}
	if !areaValida(a) {
		return 0, Area{}, false
	}
	return tela, a, true
}
