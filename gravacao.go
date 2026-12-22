package main

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Opcoes do que entra no vídeo.
type Opcoes struct {
	Tela    int    // qual monitor, na ordem de listarMonitores (0 = o principal)
	Area    *Area  // só um pedaço do monitor; nil = o monitor inteiro
	Som     bool   // microfone
	Webcam  bool   // o rosto num círculo no canto, por cima da tela
	Canto   string // "dir-baixo" (padrão), "esq-baixo", "dir-cima", "esq-cima"
	Largura int    // largura do vídeo; 0 = tamanho real da tela
	FPS     int
	Saida   string
	// Contagem: segundos do 3, 2, 1 na tela antes de gravar (0 = sem).
	Contagem int
	// Comecou é chamado quando a contagem some e o ffmpeg vai abrir: o
	// "gravando" aparece já aí, e não 3 s depois, quando a captura se confirma.
	Comecou func()
}

// Area é um pedaço do monitor, em frações dele (0 a 1), medido a partir do
// canto de cima à esquerda. Em fração, e não em pixels, porque a captura do
// Mac entrega a tela no tamanho de pixels de verdade (o dobro dos pontos, nas
// telas Retina): o recorte no ffmpeg (iw*X, ih*Y) acerta em qualquer escala.
type Area struct{ X, Y, L, A float64 }

// Monitor é uma tela ligada no computador, como aparece no menu.
type Monitor struct {
	Nome              string
	Largura, Altura   int // em pixels
	Esquerda, Topo    int // posição na área de trabalho, em pixels (Windows)
	Principal, Embuti bool
	ID                uint32 // Mac: o número da tela no CoreGraphics
}

// Rotulo é o texto do monitor no menu.
func (m Monitor) Rotulo() string {
	r := m.Nome
	if m.Principal {
		r += " (principal)"
	}
	return r
}

// Gravacao é um ffmpeg rodando.
type Gravacao struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	fim     chan error
	Arquivo string
	Inicio  time.Time
	ComSom  bool
	// fonte: o programa que entrega a imagem (Wayland); nil no resto.
	fonte    Fonte
	parando  atomic.Bool
	encerrar sync.Once
}

// Aparelhos é o que a plataforma achou para gravar: a entrada da tela (com
// alternativas, da melhor para a mais compatível), da câmera e do microfone,
// já como argumentos do ffmpeg.
type Aparelhos struct {
	Telas     []EntradaDeTela
	Camera    []string
	Microfone []string
	// A câmera e o microfone numa entrada só: o mesmo relógio para a boca e
	// a voz. Vazio quando o sistema não junta os dois.
	CameraComMicrofone []string
}

// EntradaDeTela é um jeito de capturar a tela. `Antes` vai no começo do
// filtro (no Windows, o ddagrab entrega o quadro na placa de vídeo e precisa
// do hwdownload).
type EntradaDeTela struct {
	Args  []string
	Antes string
	// A tela e o microfone numa entrada só (no Mac); vazio quando não dá.
	ArgsComMicrofone []string
	// Fonte: a imagem vem de outro programa por um cano, e não da captura do
	// próprio ffmpeg (no Linux com Wayland, o GStreamer lendo o PipeWire do
	// portal). Com ela, Args fica vazio: quem diz como ler o cano é a Fonte.
	Fonte Fonte
}

// Fonte é um programa que entrega a imagem da tela ao ffmpeg por um cano.
type Fonte interface {
	// Abrir liga o programa e volta o cano, que o ffmpeg recebe como fd 3, e
	// os argumentos da entrada do ffmpeg que o leem.
	Abrir(fps, largura int) (*os.File, []string, error)
	// Parou fecha quando o programa termina; Erro diz por quê.
	Parou() <-chan struct{}
	Erro() error
	// Fechar encerra o programa e o que ele segura (a sessão do portal).
	// Vem depois do ffmpeg, que precisa fechar o MP4 antes.
	Fechar()
}

// contando: quando a contagem não tem janela (Wayland sem o XWayland), cada
// segundo dela passa por aqui. O menu mostra no ícone; o Terminal escreve.
var contando func(restam int)

func pastaDosVideos() string {
	p := pastaPadraoDosVideos()
	os.MkdirAll(p, 0o755)
	return p
}

