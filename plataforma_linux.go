package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// No Linux a bandeja (AppIndicator) mostra só o ícone: o texto do lado não
// aparece no GNOME nem no KDE. A cor do ícone e a dica fazem esse papel.
const temTituloNaBarra = false

func nomeDoFfmpeg() string { return "ffmpeg" }

// locaisDoFfmpeg: o da distribuição. Um ffmpeg ao lado do programa (pacote
// montado à mão) tem a preferência.
func locaisDoFfmpeg() []string {
	var locais []string
	if exe, err := os.Executable(); err == nil {
		locais = append(locais, filepath.Join(filepath.Dir(exe), "ffmpeg"))
	}
	return append(locais, "/usr/bin/ffmpeg", "/usr/local/bin/ffmpeg")
}

func semFfmpeg() string {
	return "não achei o ffmpeg: instale o da sua distribuição (no Ubuntu e no Debian: sudo apt install ffmpeg)"
}

// pastaPadraoDosVideos: Vídeos › Gravar Tela, com o nome que a pasta Vídeos
// tem no idioma do sistema (o xdg-user-dir).
func pastaPadraoDosVideos() string {
	home, _ := os.UserHomeDir()
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		config = filepath.Join(home, ".config")
	}
	videos := ""
	if b, err := os.ReadFile(filepath.Join(config, "user-dirs.dirs")); err == nil {
		videos = pastaDeVideosDoXDG(string(b), home)
	}
	if videos == "" {
		if out, err := exec.Command("xdg-user-dir", "VIDEOS").Output(); err == nil {
			if p := strings.TrimSpace(string(out)); filepath.IsAbs(p) && filepath.Clean(p) != filepath.Clean(home) {
				videos = p
			}
		}
	}
	if videos == "" {
		videos = filepath.Join(home, "Videos")
		if _, err := os.Stat(filepath.Join(home, "Vídeos")); err == nil {
			videos = filepath.Join(home, "Vídeos")
		}
	}
	return filepath.Join(videos, "Gravar Tela")
}

func codificador() []string {
	// libx264 funciona em qualquer máquina; o da placa de vídeo (vaapi, nvenc)
	// depende do driver instalado.
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p"}
}

func prepararProcesso(*exec.Cmd) {}

// garantirPermissoes: no X11 não há permissão a pedir. No Wayland, quem
// pergunta é o portal, na hora de gravar; antes, só confere se a ponte do
// GStreamer está instalada.
func garantirPermissoes(som, webcam bool) error {
	if capturaPeloPortal() {
		if falta := gstreamerQueFalta(); len(falta) > 0 {
			return errors.New(faltaGstreamer(falta, osRelease()))
		}
		return nil
	}
	if os.Getenv("DISPLAY") == "" {
		return errors.New("não achei a tela gráfica (a variável DISPLAY está vazia). Abra o Gravar Tela de dentro da sessão gráfica")
	}
	return nil
}

func dicaDePermissao(string) string {
	return "Confira se o ffmpeg da distribuição está instalado, se o microfone e a câmera estão ligados " +
		"e se outro programa não está usando a câmera. Os detalhes estão em " + ondeFicaORegistro() + "."
}

// aparelhos: no Wayland, a tela é a que a pessoa escolher na janela do
// sistema (o portal), e o número da tela não vale; no X11, o monitor pelo
// número. A câmera e o microfone são os mesmos nos dois, e são conferidos
// antes: não adianta perguntar a tela e depois faltar a webcam.
func aparelhos(bin string, tela int, som, webcam bool) (Aparelhos, error) {
	var ap Aparelhos
	if !capturaPeloPortal() {
		ms := listarMonitores()
		if tela >= len(ms) {
			return Aparelhos{}, fmt.Errorf("não achei a tela %d (o monitor está ligado?)", tela+1)
		}
		ap.Telas = []EntradaDeTela{{Args: argsDoX11grab(os.Getenv("DISPLAY"), ms[tela])}}
	}
	if webcam {
		camera := escolherCamera(camerasDoSistema())
		if camera == "" {
			return ap, errors.New("não achei nenhuma webcam")
		}
		ap.Camera = argsDaCameraV4L2(camera)
	}
	if som {
		// Sem o pactl não dá para saber antes; o ffmpeg avisa se faltar.
		if out, err := exec.Command("pactl", "list", "short", "sources").Output(); err == nil && !temMicrofoneNoPactl(string(out)) {
			return ap, errors.New("não achei nenhum microfone")
		}
		ap.Microfone = argsDoMicrofonePulse()
	}
	if capturaPeloPortal() {
		fonte, err := prepararWayland()
		if err != nil {
			return ap, err
		}
		ap.Telas = []EntradaDeTela{{Fonte: fonte}}
	}
	return ap, nil
}

