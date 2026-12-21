package main

import (
	"fmt"
	"image/color"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"fyne.io/systray"
)

// mostrarEstado: no Mac, o texto ao lado do relógio; no Windows, a cor do
// ícone na bandeja. A dica (passar o mouse) vale nos dois.
func mostrarEstado(titulo string, cor color.NRGBA, dica string) {
	if temTituloNaBarra {
		systray.SetTitle(titulo)
	} else {
		systray.SetIcon(iconeDaBandeja(cor))
	}
	systray.SetTooltip(dica)
}

func barraDeMenus() {
	systray.Run(func() {
		var mu sync.Mutex
		var atual *Gravacao
		tela := 0
		duasTelas := quantasTelas() >= 2

		parado := func() { mostrarEstado("⏺ Gravar", corParado, "Gravar Tela: parado") }
		parado()

		comSom := systray.AddMenuItem("Gravar com áudio (microfone)", "Grava a tela e o microfone")
		semSom := systray.AddMenuItem("Gravar sem áudio", "Grava só a tela")
		parar := systray.AddMenuItem("Parar e salvar", "Para e salva o vídeo")
		parar.Disable()
		systray.AddSeparator()
		contagem := systray.AddMenuItemCheckbox("Contagem 3, 2, 1 antes de gravar", "Um aviso grande no meio da tela; não entra no vídeo", true)
		comContagem := true
		webcam := systray.AddMenuItemCheckbox("Mostrar a webcam no canto", "O seu rosto num círculo, por cima da tela", false)
		cantoMenu := systray.AddMenuItem("Canto da webcam", "")
		cantos := []struct{ chave, nome string }{
			{"dir-baixo", "Embaixo à direita"}, {"esq-baixo", "Embaixo à esquerda"},
			{"dir-cima", "Em cima à direita"}, {"esq-cima", "Em cima à esquerda"},
		}
		itensDoCanto := make([]*systray.MenuItem, len(cantos))
		for i, c := range cantos {
			itensDoCanto[i] = cantoMenu.AddSubMenuItemCheckbox(c.nome, "", i == 0)
		}
		canto, comWebcam := "dir-baixo", false
		cliqueNoCanto := make(chan int)
		for i, item := range itensDoCanto {
			go func(i int, item *systray.MenuItem) {
				for range item.ClickedCh {
					cliqueNoCanto <- i
				}
			}(i, item)
		}
		systray.AddSeparator()
		telaUm := systray.AddMenuItemCheckbox("Tela principal", "", true)
		telaDois := systray.AddMenuItemCheckbox("Segunda tela (monitor externo)", "", false)
		if !duasTelas {
			telaDois.Disable()
		}
		systray.AddSeparator()
		pasta := systray.AddMenuItem("Abrir a pasta dos vídeos", pastaDosVideos())
		fechar := systray.AddMenuItem("Sair", "")

		// Encerrado pelo sistema ou por outro programa no meio de uma gravação:
		// salva antes de sair, em vez de largar o ffmpeg gravando sem dono.
		sinais := make(chan os.Signal, 1)
		signal.Notify(sinais, os.Interrupt, syscall.SIGTERM)

		ocioso := func() {
			parado()
			comSom.Enable()
			semSom.Enable()
			parar.Disable()
			telaUm.Enable()
			if duasTelas {
				telaDois.Enable()
			}
			webcam.Enable()
			cantoMenu.Enable()
			contagem.Enable()
		}

		iniciar := func(som bool) {
			mu.Lock()
			if atual != nil {
				mu.Unlock()
				return
			}
			mu.Unlock()
			for _, item := range []*systray.MenuItem{comSom, semSom, telaUm, telaDois, webcam, cantoMenu, contagem} {
				item.Disable()
			}
			segundos := 0
			if comContagem {
				segundos = 3
			}
			mostrarEstado("⏳ Preparando…", corApagado, "Gravar Tela: preparando")
			g, err := Comecar(Opcoes{Tela: tela, Som: som, Webcam: comWebcam, Canto: canto, Largura: 1920, FPS: 30,
				Contagem: segundos,
				Comecou:  func() { mostrarEstado("🔴 REC 00:00", corGravar, "Gravando") },
			})
			if err != nil {
				alertar("Gravar Tela: não gravou", err.Error())
				ocioso()
				return
			}
			mu.Lock()
			atual = g
			mu.Unlock()
			parar.Enable()
			modo, marcas := "sem áudio", ""
			if som {
				modo, marcas = "com áudio", " 🎙"
			}
			if comWebcam {
				modo += " e webcam"
				marcas += " 📷"
			}
			avisar("Gravando "+modo, "Para parar: Gravar Tela › Parar e salvar")
			mostrarEstado("🔴 REC 00:00"+marcas, corGravar, "Gravando "+modo)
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
						bolinha, cor := "🔴", corGravar
						if !aceso {
							bolinha, cor = "⚪️", corApagado
						}
						tempo := duracao(time.Since(g.Inicio))
						mostrarEstado(fmt.Sprintf("%s REC %s%s", bolinha, tempo, marcas), cor, "Gravando "+modo+": "+tempo)
					case err := <-g.Caiu():
						mu.Lock()
						minha := atual == g
						if minha {
							atual = nil
						}
						mu.Unlock()
						if minha {
							alertar("A gravação parou sozinha", fmt.Sprint(err))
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
		salvar := func(g *Gravacao) {
			if err := g.Parar(); err != nil {
				alertar("Gravar Tela", err.Error())
				return
			}
			avisar("Vídeo salvo", fmt.Sprintf("%s · %s · %s", filepath.Base(g.Arquivo), duracao(time.Since(g.Inicio)), g.Tamanho()))
			mostrarArquivo(g.Arquivo)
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
				mostrarEstado("💾 Salvando…", corApagado, "Gravar Tela: salvando")
				parar.Disable()
				go func() {
					salvar(g)
					ocioso()
				}()
			case <-contagem.ClickedCh:
				comContagem = !comContagem
				if comContagem {
					contagem.Check()
				} else {
					contagem.Uncheck()
				}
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
			case <-telaUm.ClickedCh:
				tela = 0
				telaUm.Check()
				telaDois.Uncheck()
			case <-telaDois.ClickedCh:
				tela = 1
				telaDois.Check()
				telaUm.Uncheck()
			case <-pasta.ClickedCh:
				abrirPasta(pastaDosVideos())
			case <-fechar.ClickedCh:
				if g := pararAtual(); g != nil {
					salvar(g)
				}
				systray.Quit()
				return
			case <-sinais:
				if g := pararAtual(); g != nil {
					salvar(g)
				}
				systray.Quit()
				return
			}
		}
	}, func() {})
}
