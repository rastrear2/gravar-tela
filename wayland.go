package main

// As contas da gravação no Wayland que não dependem do Linux: a escolha
// guardada do portal, os argumentos do GStreamer e do ffmpeg, a leitura dos
// fluxos que o portal devolve e o comando de instalação de cada distribuição.
// Ficam num arquivo sem sufixo de sistema para os testes rodarem em qualquer
// computador; quem as usa é o portal_linux.go.
//
// O caminho da imagem no Wayland:
//
//	portal ScreenCast (DBus) ─► nó do PipeWire ─► gst-launch-1.0 (pipewiresrc)
//	   ─► cano ─► ffmpeg (-f rawvideo -i /dev/fd/3) ─► o mesmo filtro e o mesmo
//	   codificador do X11, com a webcam e o microfone de sempre.
//
// O ffmpeg das distribuições não lê o PipeWire: o "pipewiregrab" foi proposto
// na lista do FFmpeg em 2023 e 2024 e não entrou (o configure do FFmpeg, em
// dezembro de 2026, não tem nenhuma opção de PipeWire). Por isso a ponte é o
// GStreamer, que tem o pipewiresrc no pacote do próprio PipeWire.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

// Os tipos de fonte e os modos do cursor do portal ScreenCast
// (org.freedesktop.portal.ScreenCast, versão 6 da documentação).
const (
	fonteMonitor = 1
	fonteJanela  = 2

	cursorEscondido = 1
	cursorEmbutido  = 2
)

// avisoDaAreaNoWayland: por que o item da área fica desligado no Wayland.
const avisoDaAreaNoWayland = "No Wayland, um programa não pode cobrir a tela para você arrastar um retângulo, " +
	"nem saber onde as janelas estão: quem escolhe o que gravar é a janela do próprio sistema. " +
	"Use \"Escolher tela ou janela…\" para gravar só uma janela."

// errCancelado: a pessoa fechou a janela de escolha do sistema.
var errCancelado = errors.New("a escolha da tela foi cancelada; nada foi gravado")

// escolhaDoPortal é o que fica guardado da última escolha no portal: o
// restore_token (que deixa a próxima gravação começar sem perguntar) e, para
// o menu, o que foi escolhido.
type escolhaDoPortal struct {
	Token   string `json:"restore_token"`
	Tipo    uint32 `json:"tipo,omitempty"` // fonteMonitor ou fonteJanela (0: o portal não disse)
	Largura int    `json:"largura,omitempty"`
	Altura  int    `json:"altura,omitempty"`
}

// arquivoDaEscolha: ~/.config/gravar-tela/wayland.json (o XDG_CONFIG_HOME,
// quando definido).
func arquivoDaEscolha(getenv func(string) string, home string) string {
	config := getenv("XDG_CONFIG_HOME")
	if config == "" || !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "gravar-tela", "wayland.json")
}

// lerEscolha: a escolha guardada; nil quando não há (ou o arquivo está
// estragado, que dá no mesmo: o portal pergunta de novo).
func lerEscolha(caminho string) *escolhaDoPortal {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return nil
	}
	var e escolhaDoPortal
	if json.Unmarshal(b, &e) != nil || e.Token == "" {
		return nil
	}
	return &e
}