// camerasDoSistema: as entradas de vídeo que o kernel conhece.
func camerasDoSistema() []cameraV4L2 {
	pastas, _ := filepath.Glob("/sys/class/video4linux/video*")
	var cs []cameraV4L2
	for _, p := range pastas {
		nome, _ := os.ReadFile(filepath.Join(p, "name"))
		indice := 0
		if b, err := os.ReadFile(filepath.Join(p, "index")); err == nil {
			indice, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		cs = append(cs, cameraV4L2{Dispositivo: "/dev/" + filepath.Base(p), Nome: strings.TrimSpace(string(nome)), Indice: indice})
	}
	return cs
}

func existe(programa string) bool {
	_, err := exec.LookPath(programa)
	return err == nil
}

// rodarSemEsperar: abre o programa e não prende o menu esperando por ele.
func rodarSemEsperar(nome string, args ...string) {
	cmd := exec.Command(nome, args...)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

// avisar: a notificação do sistema (notify-send, do libnotify).
func avisar(titulo, texto string) {
	if existe("notify-send") {
		rodarSemEsperar("notify-send", "--app-name=Gravar Tela", "--icon=gravar-tela", titulo, texto)
	}
}

// avisarDePassagem: a notificação que some sozinha e não fica guardada na
// lista do sistema (a dica "transient").
func avisarDePassagem(titulo, texto string, segundos int) {
	if existe("notify-send") {
		rodarSemEsperar("notify-send", "--app-name=Gravar Tela", "--icon=gravar-tela", "--hint=int:transient:1",
			fmt.Sprintf("--expire-time=%d", max(1000, segundos*1000-500)), titulo, texto)
	}
}

// alertar: erro é janela na tela (zenity no GNOME, kdialog no KDE); sem
// elas, a notificação; sem nada, o registro. O texto vai sempre para o
// registro também.
func alertar(titulo, texto string) {
	registrar(titulo + ": " + texto)
	switch {
	case existe("zenity"):
		rodarSemEsperar("zenity", "--error", "--no-markup", "--width=460", "--title="+titulo, "--text="+texto)
	case existe("kdialog"):
		rodarSemEsperar("kdialog", "--title", titulo, "--error", texto)
	case existe("notify-send"):
		rodarSemEsperar("notify-send", "--urgency=critical", "--app-name=Gravar Tela", "--icon=gravar-tela", titulo, texto)
	default:
		fmt.Fprintln(os.Stderr, titulo+": "+texto)
	}
}

// arquivoDoRegistro: ~/.local/state/gravar-tela/gravar-tela.log (o
// XDG_STATE_HOME, quando definido).
func arquivoDoRegistro() string {
	estado := os.Getenv("XDG_STATE_HOME")
	if estado == "" {
		home, _ := os.UserHomeDir()
		estado = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(estado, "gravar-tela", "gravar-tela.log")
}

func ondeFicaORegistro() string {
	p := arquivoDoRegistro()
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+"/") {
		return "~/" + strings.TrimPrefix(p, home+"/")
	}
	return p
}

func registrar(linha string) {
	p := arquivoDoRegistro()
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), linha)
}

// mostrarArquivo abre a pasta com o vídeo já selecionado, pelo pedido
// padrão dos gerenciadores de arquivos (Arquivos, Dolphin, Nemo, Caja); sem
// ele, só abre a pasta.
func mostrarArquivo(caminho string) {
	if conn, err := dbus.SessionBus(); err == nil {
		ctx, fim := context.WithTimeout(context.Background(), 5*time.Second)
		defer fim()
		u := (&url.URL{Scheme: "file", Path: caminho}).String()
		chamada := conn.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1").
			CallWithContext(ctx, "org.freedesktop.FileManager1.ShowItems", 0, []string{u}, "")
		if chamada.Err == nil {
			return
		}
	}
	abrirPasta(filepath.Dir(caminho))
}

func abrirPasta(caminho string) {
	if existe("xdg-open") {
		rodarSemEsperar("xdg-open", caminho)
	}
}
