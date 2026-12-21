// Gravar Tela: um gravador de tela na barra de menus do Mac.
//
// Fica ao lado do relógio. Parado, mostra "⏺ Gravar"; gravando, mostra
// "🔴 REC 00:12" com o tempo correndo (e 🎙 quando grava o microfone), e avisa
// por notificação quando começa e quando salva. O menu tem: gravar com áudio,
// gravar sem áudio, mostrar a webcam num círculo no canto (para vídeos
// explicativos), parar e salvar, escolher a tela e abrir a Mesa.
//
// Também roda no Terminal, sem a barra de menus:
//
//	gravar-tela -terminal            grava a tela 0, sem áudio, Enter para
//	gravar-tela -terminal -som       com o microfone do MacBook
//	gravar-tela -terminal -tela 1    o monitor externo
//	gravar-tela -terminal -webcam    com o rosto num círculo no canto
//	gravar-tela -listar              telas e microfones que o ffmpeg enxerga
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"
)

// ===================================================================== gravação

// Opcoes do que entra no vídeo.
type Opcoes struct {
	Tela    int    // 0 = notebook, 1 = monitor externo
	Som     bool   // microfone do MacBook
	Webcam  bool   // o rosto num círculo no canto, por cima da tela
	Canto   string // onde fica a webcam: "dir-baixo" (padrão), "esq-baixo", "dir-cima", "esq-cima"
	Largura int    // largura do vídeo; 0 = tamanho real da tela
	FPS     int
	Saida   string
}

type Gravacao struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	fim     chan error
	Arquivo string
	Inicio  time.Time
	ComSom  bool
}

// ffmpeg acha o ffmpeg mesmo quando o app abre pelo Finder, que não carrega o
// PATH do Homebrew.
func ffmpeg() (string, error) {
	for _, p := range []string{"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p, nil
	}
	return "", errors.New("o ffmpeg não está instalado: brew install ffmpeg")
}

func pastaDaMesa() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Desktop")
}

