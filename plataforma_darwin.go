package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const temTituloNaBarra = true // no Mac o texto aparece ao lado do ícone

func semFfmpeg() string { return "não achei o ffmpeg: reinstale o Gravar Tela" }

func nomeDoFfmpeg() string { return "ffmpeg" }

// locaisDoFfmpeg: o que vem dentro do app (Contents/Resources) e o do Homebrew.
func locaisDoFfmpeg() []string {
	var locais []string
	if exe, err := os.Executable(); err == nil {
		locais = append(locais, filepath.Join(filepath.Dir(exe), "..", "Resources", "ffmpeg"))
	}
	return append(locais, "/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg")
}

// pastaPadraoDosVideos: Filmes › Gravar Tela. A Mesa, os Documentos e os
// Downloads são pastas protegidas do macOS: gravar lá pede permissão, e o
// ffmpeg ficava parado esperando a resposta (21/12/2026).
func pastaPadraoDosVideos() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Movies", "Gravar Tela")
}

func codificador() []string {
	// Pelo chip do Mac: quase não usa processador e não engasga a tela.
	return []string{"-c:v", "h264_videotoolbox", "-b:v", "8M", "-pix_fmt", "yuv420p"}
}

func prepararProcesso(*exec.Cmd) {}

func dicaDePermissao(o string) string {
	return "Libere " + o + " para o Gravar Tela em Ajustes do Sistema › Privacidade e Segurança e tente de novo."
}

// aparelhos acha os índices do avfoundation pelo nome, porque a ordem muda
// quando um iPhone ou uma câmera se conecta.
func aparelhos(bin string, tela int, som, webcam bool) (Aparelhos, error) {
	out := listarAparelhos(bin, "-hide_banner", "-f", "avfoundation", "-list_devices", "true", "-i", "")
	re := regexp.MustCompile(`\[(\d+)\] (.+)`)
	video, audio, camera, naParteDoAudio := "", "", "", false
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "audio devices") {
			naParteDoAudio = true
		}
		m := re.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		nome := strings.TrimSpace(m[2])
		switch {
		case naParteDoAudio:
			// O microfone do próprio Mac; outro (fone, iPhone) só se não houver.
			// As "placas" virtuais de Teams e Zoom não são microfone.
			virtual := strings.Contains(nome, "Teams") || strings.Contains(nome, "Zoom") || strings.Contains(nome, "BlackHole")
			if !virtual && (audio == "" || strings.Contains(nome, "MacBook")) {
				audio = m[1]
			}
		case nome == fmt.Sprintf("Capture screen %d", tela):
			video = m[1]
		case !strings.HasPrefix(nome, "Capture screen") && !strings.Contains(nome, "Mesa") && !strings.Contains(nome, "Desk View"):
			// A câmera do próprio Mac; a do iPhone (Continuidade) só se não houver outra.
			if strings.Contains(nome, "FaceTime") || camera == "" {
				camera = m[1]
			}
		}
	}
	if video == "" {
		return Aparelhos{}, fmt.Errorf("não achei a tela %d (o monitor externo está ligado?)", tela)
	}
	if som && audio == "" {
		return Aparelhos{}, errors.New("não achei nenhum microfone")
	}
	if webcam && camera == "" {
		return Aparelhos{}, errors.New("não achei nenhuma webcam")
	}
	return Aparelhos{
		Telas: []EntradaDeTela{{
			Args:             entradaDaTela(video + ":none"),
			ArgsComMicrofone: entradaDaTela(video + ":" + audio),
		}},
		Camera:             entradaDaCamera(camera + ":none"),
		CameraComMicrofone: entradaDaCamera(camera + ":" + audio),
		Microfone:          []string{"-f", "avfoundation", "-i", ":" + audio},
	}, nil
}

func entradaDaTela(i string) []string {
	return []string{
		"-f", "avfoundation",
		"-capture_cursor", "1", "-capture_mouse_clicks", "1",
		"-framerate", "30", "-pixel_format", "nv12", "-i", i,
	}
}

func entradaDaCamera(i string) []string {
	return []string{
		"-f", "avfoundation",
		"-framerate", "30", "-video_size", "1280x720", "-pixel_format", "nv12", "-i", i,
	}
}

