package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const temTituloNaBarra = true // no Mac o texto aparece ao lado do ícone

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
		Microfone:          []string{"-thread_queue_size", "1024", "-f", "avfoundation", "-i", ":" + audio},
	}, nil
}

func entradaDaTela(i string) []string {
	return []string{
		"-thread_queue_size", "1024", "-f", "avfoundation",
		"-capture_cursor", "1", "-capture_mouse_clicks", "1",
		"-framerate", "30", "-pixel_format", "nv12", "-i", i,
	}
}

func entradaDaCamera(i string) []string {
	return []string{
		"-thread_queue_size", "1024", "-f", "avfoundation",
		"-framerate", "30", "-video_size", "1280x720", "-pixel_format", "nv12", "-i", i,
	}
}

func quantasTelas() int {
	bin, err := ffmpeg()
	if err != nil {
		return 1
	}
	return strings.Count(listarAparelhos(bin, "-hide_banner", "-f", "avfoundation", "-list_devices", "true", "-i", ""), "Capture screen")
}

func avisar(titulo, texto string) {
	exec.Command("osascript", "-e", fmt.Sprintf("display notification %q with title %q", texto, titulo)).Run()
}

func alertar(titulo, texto string) { avisar(titulo, texto) }

func mostrarArquivo(caminho string) { exec.Command("open", "-R", caminho).Run() }

func abrirPasta(caminho string) { exec.Command("open", caminho).Run() }

// mostrarContagem: o 3, 2, 1 é um programinha à parte (contagem/contagem.swift),
// porque a janela por cima de tudo, de vidro e com animação, é coisa do
// AppKit. Dentro do app ele fica em Contents/Resources; sem ele, grava sem a
// contagem.
func mostrarContagem(segundos, tela int) {
	var locais []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		locais = append(locais, filepath.Join(dir, "..", "Resources", "contagem"), filepath.Join(dir, "contagem-mac"))
	}
	for _, l := range locais {
		if _, err := os.Stat(l); err == nil {
			exec.Command(l, fmt.Sprint(segundos), fmt.Sprint(tela)).Run()
			return
		}
	}
}