// Comecar inicia o ffmpeg e só volta quando a captura já começou (o
// avfoundation leva uns 3 s), para o aviso de "gravando" não mentir.
func Comecar(o Opcoes) (*Gravacao, error) {
	bin, err := ffmpeg()
	if err != nil {
		return nil, err
	}
	if o.FPS <= 0 {
		o.FPS = 30
	}
	d, err := dispositivos(bin, o.Tela, o.Som, o.Webcam)
	if err != nil {
		return nil, err
	}
	saida := o.Saida
	if saida == "" {
		partes := []string{"gravacao", time.Now().Format("2006-01-02_15-04-05")}
		if o.Webcam {
			partes = append(partes, "webcam")
		}
		if o.Som {
			partes = append(partes, "com-audio")
		} else {
			partes = append(partes, "sem-audio")
		}
		saida = filepath.Join(pastaDaMesa(), strings.Join(partes, "-")+".mp4")
	}
	entrada := d.tela + ":none"
	if o.Som {
		entrada = d.tela + ":" + d.microfone
	}
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostats",
		"-thread_queue_size", "1024",
		"-f", "avfoundation",
		"-capture_cursor", "1", "-capture_mouse_clicks", "1",
		"-framerate", fmt.Sprint(o.FPS), "-pixel_format", "nv12",
		"-i", entrada,
	}
	escala := "null"
	if o.Webcam {
		escala = "scale=iw:-2"
	}
	if o.Largura > 0 {
		escala = fmt.Sprintf("scale=%d:-2:flags=lanczos", o.Largura)
	}
	if o.Webcam {
		// O rosto: recorte quadrado no meio, espelhado (como num espelho, que é
		// como a pessoa se vê), num círculo de 1/6 da largura, com uma borda
		// branca, no canto escolhido e com 40 px de folga. O círculo e a borda
		// são duas imagens desenhadas uma vez só: recortar pixel a pixel em
		// cada quadro (geq) derrubava a gravação para 4 quadros por segundo.
		lado := 320
		if o.Largura > 0 {
			lado = o.Largura / 6
		}
		lado -= lado % 2
		mascara, aro, err := desenharCirculo(lado, 4)
		if err != nil {
			return nil, err
		}
		args = append(args,
			"-thread_queue_size", "1024",
			"-f", "avfoundation", "-framerate", "30", "-video_size", "1280x720", "-pixel_format", "nv12",
			"-i", d.camera+":none",
			"-framerate", fmt.Sprint(o.FPS), "-loop", "1", "-i", mascara,
			"-framerate", fmt.Sprint(o.FPS), "-loop", "1", "-i", aro,
		)
		x, y := posicao(o.Canto)
		// fps=N nas duas entradas: a tela e a câmera chegam com relógios
		// diferentes, e sem isso o overlay esperava uma pela outra (5 quadros
		// por segundo em vez de 30).
		grafo := fmt.Sprintf(
			"[0:v]fps=%d,setpts=PTS-STARTPTS,%s[tela];"+
				"[1:v]fps=%d,setpts=PTS-STARTPTS,crop=ih:ih,scale=%d:%d,hflip,format=yuva420p[cam];"+
				"[2:v]format=gray[m];[cam][m]alphamerge[rosto];"+
				"[3:v]format=yuva420p[aro];[aro][rosto]overlay=4:4:shortest=1[bolha];"+
				"[tela][bolha]overlay=%s:%s:shortest=1,format=yuv420p[v]",
			o.FPS, escala, o.FPS, lado, lado, x, y,
		)
		args = append(args, "-filter_complex", grafo, "-map", "[v]")
		if o.Som {
			args = append(args, "-map", "0:a")
		}
	} else {
		args = append(args, "-vf", escala)
	}
	// Codificação pelo chip do Mac: quase não usa processador e não engasga a tela.
	args = append(args, "-c:v", "h264_videotoolbox", "-b:v", "8M", "-pix_fmt", "yuv420p")
	if o.Som {
		args = append(args, "-c:a", "aac", "-b:a", "160k")
	}
	args = append(args, "-movflags", "+faststart", "-y", saida)
	comSom := o.Som

	cmd := exec.Command(bin, args...)
	stdin, _ := cmd.StdinPipe()
	var erros strings.Builder
	cmd.Stderr = &erros
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("não consegui iniciar o ffmpeg: %w", err)
	}
	g := &Gravacao{cmd: cmd, stdin: stdin, fim: make(chan error, 1), Arquivo: saida, ComSom: comSom}
	go func() {
		err := cmd.Wait()
		if err != nil && erros.Len() > 0 {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(erros.String()))
		}
		g.fim <- err
	}()
	select {
	case err := <-g.fim:
		permissao := "a Gravação de Tela"
		if comSom {
			permissao += ", o Microfone"
		}
		if o.Webcam {
			permissao += ", a Câmera"
		}
		return nil, fmt.Errorf("a gravação não começou (%v). Libere %s em Ajustes do Sistema › Privacidade e Segurança", err, permissao)
	case <-time.After(3 * time.Second):
	}
	g.Inicio = time.Now()
	return g, nil
}

// Parar fecha o MP4 direito: "q" no ffmpeg. Matar o processo deixaria o
// arquivo sem o índice, e ele não abriria.
func (g *Gravacao) Parar() error {
	io.WriteString(g.stdin, "q")
	g.stdin.Close()
	select {
	case <-g.fim:
	case <-time.After(15 * time.Second):
		g.cmd.Process.Kill()
	}
	if _, err := os.Stat(g.Arquivo); err != nil {
		return errors.New("o arquivo não foi gravado")
	}
	return nil
}

// Caiu avisa quando o ffmpeg parou sozinho no meio.
func (g *Gravacao) Caiu() <-chan error { return g.fim }

func (g *Gravacao) Tamanho() string {
	if info, err := os.Stat(g.Arquivo); err == nil {
		return fmt.Sprintf("%.1f MB", float64(info.Size())/1e6)
	}
	return ""
}

// dispositivos acha os índices do avfoundation pelo nome, porque a ordem muda
// quando um iPhone ou uma câmera se conecta.
type aparelhos struct{ tela, microfone, camera string }