// gravarEscolha guarda a escolha só para o usuário (o token abre a tela sem
// perguntar). Com e == nil, apaga.
func gravarEscolha(caminho string, e *escolhaDoPortal) error {
	if e == nil || e.Token == "" {
		if err := os.Remove(caminho); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(caminho), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(e, "", "  ")
	temp := caminho + ".novo"
	if err := os.WriteFile(temp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(temp, caminho)
}

// tituloDoPortal: o item do menu, com o que já foi escolhido.
func tituloDoPortal(e *escolhaDoPortal) string {
	if e == nil {
		return "Escolher tela ou janela…"
	}
	tamanho := ""
	if e.Largura > 0 && e.Altura > 0 {
		tamanho = fmt.Sprintf(" de %d × %d", e.Largura, e.Altura)
	}
	switch e.Tipo {
	case fonteMonitor:
		return "Tela inteira" + tamanho + " (clique para escolher de novo)"
	case fonteJanela:
		return "Uma janela" + tamanho + " (clique para escolher de novo)"
	}
	return "Tela escolhida (clique para escolher de novo)"
}

// tiposPedidos: monitor e janela, entre os que o portal oferece (sem a
// propriedade, os dois; o portal ignora o que não tiver).
func tiposPedidos(disponiveis uint32) uint32 {
	if disponiveis == 0 {
		return fonteMonitor | fonteJanela
	}
	if t := disponiveis & (fonteMonitor | fonteJanela); t != 0 {
		return t
	}
	return fonteMonitor
}

// modoDoCursor: o cursor desenhado na imagem, quando o portal oferece; 0
// quando não dá (aí não se pede nada, e vale o padrão do portal).
func modoDoCursor(versao, disponiveis uint32) uint32 {
	if versao >= 2 && disponiveis&cursorEmbutido != 0 {
		return cursorEmbutido
	}
	return 0
}

// fluxoDoPortal é um dos "streams" do Start: o nó do PipeWire e o que o
// portal diz dele.
type fluxoDoPortal struct {
	No              uint32
	Tipo            uint32 // source_type (versão 3)
	Largura, Altura int    // size, no espaço do compositor (pode ser o tamanho lógico)
	X, Y            int    // position (só monitor)
	Serial          uint64 // pipewire-serial (versão 6)
}

// lerFluxos lê o "streams" (a(ua{sv})) do resultado do Start, como o godbus
// entrega: cada fluxo é uma lista [nó, propriedades].
func lerFluxos(v dbus.Variant) []fluxoDoPortal {
	var lista []interface{}
	switch l := v.Value().(type) {
	case [][]interface{}:
		for _, s := range l {
			lista = append(lista, s)
		}
	case []interface{}:
		lista = l
	}
	var fs []fluxoDoPortal
	for _, item := range lista {
		s, ok := item.([]interface{})
		if !ok || len(s) < 2 {
			continue
		}
		no, ok := s[0].(uint32)
		if !ok {
			continue
		}
		f := fluxoDoPortal{No: no}
		props, _ := s[1].(map[string]dbus.Variant)
		if t, ok := props["source_type"]; ok {
			f.Tipo, _ = t.Value().(uint32)
		}
		if t, ok := props["size"]; ok {
			f.Largura, f.Altura = parDeInteiros(t.Value())
		}
		if t, ok := props["position"]; ok {
			f.X, f.Y = parDeInteiros(t.Value())
		}
		if t, ok := props["pipewire-serial"]; ok {
			f.Serial, _ = t.Value().(uint64)
		}
		fs = append(fs, f)
	}
	return fs
}

func parDeInteiros(v interface{}) (int, int) {
	p, ok := v.([]interface{})
	if !ok || len(p) != 2 {
		return 0, 0
	}
	a, _ := p[0].(int32)
	b, _ := p[1].(int32)
	return int(a), int(b)
}

// tamanhoTravado: o tamanho fixo da imagem que vai pelo cano, em números
// pares. Com a largura do vídeo, já nela, na proporção que o portal informa
// (o ffmpeg do X11 também leva a tela a essa largura). A proporção, e não o
// tamanho: o "size" do portal é no espaço do compositor, e numa tela com
// escala 2 ele é a metade dos pixels de verdade; a escala do GStreamer parte
// dos pixels de verdade e não perde nitidez. Uma tela 4K passaria 1 GB/s
// pelo cano; levada a 1920, 250 MB/s. Com largura 0 (o tamanho real), vale
// o tamanho do portal; sem ele, 16:9.
//
// Não dá para medir antes: um segundo leitor no mesmo nó (uma sonda que
// pegasse um quadro e saísse) derrubou o portal do wlroots no CI, com
// "session already has a frame object" (21/12/2026).
func tamanhoTravado(l, a, largura int) (int, int) {
	if l <= 0 || a <= 0 {
		l, a = 1920, 1080
	}
	if largura > 0 {
		a = int(float64(a)*float64(largura)/float64(l) + 0.5)
		l = largura
	}
	return max(2, l-l%2), max(2, a-a%2)
}

// argsDoGstreamer: a ponte do PipeWire para o ffmpeg. O fd 3 é o PipeWire
// que o portal abriu; o fd 4, o cano para o ffmpeg. O tamanho fica travado:
// uma janela redimensionada no meio da gravação é encaixada com bordas, e o
// ffmpeg, que lê quadros crus de tamanho fixo, não se perde. O keepalive-time
// reenvia o último quadro quando a tela fica parada (o GNOME só manda quadro
// quando algo muda), e o videorate completa os N quadros por segundo: o
// vídeo anda no tempo do relógio, junto com o microfone. O videorate começa
// no primeiro quadro (skip-to-first) e não enche buracos de mais de 1 s: no
// CI, o relógio do PipeWire pulou na primeira conexão ao nó, e o videorate
// encheu 15 s de quadros repetidos num vídeo de 7 s (21/12/2026).
func argsDoGstreamer(no uint32, fps, l, a int) []string {
	return []string{"-q", "-e",
		"pipewiresrc", "fd=3", fmt.Sprintf("path=%d", no), "do-timestamp=true", "always-copy=true",
		fmt.Sprintf("keepalive-time=%d", max(10, 1000/max(1, fps))),
		"!", "videoconvert",
		"!", "videoscale", "add-borders=true",
		"!", "videorate", "skip-to-first=true", "max-duplication-time=1000000000",
		"!", fmt.Sprintf("video/x-raw,format=BGRx,width=%d,height=%d,pixel-aspect-ratio=1/1,framerate=%d/1", l, a, fps),
		"!", "fdsink", "fd=4", "sync=false"}
}

// argsDoRawvideo: a entrada do ffmpeg que lê o cano do GStreamer (o fd 3 do
// ffmpeg). BGRx do GStreamer é o bgr0 do ffmpeg. Pelo /dev/fd/3, e não pelo
// "pipe:3": com uma entrada "pipe:", o ffmpeg para de ler o teclado, e o "q"
// que fecha o MP4 não chega (o vídeo saía sem o índice, 21/12/2026).
func argsDoRawvideo(l, a, fps int) []string {
	return []string{"-thread_queue_size", "512", "-f", "rawvideo", "-pix_fmt", "bgr0",
		"-video_size", fmt.Sprintf("%dx%d", l, a), "-framerate", strconv.Itoa(fps), "-i", "/dev/fd/3"}
}

// elementosDoGstreamer: o que a ponte usa, e de que pacote vem.
var elementosDoGstreamer = []string{"pipewiresrc", "videoconvert", "videoscale", "videorate", "fdsink"}

// distribuicao: o ID e o ID_LIKE do /etc/os-release, juntos ("ubuntu debian").
func distribuicao(osRelease string) string {
	var partes []string
	for _, l := range strings.Split(osRelease, "\n") {
		chave, valor, ok := strings.Cut(strings.TrimSpace(l), "=")
		if ok && (chave == "ID" || chave == "ID_LIKE") {
			partes = append(partes, strings.ToLower(strings.Trim(valor, `"'`)))
		}
	}
	return strings.Join(partes, " ")
}

// comandoDoGstreamer: como instalar a ponte em cada família de distribuição.
func comandoDoGstreamer(osRelease string) string {
	d := " " + distribuicao(osRelease) + " "
	switch {
	case strings.Contains(d, " debian ") || strings.Contains(d, " ubuntu "):
		return "sudo apt install gstreamer1.0-tools gstreamer1.0-pipewire gstreamer1.0-plugins-base"
	case strings.Contains(d, " fedora ") || strings.Contains(d, " rhel "):
		return "sudo dnf install gstreamer1 pipewire-gstreamer gstreamer1-plugins-base"
	case strings.Contains(d, " arch "):
		return "sudo pacman -S gstreamer gst-plugin-pipewire gst-plugins-base"
	case strings.Contains(d, " suse ") || strings.Contains(d, " opensuse "):
		return "sudo zypper install gstreamer-utils gstreamer-plugin-pipewire gstreamer-plugins-base"
	}
	return ""
}

// faltaGstreamer: o texto do alerta quando falta a ponte.
func faltaGstreamer(falta []string, osRelease string) string {
	t := "Para gravar no Wayland, o Gravar Tela usa o GStreamer com o plugin do PipeWire, e falta " +
		strings.Join(falta, ", ") + "."
	if c := comandoDoGstreamer(osRelease); c != "" {
		return t + " Instale com:\n\n" + c
	}
	return t + " Instale pelo gerenciador de pacotes da sua distribuição: o GStreamer (gst-launch-1.0), " +
		"os plugins base e o plugin do PipeWire."
}

// comandoDoPortal: como instalar o portal de captura de tela de cada mesa.
func comandoDoPortal(osRelease, mesa string) string {
	d := " " + distribuicao(osRelease) + " "
	m := strings.ToLower(mesa)
	backend := "xdg-desktop-portal-gnome"
	switch {
	case strings.Contains(m, "kde"):
		backend = "xdg-desktop-portal-kde"
	case strings.Contains(m, "sway") || strings.Contains(m, "wlroots") || strings.Contains(m, "hyprland") ||
		strings.Contains(m, "river") || strings.Contains(m, "wayfire") || strings.Contains(m, "labwc"):
		backend = "xdg-desktop-portal-wlr"
		if strings.Contains(m, "hyprland") {
			backend = "xdg-desktop-portal-hyprland"
		}
	}
	switch {
	case strings.Contains(d, " debian ") || strings.Contains(d, " ubuntu "):
		return "sudo apt install xdg-desktop-portal " + backend
	case strings.Contains(d, " fedora ") || strings.Contains(d, " rhel "):
		return "sudo dnf install xdg-desktop-portal " + backend
	case strings.Contains(d, " arch "):
		return "sudo pacman -S xdg-desktop-portal " + backend
	}
	return ""
}

// semPortal: o texto do alerta quando o portal de captura não responde.
func semPortal(osRelease, mesa string) string {
	t := "Para gravar no Wayland, o Gravar Tela pede a tela ao portal de captura do sistema " +
		"(xdg-desktop-portal), e ele não respondeu."
	if c := comandoDoPortal(osRelease, mesa); c != "" {
		t += " Instale com:\n\n" + c + "\n\ne saia e entre de novo na sessão."
	} else {
		t += " Instale o xdg-desktop-portal e o do seu ambiente (gnome, kde ou wlr) e entre de novo na sessão."
	}
	return t + "\n\n" + avisoDoWayland
}