// Comecar inicia o ffmpeg e só volta quando a captura já começou (a captura
// leva uns 3 s para abrir), para o aviso de "gravando" não mentir.
func Comecar(o Opcoes) (*Gravacao, error) {
	bin, err := ffmpeg()
	if err != nil {
		return nil, err
	}
	if o.FPS <= 0 {
		o.FPS = 30
	}
	if err := garantirPermissoes(o.Som, o.Webcam); err != nil {
		return nil, err
	}
	ap, err := aparelhos(bin, o.Tela, o.Som, o.Webcam)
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
		saida = filepath.Join(pastaDosVideos(), strings.Join(partes, "-")+".mp4")
	}
	// A contagem roda ANTES do ffmpeg: o Mac grava a janela dela (o
	// sharingType = none não vale para a captura), então o vídeo só pode
	// começar depois que ela some.
	if o.Contagem > 0 {
		mostrarContagem(o.Contagem, o.Tela, o.Area)
	}
	if o.Comecou != nil {
		o.Comecou()
	}
	var ultimo error
	for _, tela := range ap.Telas {
		g, err := comecarCom(bin, o, ap, tela, saida)
		if err == nil {
			return g, nil
		}
		ultimo = err
	}
	permissao := "a Gravação de Tela"
	if o.Som {
		permissao += ", o Microfone"
	}
	if o.Webcam {
		permissao += ", a Câmera"
	}
	// A dica de permissão só quando pode ser permissão: erro de opção do
	// ffmpeg mandava a pessoa para os Ajustes à toa (21/12/2026).
	if ultimo != nil && strings.Contains(ultimo.Error(), "Invalid argument") {
		return nil, fmt.Errorf("a gravação não começou (%v). Os detalhes estão em %s", ultimo, ondeFicaORegistro())
	}
	return nil, fmt.Errorf("a gravação não começou (%v). %s", ultimo, dicaDePermissao(permissao))
}