func avisar(titulo, texto string) {
	exec.Command("osascript", "-e", fmt.Sprintf("display notification %q with title %q", texto, titulo)).Run()
}

// alertar: erro é janela na tela, não notificação. A notificação do
// osascript muitas vezes nem aparece, e a pessoa ficava achando que o
// clique não tinha feito nada (21/12/2026). O texto também vai para
// ~/Library/Logs/Gravar Tela.log, para dar para investigar depois.
func alertar(titulo, texto string) {
	registrar(titulo + ": " + texto)
	botoes, padrao := `{"OK"}`, `"OK"`
	permissao := strings.Contains(texto, "Privacidade")
	if permissao {
		botoes = `{"Abrir Ajustes", "OK"}`
	}
	script := fmt.Sprintf("display alert %q message %q as critical buttons %s default button %s", titulo, texto, botoes, padrao)
	out, _ := exec.Command("osascript", "-e", script).Output()
	if permissao && strings.Contains(string(out), "Abrir Ajustes") {
		painel := "Privacy_ScreenCapture"
		switch {
		case strings.Contains(texto, "› Microfone"):
			painel = "Privacy_Microphone"
		case strings.Contains(texto, "› Câmera"):
			painel = "Privacy_Camera"
		}
		exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?"+painel).Run()
	}
}

func ondeFicaORegistro() string { return "~/Library/Logs/Gravar Tela.log" }

func registrar(linha string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	pasta := filepath.Join(home, "Library", "Logs")
	os.MkdirAll(pasta, 0o755)
	f, err := os.OpenFile(filepath.Join(pasta, "Gravar Tela.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), linha)
}

func mostrarArquivo(caminho string) { exec.Command("open", "-R", caminho).Run() }

func abrirPasta(caminho string) { exec.Command("open", caminho).Run() }

// mostrarContagem: o 3, 2, 1 é um programinha à parte (contagem/contagem.swift),
// porque a janela por cima de tudo, de vidro e com animação, é coisa do
// AppKit. Dentro do app ele fica em Contents/Resources; sem ele, grava sem a
// contagem.
func mostrarContagem(segundos, tela int, area *Area) {
	ajudante := ajudanteDoMac()
	if ajudante == "" {
		return
	}
	args := []string{fmt.Sprint(segundos), fmt.Sprint(tela)}
	if area != nil {
		args = append(args, fmt.Sprintf("%.5f", area.X), fmt.Sprintf("%.5f", area.Y), fmt.Sprintf("%.5f", area.L), fmt.Sprintf("%.5f", area.A))
	}
	exec.Command(ajudante, args...).Run()
}

// selecionarArea cobre as telas para a pessoa arrastar o retângulo. Volta
// ok=false no Esc (ou sem o ajudante).
func selecionarArea() (int, Area, bool) {
	ajudante := ajudanteDoMac()
	if ajudante == "" {
		registrar("seleção de área: não achei o ajudante (Contents/Resources/contagem)")
		return 0, Area{}, false
	}
	registrar("seleção de área: abrindo " + ajudante)
	var erros strings.Builder
	cmd := exec.Command(ajudante, "selecionar")
	cmd.Stderr = &erros
	out, err := cmd.Output()
	if err != nil {
		registrar(fmt.Sprintf("seleção de área: saiu sem área (%v) %s", err, erros.String()))
		return 0, Area{}, false
	}
	var tela int
	var a Area
	if n, _ := fmt.Sscan(string(out), &tela, &a.X, &a.Y, &a.L, &a.A); n != 5 || !areaValida(a) {
		registrar(fmt.Sprintf("seleção de área: resposta estranha %q", out))
		return 0, Area{}, false
	}
	registrar(fmt.Sprintf("seleção de área: tela %d, %+v", tela, a))
	return tela, a, true
}

// ajudanteDoMac: o programinha da contagem e da seleção. Dentro do app fica
// em Contents/Resources; instalado à mão, ao lado do executável.
func ajudanteDoMac() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	for _, l := range []string{filepath.Join(dir, "..", "Resources", "contagem"), filepath.Join(dir, "contagem-mac")} {
		if _, err := os.Stat(l); err == nil {
			return l
		}
	}
	return ""
}
