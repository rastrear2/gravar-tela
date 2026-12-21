// Gravar Tela: grava a tela, com ou sem áudio e com a webcam num círculo no
// canto, para vídeos explicativos. Roda no Mac (barra de menus), no Windows
// e no Linux, com X11 ou Wayland (bandeja, ao lado do relógio).
//
// Sem argumentos abre o menu. No Terminal:
//
//	gravar-tela -terminal                 grava a tela principal, sem áudio; Enter para
//	gravar-tela -terminal -som -webcam    com microfone e webcam
//	gravar-tela -terminal -tela 1         a segunda tela
//	gravar-tela -terminal -duracao 90s    para sozinho (também para com kill -TERM)
//	gravar-tela -terminal -contagem 3     mostra o 3, 2, 1 antes de começar
//
// Licença: GPL-3.0 (ver LICENSE). Leva junto o ffmpeg, também GPL (no Linux,
// usa o da distribuição).
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func terminal(o Opcoes, mostrar bool, limite time.Duration) {
	fmt.Println("Preparando a gravação...")
	contando = func(n int) { fmt.Printf("  começa em %d...\n", n) }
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
		// Sem teclado (em segundo plano) o stdin já vem fechado: aí só o sinal
		// (kill -TERM) ou o -duracao param, não o fim do stdin.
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
				mostrarArquivo(g.Arquivo)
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
	noTerminal := flag.Bool("terminal", false, "grava pelo Terminal, sem o menu")
	tela := flag.Int("tela", 0, "qual monitor gravar, pelo número do -listar (0 = o principal)")
	som := flag.Bool("som", false, "grava também o microfone")
	webcam := flag.Bool("webcam", false, "mostra a webcam num círculo no canto")
	canto := flag.String("canto", "dir-baixo", "canto da webcam: dir-baixo, esq-baixo, dir-cima, esq-cima")
	fps := flag.Int("fps", 30, "quadros por segundo")
	largura := flag.Int("largura", 1920, "largura do vídeo (0 = tamanho real da tela)")
	saida := flag.String("saida", "", "arquivo de saída (padrão: a pasta dos vídeos)")
	mostrar := flag.Bool("mostrar", true, "mostra o arquivo quando termina")
	contagem := flag.Int("contagem", 0, "segundos do 3, 2, 1 na tela antes de gravar (o menu usa 3)")
	limite := flag.Duration("duracao", 0, "para sozinho depois desse tempo (ex.: 90s, 5m)")
	listar := flag.Bool("listar", false, "mostra o ffmpeg, a pasta dos vídeos e os aparelhos encontrados")
	flag.Parse()

	switch {
	case *listar:
		bin, err := ffmpeg()
		if err != nil {
			sair(err.Error())
		}
		fmt.Println("ffmpeg:", bin)
		fmt.Println("vídeos em:", pastaDosVideos())
		if d := descreverCaptura(); d != "" {
			// No Wayland a tela é escolhida na janela do sistema, na hora de
			// gravar: aqui só o que dá para saber sem abri-la.
			fmt.Print(d)
			return
		}
		for i, m := range listarMonitores() {
			fmt.Printf("monitor %d: %s, %d×%d\n", i, m.Rotulo(), m.Largura, m.Altura)
		}
		ap, err := aparelhos(bin, *tela, true, true)
		if err != nil {
			fmt.Println("aviso:", err)
		}
		fmt.Printf("tela: %v\ncâmera: %v\nmicrofone: %v\n", ap.Telas, ap.Camera, ap.Microfone)
	case *noTerminal:
		terminal(Opcoes{Tela: *tela, Som: *som, Webcam: *webcam, Canto: *canto, Largura: *largura, FPS: *fps, Saida: *saida, Contagem: *contagem}, *mostrar, *limite)
	default:
		barraDeMenus()
	}
}