func dispositivos(bin string, tela int, som, webcam bool) (aparelhos, error) {
	out, _ := exec.Command(bin, "-hide_banner", "-f", "avfoundation", "-list_devices", "true", "-i", "").CombinedOutput()
	re := regexp.MustCompile(`\[(\d+)\] (.+)`)
	video, audio, camera, naParteDoAudio := "", "", "", false
	for _, l := range strings.Split(string(out), "\n") {
		if strings.Contains(l, "audio devices") {
			naParteDoAudio = true
		}
		m := re.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		nome := strings.TrimSpace(m[2])
		if !naParteDoAudio && nome == fmt.Sprintf("Capture screen %d", tela) {
			video = m[1]
		}
		// A câmera do próprio Mac; a do iPhone (Continuidade) só se não houver outra.
		if !naParteDoAudio && !strings.HasPrefix(nome, "Capture screen") && !strings.Contains(nome, "Mesa") {
			if strings.Contains(nome, "FaceTime") || camera == "" {
				camera = m[1]
			}
		}
		if naParteDoAudio && audio == "" && strings.Contains(nome, "MacBook") {
			audio = m[1]
		}
	}
	if video == "" {
		return aparelhos{}, fmt.Errorf("não achei a tela %d (o monitor externo está ligado?)", tela)
	}
	if som && audio == "" {
		return aparelhos{}, errors.New("não achei o microfone do MacBook")
	}
	if webcam && camera == "" {
		return aparelhos{}, errors.New("não achei nenhuma webcam")
	}
	return aparelhos{tela: video, microfone: audio, camera: camera}, nil
}

// desenharCirculo grava duas PNG temporárias: a máscara do rosto (branco
// dentro do círculo) e o aro (disco branco um pouco maior), com a borda
// suavizada para não serrilhar.
func desenharCirculo(lado, espessura int) (string, string, error) {
	dir, err := os.MkdirTemp("", "gravar-tela-")
	if err != nil {
		return "", "", err
	}
	suave := func(raio, dist float64) uint8 {
		v := raio - dist + 0.5
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint8(v * 255)
	}
	m := image.NewGray(image.Rect(0, 0, lado, lado))
	c := float64(lado) / 2
	for y := 0; y < lado; y++ {
		for x := 0; x < lado; x++ {
			m.SetGray(x, y, color.Gray{suave(c, math.Hypot(float64(x)+0.5-c, float64(y)+0.5-c))})
		}
	}
	b := lado + 2*espessura
	a := image.NewNRGBA(image.Rect(0, 0, b, b))
	cb := float64(b) / 2
	for y := 0; y < b; y++ {
		for x := 0; x < b; x++ {
			a.SetNRGBA(x, y, color.NRGBA{255, 255, 255, suave(cb, math.Hypot(float64(x)+0.5-cb, float64(y)+0.5-cb))})
		}
	}
	mascara, aro := filepath.Join(dir, "mascara.png"), filepath.Join(dir, "aro.png")
	for caminho, img := range map[string]image.Image{mascara: m, aro: a} {
		f, err := os.Create(caminho)
		if err != nil {
			return "", "", err
		}
		err = png.Encode(f, img)
		f.Close()
		if err != nil {
			return "", "", err
		}
	}
	return mascara, aro, nil
}

// posicao devolve o x e o y do overlay da webcam para o canto pedido.
func posicao(canto string) (string, string) {
	switch canto {
	case "esq-baixo":
		return "40", "H-h-40"
	case "dir-cima":
		return "W-w-40", "40"
	case "esq-cima":
		return "40", "40"
	default:
		return "W-w-40", "H-h-40"
	}
}

func telas() int {
	bin, err := ffmpeg()
	if err != nil {
		return 1
	}
	out, _ := exec.Command(bin, "-hide_banner", "-f", "avfoundation", "-list_devices", "true", "-i", "").CombinedOutput()
	return strings.Count(string(out), "Capture screen")
}

func avisar(titulo, texto string) {
	script := fmt.Sprintf("display notification %q with title %q", texto, titulo)
	exec.Command("osascript", "-e", script).Run()
}