func comecarCom(bin string, o Opcoes, ap Aparelhos, tela EntradaDeTela, saida string) (*Gravacao, error) {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostats"}
	// A voz vai no mesmo aparelho da imagem que a pessoa vê falando: com a
	// webcam, junto da câmera (a boca bate com a fala); sem ela, junto da
	// tela. Microfone numa entrada separada só quando o sistema não junta.
	juntoDaCamera := o.Som && o.Webcam && len(ap.CameraComMicrofone) > 0
	juntoDaTela := o.Som && !o.Webcam && len(tela.ArgsComMicrofone) > 0
	var cano *os.File
	switch {
	case tela.Fonte != nil:
		r, entrada, err := tela.Fonte.Abrir(o.FPS, o.Largura)
		if err != nil {
			tela.Fonte.Fechar()
			return nil, err
		}
		cano = r
		defer cano.Close() // o ffmpeg fica com a cópia dele
		args = append(args, entrada...)
	case juntoDaTela:
		args = append(args, tela.ArgsComMicrofone...)
	default:
		args = append(args, tela.Args...)
	}
	proxima := 1
	cam, mascara, aro, mic := -1, -1, -1, -1
	// O círculo da webcam tem 1/6 da largura do vídeo: numa área pequena,
	// a largura é a da área, e não a do monitor.
	lado := 320
	if o.Largura > 0 {
		lado = o.Largura / 6
	}
	if o.Area != nil {
		if l := larguraDaArea(o); l > 0 {
			lado = max(120, l/6)
		}
	}
	lado -= lado % 2
	if o.Webcam {
		m, a, err := desenharCirculo(lado, 4)
		if err != nil {
			return nil, err
		}
		if juntoDaCamera {
			args = append(args, ap.CameraComMicrofone...)
		} else {
			args = append(args, ap.Camera...)
		}
		cam = proxima
		args = append(args,
			"-framerate", fmt.Sprint(o.FPS), "-loop", "1", "-i", m,
			"-framerate", fmt.Sprint(o.FPS), "-loop", "1", "-i", a,
		)
		mascara, aro = proxima+1, proxima+2
		proxima += 3
	}
	switch {
	case juntoDaTela:
		mic = 0
	case juntoDaCamera:
		mic = cam
	case o.Som:
		args = append(args, ap.Microfone...)
		mic = proxima
	}

	escala := "null"
	if o.Largura > 0 {
		escala = fmt.Sprintf("scale=%d:-2:flags=lanczos", o.Largura)
	}
	recorte := ""
	if a := o.Area; a != nil {
		// O pedaço escolhido, com largura e altura pares (o H.264 exige).
		// Só diminui: uma área pequena fica no tamanho dela, sem esticar.
		recorte = fmt.Sprintf("crop=w='trunc(iw*%.5f/2)*2':h='trunc(ih*%.5f/2)*2':x='trunc(iw*%.5f)':y='trunc(ih*%.5f)',",
			a.L, a.A, a.X, a.Y)
		escala = "null"
		if o.Largura > 0 {
			escala = fmt.Sprintf("scale=w='trunc(min(%d,iw)/2)*2':h=-2:flags=lanczos", o.Largura)
		}
	}
	// fps=N nas entradas ao vivo: a tela e a câmera chegam com relógios
	// diferentes, e sem isso o overlay esperava uma pela outra (5 quadros por
	// segundo em vez de 30).
	grafo := fmt.Sprintf("[0:v]%s%sfps=%d,setpts=PTS-STARTPTS,%s", tela.Antes, recorte, o.FPS, escala)
	if cam >= 0 {
		x, y := posicao(o.Canto)
		// O rosto: recorte quadrado no meio, espelhado (como num espelho), num
		// círculo de 1/6 da largura, com borda branca, a 40 px do canto. O
		// círculo e a borda são duas imagens desenhadas uma vez só: recortar
		// pixel a pixel em cada quadro (geq) derrubava a gravação para 4 q/s.
		grafo += fmt.Sprintf("[tela];"+
			"[%d:v]fps=%d,setpts=PTS-STARTPTS,crop=ih:ih,scale=%d:%d,hflip,format=yuva420p[cam];"+
			"[%d:v]format=gray[m];[cam][m]alphamerge[rosto];"+
			"[%d:v]format=yuva420p[aro];[aro][rosto]overlay=4:4:shortest=1[bolha];"+
			"[tela][bolha]overlay=%s:%s:shortest=1",
			cam, o.FPS, lado, lado, mascara, aro, x, y)
	}
	grafo += ",format=yuv420p[v]"
	if mic >= 0 {
		grafo += fmt.Sprintf(";[%d:a]asetpts=PTS-STARTPTS[a]", mic)
	}
	args = append(args, "-filter_complex", grafo, "-map", "[v]")
	if mic >= 0 {
		args = append(args, "-map", "[a]")
	}
	args = append(args, codificador()...)
	if mic >= 0 {
		args = append(args, "-c:a", "aac", "-b:a", "160k")
	}
	args = append(args, "-movflags", "+faststart", "-y", saida)

	cmd := exec.Command(bin, args...)
	prepararProcesso(cmd)
	if cano != nil {
		cmd.ExtraFiles = []*os.File{cano} // o fd 3 do ffmpeg
	}
	stdin, _ := cmd.StdinPipe()
	var erros strings.Builder
	cmd.Stderr = &erros
	if err := cmd.Start(); err != nil {
		if tela.Fonte != nil {
			tela.Fonte.Fechar()
		}
		return nil, fmt.Errorf("não consegui iniciar o ffmpeg: %w", err)
	}
	g := &Gravacao{cmd: cmd, stdin: stdin, fim: make(chan error, 1), Arquivo: saida, ComSom: o.Som, Inicio: time.Now(), fonte: tela.Fonte}
	acabou := make(chan struct{})
	go func() {
		err := cmd.Wait()
		close(acabou)
		if err != nil && erros.Len() > 0 {
			err = fmt.Errorf("%w: %s", err, ultimaLinha(erros.String()))
		}
		if f := g.fonte; f != nil {
			// A fonte caiu antes de alguém pedir para parar: o motivo é dela,
			// e não o fim do cano que o ffmpeg viu.
			select {
			case <-f.Parou():
				if !g.parando.Load() {
					err = f.Erro()
				}
			default:
			}
			// O ffmpeg já fechou o MP4: agora a fonte pode ir.
			f.Fechar()
		}
		if err == nil && !g.parando.Load() {
			err = errors.New("o ffmpeg parou sem ninguém pedir")
		}
		g.fim <- err
	}()
	if f := g.fonte; f != nil {
		// A fonte caiu no meio: "q" no ffmpeg, para o MP4 fechar com o que já
		// foi gravado (com o microfone, ele não pararia sozinho).
		go func() {
			select {
			case <-f.Parou():
				g.pedirParada()
			case <-acabou:
			}
		}()
	}
	select {
	case err := <-g.fim:
		os.Remove(saida)
		registrar(fmt.Sprintf("ffmpeg %s\n%s", strings.Join(args, " "), erros.String()))
		return nil, err
	case <-time.After(3 * time.Second):
	}
	return g, nil
}

