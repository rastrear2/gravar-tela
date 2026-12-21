package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unsafe"
)

const temTituloNaBarra = false // no Windows a bandeja só mostra o ícone (e a dica)

func nomeDoFfmpeg() string { return "ffmpeg.exe" }

// locaisDoFfmpeg: o ffmpeg.exe que o instalador põe ao lado do programa.
func locaisDoFfmpeg() []string {
	if exe, err := os.Executable(); err == nil {
		return []string{filepath.Join(filepath.Dir(exe), "ffmpeg.exe")}
	}
	return nil
}

// pastaPadraoDosVideos: Vídeos › Gravar Tela. A Área de Trabalho pode estar
// dentro do OneDrive, e um vídeo grande sincronizando atrapalha.
func pastaPadraoDosVideos() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Videos", "Gravar Tela")
}

func codificador() []string {
	// libx264 funciona em qualquer máquina; o codificador da placa de vídeo
	// (h264_mf, nvenc, qsv) varia de um computador para outro.
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p"}
}

// prepararProcesso: o ffmpeg roda sem abrir janela preta de console.
func prepararProcesso(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

func dicaDePermissao(o string) string {
	return "Confira em Configurações › Privacidade e segurança se os aplicativos da área de trabalho podem usar a câmera e o microfone."
}

func aparelhos(bin string, tela int, som, webcam bool) (Aparelhos, error) {
	ap := Aparelhos{Telas: []EntradaDeTela{{
		// Duplicação de Área de Trabalho (Windows 8 em diante): leve e por monitor.
		Args:  []string{"-f", "lavfi", "-i", fmt.Sprintf("ddagrab=output_idx=%d:framerate=30:draw_mouse=1", tela)},
		Antes: "hwdownload,format=bgra,",
	}}}
	if tela == 0 {
		// A alternativa mais antiga, para quando o ddagrab não abre (área de
		// trabalho remota, placa de vídeo sem suporte). Grava a área inteira.
		ap.Telas = append(ap.Telas, EntradaDeTela{Args: []string{"-f", "gdigrab", "-framerate", "30", "-draw_mouse", "1", "-i", "desktop"}})
	}
	if !som && !webcam {
		return ap, nil
	}
	out := listarAparelhos(bin, "-hide_banner", "-list_devices", "true", "-f", "dshow", "-i", "dummy")
	re := regexp.MustCompile(`"([^"]+)" \((video|audio)\)`)
	camera, microfone := "", ""
	for _, l := range strings.Split(out, "\n") {
		m := re.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		nome, tipo := m[1], m[2]
		virtual := strings.Contains(strings.ToLower(nome), "virtual")
		switch {
		case tipo == "video" && camera == "" && !virtual:
			camera = nome
		case tipo == "audio" && microfone == "" && !virtual:
			microfone = nome
		}
	}
	if webcam {
		if camera == "" {
			return Aparelhos{}, errors.New("não achei nenhuma webcam")
		}
		ap.Camera = []string{"-thread_queue_size", "1024", "-f", "dshow", "-rtbufsize", "256M", "-i", "video=" + camera}
		if microfone != "" {
			ap.CameraComMicrofone = []string{"-thread_queue_size", "1024", "-f", "dshow", "-rtbufsize", "256M", "-i", "video=" + camera + ":audio=" + microfone}
		}
	}
	if som {
		if microfone == "" {
			return Aparelhos{}, errors.New("não achei nenhum microfone")
		}
		ap.Microfone = []string{"-thread_queue_size", "1024", "-f", "dshow", "-rtbufsize", "64M", "-i", "audio=" + microfone}
	}
	return ap, nil
}

// quantasTelas: o Windows não lista os monitores pelo ffmpeg; a opção da
// segunda tela fica sempre no menu, e a gravação avisa se ela não existir.
func quantasTelas() int { return 2 }

// avisar: a bandeja do Windows não tem texto; o ícone vermelho e a dica dele
// fazem esse papel.
func avisar(titulo, texto string) {}

// alertar: os erros aparecem numa janela, para não passarem despercebidos.
func alertar(titulo, texto string) {
	t, _ := syscall.UTF16PtrFromString(titulo)
	m, _ := syscall.UTF16PtrFromString(texto)
	go syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x30) // MB_ICONWARNING
}

func mostrarArquivo(caminho string) { exec.Command("explorer", "/select,"+caminho).Run() }

func abrirPasta(caminho string) { exec.Command("explorer", caminho).Run() }
