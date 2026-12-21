package main

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestSessaoWayland(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		quer bool
	}{
		{map[string]string{"XDG_SESSION_TYPE": "wayland", "DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, true},
		{map[string]string{"XDG_SESSION_TYPE": "Wayland"}, true},
		{map[string]string{"XDG_SESSION_TYPE": "x11", "DISPLAY": ":0"}, false},
		{map[string]string{"XDG_SESSION_TYPE": "x11", "WAYLAND_DISPLAY": "wayland-1"}, false}, // compositor aninhado numa sessão X
		{map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, true},            // terminal fora da sessão
		{map[string]string{"DISPLAY": ":99"}, false},                                          // Xvfb
		{map[string]string{"XDG_SESSION_TYPE": "tty", "DISPLAY": ":0"}, false},
	} {
		if got := sessaoWayland(func(k string) string { return c.env[k] }); got != c.quer {
			t.Errorf("%v: %v, queria %v", c.env, got, c.quer)
		}
	}
	if !strings.Contains(avisoDoWayland, "Xorg") || !strings.Contains(avisoDoWayland, "Wayland") {
		t.Error("o aviso precisa dizer o que fazer")
	}
}

func TestArgsDoFfmpegNoLinux(t *testing.T) {
	m := Monitor{Largura: 2560, Altura: 1440, Esquerda: 1920, Topo: 0}
	got := strings.Join(argsDoX11grab(":1", m), " ")
	quer := "-thread_queue_size 512 -f x11grab -framerate 30 -draw_mouse 1 -video_size 2560x1440 -i :1+1920,0"
	if got != quer {
		t.Errorf("x11grab:\n %s\nqueria\n %s", got, quer)
	}
	if got := argsDoX11grab("", Monitor{Largura: 800, Altura: 600}); got[len(got)-1] != ":0+0,0" {
		t.Errorf("sem DISPLAY: %v", got)
	}
	if got := strings.Join(argsDoMicrofonePulse(), " "); got != "-thread_queue_size 1024 -f pulse -i default" {
		t.Errorf("pulse: %s", got)
	}
	if got := strings.Join(argsDaCameraV4L2("/dev/video2"), " "); got != "-thread_queue_size 512 -f v4l2 -i /dev/video2" {
		t.Errorf("v4l2: %s", got)
	}
}

func TestMicrofoneNoPactl(t *testing.T) {
	soMonitor := "57\talsa_output.pci-0000_00_1f.3.analog-stereo.monitor\tPipeWire\ts32le 2ch 48000Hz\tSUSPENDED\n"
	if temMicrofoneNoPactl(soMonitor) {
		t.Error("o monitor da saída não é microfone")
	}
	comMic := soMonitor + "58\talsa_input.pci-0000_00_1f.3.analog-stereo\tPipeWire\ts32le 2ch 48000Hz\tSUSPENDED\n"
	if !temMicrofoneNoPactl(comMic) {
		t.Error("não achou o microfone")
	}
	if temMicrofoneNoPactl("") {
		t.Error("vazio não tem microfone")
	}
}

func TestEscolherCamera(t *testing.T) {
	cs := []cameraV4L2{
		{"/dev/video10", "Dummy video device (0x0000)", 0},
		{"/dev/video1", "Integrated Camera: Integrated C", 1},
		{"/dev/video0", "Integrated Camera: Integrated C", 0},
		{"/dev/video2", "Logitech BRIO", 0},
	}
	if got := escolherCamera(cs); got != "/dev/video0" {
		t.Errorf("câmera: %s", got)
	}
	if got := escolherCamera([]cameraV4L2{{"/dev/video0", "OBS Virtual Camera", 0}}); got != "" {
		t.Errorf("a virtual não é webcam: %s", got)
	}
}

func TestLerXrandr(t *testing.T) {
	saida := `Monitors: 3
 0: +*eDP-1 1920/344x1080/194+0+360  eDP-1
 1: +HDMI-1 2560/597x1440/336+1920+0  HDMI-1
 2: DIREITA 1280/339x1024/271+4480+0  none
`
	got := lerXrandr(saida)
	quer := []monitorX{
		{Conector: "eDP-1", Largura: 1920, Altura: 1080, Esquerda: 0, Topo: 360, Principal: true},
		{Conector: "HDMI-1", Largura: 2560, Altura: 1440, Esquerda: 1920, Topo: 0},
		{Conector: "DIREITA", Largura: 1280, Altura: 1024, Esquerda: 4480, Topo: 0},
	}
	if !reflect.DeepEqual(got, quer) {
		t.Fatalf("xrandr:\n%+v\nqueria\n%+v", got, quer)
	}
}

func TestMonitoresDoX(t *testing.T) {
	ms := monitoresDoX([]monitorX{
		{Conector: "HDMI-1", Modelo: "DELL U2720Q", Largura: 3840, Altura: 2160, Esquerda: 1920},
		{Conector: "DP-2", Largura: 1280, Altura: 1024, Esquerda: 5760},
		{Conector: "eDP-1", Largura: 1920, Altura: 1080, Principal: true},
	})
	nomes := []string{ms[0].Rotulo(), ms[1].Rotulo(), ms[2].Rotulo()}
	quer := []string{"Tela do notebook · 1920×1080 (principal)", "Monitor DELL U2720Q · 3840×2160", "Monitor 3 · 1280×1024 (DP-2)"}
	if !reflect.DeepEqual(nomes, quer) {
		t.Errorf("nomes %q", nomes)
	}
	if ms[1].Esquerda != 1920 || ms[2].Esquerda != 5760 {
		t.Errorf("posições %+v", ms)
	}
	// Sem principal (Xvfb): o da esquerda vira o principal.
	ms = monitoresDoX([]monitorX{{Conector: "B", Largura: 100, Altura: 100, Esquerda: 100}, {Conector: "A", Largura: 100, Altura: 100}})
	if !ms[0].Principal || ms[0].Esquerda != 0 || ms[1].Principal {
		t.Errorf("sem principal: %+v", ms)
	}
}

func TestModeloDoEDID(t *testing.T) {
	edid := make([]byte, 128)
	copy(edid, []byte{0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0})
	// Descritor 2 (byte 72): o nome do monitor.
	copy(edid[72:], append([]byte{0, 0, 0, 0xFC, 0}, []byte("DELL U2720Q\n ")...))
	if got := modeloDoEDID(edid); got != "DELL U2720Q" {
		t.Errorf("modelo %q", got)
	}
	if got := modeloDoEDID(edid[:100]); got != "" {
		t.Errorf("EDID curto: %q", got)
	}
}

func TestPastaDeVideosDoXDG(t *testing.T) {
	conteudo := "# gerado pelo xdg-user-dirs-update\nXDG_DESKTOP_DIR=\"$HOME/Área de trabalho\"\nXDG_VIDEOS_DIR=\"$HOME/Vídeos\"\n"
	if got := pastaDeVideosDoXDG(conteudo, "/home/ana"); got != "/home/ana/Vídeos" {
		t.Errorf("pasta %q", got)
	}
	if got := pastaDeVideosDoXDG("XDG_VIDEOS_DIR=\"$HOME/\"\n", "/home/ana"); got != "" {
		t.Errorf("a pasta pessoal desliga: %q", got)
	}
	if got := pastaDeVideosDoXDG("XDG_VIDEOS_DIR=\"/mnt/dados/videos\"", "/home/ana"); got != "/mnt/dados/videos" {
		t.Errorf("caminho absoluto: %q", got)
	}
	if got := pastaDeVideosDoXDG("", "/home/ana"); got != "" {
		t.Errorf("sem o arquivo: %q", got)
	}
}

func TestEscalaDoXft(t *testing.T) {
	if got := escalaDoXft("Xft.antialias:\t1\nXft.dpi:\t192\nXft.hinting:\t1\n"); got != 2 {
		t.Errorf("192 dpi: %v", got)
	}
	if got := escalaDoXft("Xcursor.size: 24\n"); got != 1 {
		t.Errorf("sem Xft.dpi: %v", got)
	}
}

func TestJanelaSobOMouse(t *testing.T) {
	ms := []Monitor{
		{Largura: 1920, Altura: 1080, Principal: true},
		{Largura: 1920, Altura: 1080, Esquerda: 1920},
	}
	editor := janelaDeApp{caixa{100, 100, 1100, 800}, 42}
	dialogo := janelaDeApp{caixa{300, 300, 700, 500}, 42} // dentro do editor, mesmo programa
	navegador := janelaDeApp{caixa{1500, 200, 2500, 900}, 7}
	terminal := janelaDeApp{caixa{350, 350, 650, 450}, 9} // dentro do editor, outro programa
	janelas := tirarPecas([]janelaDeApp{terminal, dialogo, editor, navegador})
	if len(janelas) != 3 || janelas[0] != terminal.Caixa || janelas[1] != editor.Caixa {
		t.Fatalf("peças: %+v", janelas)
	}
	if d, ok := destaqueNoPonto(janelas, ms, 400, 600); !ok || d != editor.Caixa {
		t.Errorf("editor: %+v %v", d, ok)
	}
	if d, _ := destaqueNoPonto(janelas, ms, 400, 400); d != terminal.Caixa {
		t.Errorf("a da frente: %+v", d)
	}
	// O navegador passa para o segundo monitor: fica cortado no do mouse.
	if d, _ := destaqueNoPonto(janelas, ms, 1600, 300); d != (caixa{1500, 200, 1920, 900}) {
		t.Errorf("cortada: %+v", d)
	}
	if d, _ := destaqueNoPonto(janelas, ms, 2600, 1000); d != (caixa{1920, 0, 3840, 1080}) {
		t.Errorf("fora das janelas, o monitor: %+v", d)
	}
}

func TestAreaNoMonitor(t *testing.T) {
	ms := []Monitor{
		{Largura: 1920, Altura: 1080, Principal: true},
		{Largura: 2560, Altura: 1440, Esquerda: 1920},
	}
	tela, a, ok := areaNoMonitor(ms, caixa{480, 270, 1440, 810})
	if !ok || tela != 0 || a != (Area{0.25, 0.25, 0.5, 0.5}) {
		t.Errorf("no principal: %d %+v %v", tela, a, ok)
	}
	// O meio no segundo monitor: só o pedaço que cabe nele.
	tela, a, ok = areaNoMonitor(ms, caixa{1800, 0, 3200, 720})
	if !ok || tela != 1 || a.X != 0 || math.Abs(a.L-0.5) > 1e-9 || a.A != 0.5 {
		t.Errorf("no segundo: %d %+v %v", tela, a, ok)
	}
	if _, _, ok := areaNoMonitor(ms, caixa{10, 10, 12, 12}); ok {
		t.Error("pequena demais")
	}
}
