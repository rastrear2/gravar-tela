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

func semFfmpeg() string { return "não achei o ffmpeg: reinstale o Gravar Tela" }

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

// garantirPermissoes: no Windows a captura da tela não pede permissão, e a
// do microfone e da câmera aparece no erro do próprio ffmpeg.
func garantirPermissoes(som, webcam bool) error { return nil }

func registrar(string) {}

func ondeFicaORegistro() string { return "(sem registro no Windows)" }

func dicaDePermissao(o string) string {
	return "Confira em Configurações › Privacidade e segurança se os aplicativos da área de trabalho podem usar a câmera e o microfone."
}

func aparelhos(bin string, tela int, som, webcam bool) (Aparelhos, error) {
	ms := listarMonitores()
	if tela >= len(ms) {
		return Aparelhos{}, fmt.Errorf("não achei a tela %d (o monitor está ligado?)", tela+1)
	}
	m := ms[tela]
	// O gdigrab acha o monitor pela posição na área de trabalho, em pixels:
	// acerta qualquer monitor, com qualquer escala.
	gdi := EntradaDeTela{Args: []string{"-f", "gdigrab", "-framerate", "30", "-draw_mouse", "1",
		"-offset_x", fmt.Sprint(m.Esquerda), "-offset_y", fmt.Sprint(m.Topo),
		"-video_size", fmt.Sprintf("%dx%d", m.Largura, m.Altura), "-i", "desktop"}}
	ap := Aparelhos{Telas: []EntradaDeTela{gdi}}
	if m.Principal {
		// No principal, primeiro a Duplicação de Área de Trabalho (Windows 8
		// em diante), que pesa menos: o principal é sempre a saída 0. O
		// gdigrab fica de alternativa (área de trabalho remota, placa sem
		// suporte).
		ap.Telas = []EntradaDeTela{{
			Args:  []string{"-f", "lavfi", "-i", "ddagrab=output_idx=0:framerate=30:draw_mouse=1"},
			Antes: "hwdownload,format=bgra,",
		}, gdi}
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
		ap.Camera = []string{"-f", "dshow", "-rtbufsize", "256M", "-i", "video=" + camera}
		if microfone != "" {
			ap.CameraComMicrofone = []string{"-f", "dshow", "-rtbufsize", "256M", "-i", "video=" + camera + ":audio=" + microfone}
		}
	}
	if som {
		if microfone == "" {
			return Aparelhos{}, errors.New("não achei nenhum microfone")
		}
		ap.Microfone = []string{"-f", "dshow", "-rtbufsize", "64M", "-i", "audio=" + microfone}
	}
	return ap, nil
}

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