// pedirParada: "q" no ffmpeg, uma vez só.
func (g *Gravacao) pedirParada() {
	g.encerrar.Do(func() {
		io.WriteString(g.stdin, "q")
		g.stdin.Close()
	})
}

// Parar fecha o MP4 direito: "q" no ffmpeg. Matar o processo deixaria o
// arquivo sem o índice, e ele não abriria.
//
// Com uma Fonte (Wayland), a ordem é: o ffmpeg primeiro, que para de ler o
// cano e fecha o MP4; depois o GStreamer; por último a sessão do portal.
// Parar o GStreamer antes deixaria o ffmpeg esperando o microfone, que não
// acaba. Se o ffmpeg não sair em 1 s, a Fonte fecha o cano: o "q" já foi,
// e o fim do cano o faz terminar.
func (g *Gravacao) Parar() error {
	g.parando.Store(true)
	g.pedirParada()
	acabou := false
	if g.fonte != nil {
		select {
		case <-g.fim:
			acabou = true
		case <-time.After(time.Second):
			// Depois do "q", o ffmpeg ainda espera o fim do cano para sair
			// (visto no CI: sem isto, a parada levava 3 s ou mais). O fim do
			// cano também fecha o MP4 quando o quadro não vem.
			g.fonte.Fechar()
		}
	}
	if !acabou {
		select {
		case <-g.fim:
		case <-time.After(10 * time.Second):
			// O "q" não chegou: o SIGINT também fecha o MP4 direito (no
			// Windows não há sinal, e o Signal só falha). Matar é o último
			// recurso.
			g.cmd.Process.Signal(os.Interrupt)
			select {
			case <-g.fim:
			case <-time.After(10 * time.Second):
				g.cmd.Process.Kill()
			}
		}
	}
	if _, err := os.Stat(g.Arquivo); err != nil {
		return errors.New("o arquivo não foi gravado")
	}
	return nil
}

// larguraDaArea: a largura final do vídeo de uma área, em pixels (0 se não
// der para saber).
func larguraDaArea(o Opcoes) int {
	ms := listarMonitores()
	if o.Tela >= len(ms) || o.Area == nil {
		return 0
	}
	l := int(o.Area.L * float64(ms[o.Tela].Largura))
	if o.Largura > 0 && l > o.Largura {
		l = o.Largura
	}
	return l
}

// areaValida descarta a seleção torta ou pequena demais.
func areaValida(a Area) bool {
	return a.L > 0.01 && a.A > 0.01 && a.X >= 0 && a.Y >= 0 && a.X+a.L <= 1.0001 && a.Y+a.A <= 1.0001
}

// Caiu avisa quando o ffmpeg parou sozinho no meio.
func (g *Gravacao) Caiu() <-chan error { return g.fim }

func (g *Gravacao) Tamanho() string {
	if info, err := os.Stat(g.Arquivo); err == nil {
		return fmt.Sprintf("%.1f MB", float64(info.Size())/1e6)
	}
	return ""
}

func ultimaLinha(s string) string {
	linhas := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(linhas[len(linhas)-1])
}

// ffmpeg acha o ffmpeg: primeiro o que vem junto do app, depois o instalado
// (no Linux, o da distribuição).
func ffmpeg() (string, error) {
	for _, p := range locaisDoFfmpeg() {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath(nomeDoFfmpeg()); err == nil {
		return p, nil
	}
	return "", errors.New(semFfmpeg())
}

func listarAparelhos(bin string, args ...string) string {
	cmd := exec.Command(bin, args...)
	prepararProcesso(cmd)
	out, _ := cmd.CombinedOutput()
	return string(out)
}

// desenharCirculo grava duas PNG temporárias: a máscara do rosto (branco
// dentro do círculo) e o aro (disco branco um pouco maior), com a borda
// suavizada para não serrilhar.
func desenharCirculo(lado, espessura int) (string, string, error) {
	dir, err := os.MkdirTemp("", "gravar-tela-")
	if err != nil {
		return "", "", err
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

// suave: 255 dentro do raio, 0 fora, e meio-tom no pixel da borda.
func suave(raio, dist float64) uint8 {
	v := raio - dist + 0.5
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v * 255)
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

func duracao(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}