func duracao(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// ===================================================================== barra de menus

func barraDeMenus() {
	systray.Run(func() {
		var mu sync.Mutex
		var atual *Gravacao
		tela := 0
		duasTelas := telas() >= 2

		systray.SetTitle("⏺ Gravar")
		systray.SetTooltip("Gravar Tela")

		comSom := systray.AddMenuItem("Gravar com áudio (microfone)", "Grava a tela e o microfone do MacBook")
		semSom := systray.AddMenuItem("Gravar sem áudio", "Grava só a tela")
		parar := systray.AddMenuItem("Parar e salvar", "Para e salva o vídeo na Mesa")
		parar.Disable()
		systray.AddSeparator()
		webcam := systray.AddMenuItemCheckbox("Mostrar a webcam no canto", "O seu rosto num círculo, por cima da tela", false)
		cantoMenu := systray.AddMenuItem("Canto da webcam", "")
		cantos := []struct {
			chave, nome string
		}{{"dir-baixo", "Embaixo à direita"}, {"esq-baixo", "Embaixo à esquerda"}, {"dir-cima", "Em cima à direita"}, {"esq-cima", "Em cima à esquerda"}}
		itensDoCanto := make([]*systray.MenuItem, len(cantos))
		for i, c := range cantos {
			itensDoCanto[i] = cantoMenu.AddSubMenuItemCheckbox(c.nome, "", i == 0)
		}
		canto := "dir-baixo"
		comWebcam := false
		cliqueNoCanto := make(chan int)
		for i, item := range itensDoCanto {
			go func(i int, item *systray.MenuItem) {
				for range item.ClickedCh {
					cliqueNoCanto <- i
				}
			}(i, item)
		}
		systray.AddSeparator()
		telaNote := systray.AddMenuItemCheckbox("Tela do notebook", "", true)
		telaExterna := systray.AddMenuItemCheckbox("Monitor externo", "", false)
		if !duasTelas {
			telaExterna.Disable()
		}
		systray.AddSeparator()
		pasta := systray.AddMenuItem("Abrir a Mesa", "Onde os vídeos ficam")
		fechar := systray.AddMenuItem("Sair", "")

		ocioso := func() {
			systray.SetTitle("⏺ Gravar")
			comSom.Enable()
			semSom.Enable()
			parar.Disable()
			telaNote.Enable()
			if duasTelas {
				telaExterna.Enable()
			}
			webcam.Enable()
			cantoMenu.Enable()
		}

		iniciar := func(som bool) {
			mu.Lock()
			if atual != nil {
				mu.Unlock()
				return
			}
			mu.Unlock()
			comSom.Disable()
			semSom.Disable()
			telaNote.Disable()
			telaExterna.Disable()
			webcam.Disable()
			cantoMenu.Disable()
			systray.SetTitle("⏳ Preparando…")
			g, err := Comecar(Opcoes{Tela: tela, Som: som, Webcam: comWebcam, Canto: canto, Largura: 1920, FPS: 30})
			if err != nil {
				avisar("Gravar Tela", err.Error())
				ocioso()
				return
			}
			mu.Lock()
			atual = g
			mu.Unlock()
			parar.Enable()
			modo := "sem áudio"
			microfone := ""
			if som {
				modo = "com áudio"
				microfone = " 🎙"
			}
			if comWebcam {
				modo += " e webcam"
				microfone += " 📷"
			}
			avisar("Gravando "+modo, "Para parar: barra de menus › Parar e salvar")
			systray.SetTitle("🔴 REC 00:00" + microfone)
			go func() {
				relogio := time.NewTicker(time.Second)
				defer relogio.Stop()
				aceso := true
				for {
					select {
					case <-relogio.C:
						mu.Lock()
						ainda := atual == g
						mu.Unlock()
						if !ainda {
							return
						}
						aceso = !aceso
						bolinha := "🔴"
						if !aceso {
							bolinha = "⚪️"
						}
						systray.SetTitle(fmt.Sprintf("%s REC %s%s", bolinha, duracao(time.Since(g.Inicio)), microfone))
					case err := <-g.Caiu():
						mu.Lock()
						minha := atual == g
						if minha {
							atual = nil
						}
						mu.Unlock()
						if minha {
							avisar("A gravação parou sozinha", fmt.Sprint(err))
							ocioso()
						}
						return
					}
				}
			}()
		}

		pararAtual := func() *Gravacao {
			mu.Lock()
			defer mu.Unlock()
			g := atual
			atual = nil
			return g
		}

		for {
			select {
			case <-comSom.ClickedCh:
				go iniciar(true)
			case <-semSom.ClickedCh:
				go iniciar(false)
			case <-parar.ClickedCh:
				g := pararAtual()
				if g == nil {
					continue
				}
				systray.SetTitle("💾 Salvando…")
				parar.Disable()
				go func() {
					if err := g.Parar(); err != nil {
						avisar("Gravar Tela", err.Error())
					} else {
						avisar("Vídeo salvo na Mesa", fmt.Sprintf("%s · %s · %s", filepath.Base(g.Arquivo), duracao(time.Since(g.Inicio)), g.Tamanho()))
						exec.Command("open", "-R", g.Arquivo).Run()
					}
					ocioso()
				}()
			case <-webcam.ClickedCh:
				comWebcam = !comWebcam
				if comWebcam {
					webcam.Check()
				} else {
					webcam.Uncheck()
				}
			case i := <-cliqueNoCanto:
				canto = cantos[i].chave
				for j, item := range itensDoCanto {
					if j == i {
						item.Check()
					} else {
						item.Uncheck()
					}
				}
			case <-telaNote.ClickedCh:
				tela = 0
				telaNote.Check()
				telaExterna.Uncheck()
			case <-telaExterna.ClickedCh:
				tela = 1
				telaExterna.Check()
				telaNote.Uncheck()
			case <-pasta.ClickedCh:
				exec.Command("open", pastaDaMesa()).Run()
			case <-fechar.ClickedCh:
				if g := pararAtual(); g != nil {
					g.Parar()
					avisar("Vídeo salvo na Mesa", filepath.Base(g.Arquivo))
				}
				systray.Quit()
				return
			}
		}
	}, func() {})
}

// ===================================================================== terminal

func terminal(o Opcoes, mostrar bool, limite time.Duration) {
	fmt.Println("Preparando a gravação...")
	g, err := Comecar(o)
	if err != nil {
		sair(err.Error())
	}
	modo := "sem áudio"
	if o.Som {
		modo = "com áudio"
	}
	if o.Webcam {
		modo += " e webcam"
	}
	fmt.Printf("\n● GRAVANDO a tela %d, %s, em %s\n  Aperte Enter para parar.\n\n", o.Tela, modo, g.Arquivo)

	parar := make(chan struct{}, 1)
	go func() {
		// Sem teclado (rodando em segundo plano), o stdin já vem fechado: aí
		// só o sinal (kill -TERM) ou o -duracao param, não o fim do stdin.
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err == nil {
			parar <- struct{}{}
		}
	}()
	if limite > 0 {
		go func() { time.Sleep(limite); parar <- struct{}{} }()
	}
	sinais := make(chan os.Signal, 1)
	signal.Notify(sinais, os.Interrupt, syscall.SIGTERM)
	go func() { <-sinais; parar <- struct{}{} }()

	relogio := time.NewTicker(time.Second)
	defer relogio.Stop()
	for {
		select {
		case <-relogio.C:
			fmt.Printf("\r  🔴 REC %s ", duracao(time.Since(g.Inicio)))
		case err := <-g.Caiu():
			sair(fmt.Sprintf("\nA gravação parou sozinha: %v", err))
		case <-parar:
			fmt.Println()
			if err := g.Parar(); err != nil {
				sair(err.Error())
			}
			fmt.Printf("✔ Pronto: %s (%s, %s)\n", g.Arquivo, duracao(time.Since(g.Inicio)), g.Tamanho())
			if mostrar {
				exec.Command("open", "-R", g.Arquivo).Run()
			}
			return
		}
	}
}

func sair(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func main() {
	noTerminal := flag.Bool("terminal", false, "grava pelo Terminal, sem a barra de menus")
	tela := flag.Int("tela", 0, "qual tela gravar: 0 = notebook, 1 = monitor externo")
	som := flag.Bool("som", false, "grava também o microfone do MacBook")
	webcamFlag := flag.Bool("webcam", false, "mostra a webcam num círculo no canto")
	canto := flag.String("canto", "dir-baixo", "canto da webcam: dir-baixo, esq-baixo, dir-cima, esq-cima")
	fps := flag.Int("fps", 30, "quadros por segundo")
	largura := flag.Int("largura", 1920, "largura do vídeo (0 = tamanho real da tela)")
	saida := flag.String("saida", "", "arquivo de saída (padrão: Mesa/gravacao-<data>.mp4)")
	mostrar := flag.Bool("mostrar", true, "abre o Finder no arquivo quando termina")
	limite := flag.Duration("duracao", 0, "para sozinho depois desse tempo (ex.: 90s, 5m); 0 = só com Enter ou kill -TERM")
	listar := flag.Bool("listar", false, "mostra as telas e microfones que o ffmpeg enxerga")
	flag.Parse()

	switch {
	case *listar:
		bin, err := ffmpeg()
		if err != nil {
			sair(err.Error())
		}
		out, _ := exec.Command(bin, "-hide_banner", "-f", "avfoundation", "-list_devices", "true", "-i", "").CombinedOutput()
		for _, l := range strings.Split(string(out), "\n") {
			if i := strings.Index(l, "] ["); i >= 0 {
				fmt.Println(l[i+2:])
			}
		}
	case *noTerminal:
		terminal(Opcoes{Tela: *tela, Som: *som, Webcam: *webcamFlag, Canto: *canto, Largura: *largura, FPS: *fps, Saida: *saida}, *mostrar, *limite)
	default:
		barraDeMenus()
	}
}
