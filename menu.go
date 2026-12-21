package main

import (
	"errors"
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
		// O que gravar: um monitor inteiro (pela ordem de listarMonitores) ou
		// uma área, escolhida com o mouse na hora de gravar.
		tela, comArea := 0, false
		var area *Area // a área escolhida (com comArea), na tela `tela`
		monitores := monitoresOuPadrao(listarMonitores())
		// No Wayland, o que gravar é escolhido na janela do próprio sistema
		// (o portal): os monitores pelo nome e a área livre saem do menu.
		naWayland := capturaPeloPortal()

		parado := func() { mostrarEstado("⏺ Gravar", corParado, "Gravar Tela: parado") }
		parado()
		// A contagem sem janela (Wayland sem o XWayland) pisca o ícone.
		contando = func(n int) {
			cor := corGravar
			if n%2 == 0 {
				cor = corApagado
			}
			mostrarEstado(fmt.Sprintf("⏳ %d", n), cor, fmt.Sprintf("Gravar Tela: começa em %d", n))
		}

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
		// Os itens dos monitores são criados de uma vez e escondidos quando
		// sobram: o menu da bandeja não insere item no meio depois.
		itensDaTela := make([]*systray.MenuItem, maxMonitores)
		for i := range itensDaTela {
			itensDaTela[i] = systray.AddMenuItemCheckbox("Tela", "Grava esta tela inteira", false)
			itensDaTela[i].Hide()
		}
		itemPortal := systray.AddMenuItem(tituloDaEscolhaGuardada(), "Abre a janela do sistema para escolher a tela inteira ou uma janela; a escolha fica guardada")
		if !naWayland {
			itemPortal.Hide()
		}
		escolhaDoPortal := make(chan error)
		escolhendo := false
		itemArea := systray.AddMenuItemCheckbox(tituloDaArea(nil, nil), "Abre a seleção: clique numa janela ou arraste um retângulo; só ele entra no vídeo", false)
		marcarTela := func() {
			if naWayland {
				for _, item := range itensDaTela {
					item.Hide()
				}
				itemArea.Uncheck()
				itemArea.SetTitle("Área da tela: no Wayland, ainda não")
				itemArea.SetTooltip(avisoDaAreaNoWayland)
				itemArea.Disable()
				return
			}
			for i, item := range itensDaTela {
				if i >= len(monitores) {
					item.Hide()
					continue
				}
				item.SetTitle(monitores[i].Rotulo())
				item.Show()
				if !comArea && i == tela {
					item.Check()
				} else {
					item.Uncheck()
				}
			}
			if comArea {
				itemArea.Check()
			} else {
				itemArea.Uncheck()
			}
			var m *Monitor
			if tela < len(monitores) {
				m = &monitores[tela]
			}
			if comArea {
				itemArea.SetTitle(tituloDaArea(area, m))
			} else {
				itemArea.SetTitle(tituloDaArea(nil, nil))
			}
		}
		// A seleção abre na hora do clique no item, e a área fica guardada
		// para o Gravar: marcar o item e só ver algo ao gravar parecia que o
		// clique não tinha feito nada (21/12/2026).
		type escolha struct {
			tela int
			area Area
			ok   bool
		}
		areaEscolhida := make(chan escolha)
		selecionando := false
		marcarTela()
		cliqueNaTela := make(chan int)
		for i, item := range itensDaTela {
			go func(i int, item *systray.MenuItem) {
				for range item.ClickedCh {
					cliqueNaTela <- i
				}
			}(i, item)
		}
		// Monitor ligado ou desligado com o app aberto: a lista se refaz.
		novaLista := make(chan []Monitor)
		if !naWayland {
			go func() {
				for range time.Tick(4 * time.Second) {
					novaLista <- monitoresOuPadrao(listarMonitores())
				}
			}()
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
			for _, item := range itensDaTela {
				item.Enable()
			}
			if !naWayland {
				itemArea.Enable()
			}
			itemPortal.Enable()
			webcam.Enable()
			cantoMenu.Enable()
			contagem.Enable()
		}

		iniciar := func(som bool, tela int, area *Area) {
			mu.Lock()
			if atual != nil {
				mu.Unlock()
				return
			}
			mu.Unlock()
			for _, item := range append([]*systray.MenuItem{comSom, semSom, itemArea, itemPortal, webcam, cantoMenu, contagem}, itensDaTela...) {
				item.Disable()
			}
			registrar(fmt.Sprintf("gravar: som=%v tela=%d área=%+v", som, tela, area))
			segundos := 0
			if comContagem {
				segundos = 3
			}
			mostrarEstado("⏳ Preparando…", corApagado, "Gravar Tela: preparando")
			g, err := Comecar(Opcoes{Tela: tela, Area: area, Som: som, Webcam: comWebcam, Canto: canto, Largura: 1920, FPS: 30,
				Contagem: segundos,
				Comecou:  func() { mostrarEstado("🔴 REC 00:00", corGravar, "Gravando") },
			})
			if err != nil {
				if errors.Is(err, errCancelado) {
					registrar("gravar: a escolha da tela foi cancelada")
				} else {
					alertar("Gravar Tela: não gravou", err.Error())
				}
				ocioso()
				if naWayland {
					itemPortal.SetTitle(tituloDaEscolhaGuardada())
				}
				return
			}
			if naWayland {
				// O portal devolve um token novo a cada gravação.
				itemPortal.SetTitle(tituloDaEscolhaGuardada())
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
			if area != nil {
				modo += ", só a área escolhida"
				marcas += " ⬚"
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
				go iniciar(true, tela, areaSeHouver(comArea, area))
			case <-semSom.ClickedCh:
				go iniciar(false, tela, areaSeHouver(comArea, area))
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
			case i := <-cliqueNaTela:
				tela, comArea = i, false
				marcarTela()
			case <-itemPortal.ClickedCh:
				if escolhendo {
					continue
				}
				escolhendo = true
				itemPortal.Disable()
				comSom.Disable()
				semSom.Disable()
				registrar("menu: escolher tela ou janela pelo portal")
				go func() {
					titulo, err := escolherPeloPortal()
					if titulo != "" {
						itemPortal.SetTitle(titulo)
					}
					escolhaDoPortal <- err
				}()
			case err := <-escolhaDoPortal:
				escolhendo = false
				if err != nil && !errors.Is(err, errCancelado) {
					alertar("Gravar Tela", err.Error())
				}
				itemPortal.Enable()
				comSom.Enable()
				semSom.Enable()
			case <-itemArea.ClickedCh:
				if naWayland || selecionando {
					continue
				}
				selecionando = true
				registrar("menu: escolher uma área")
				go func() {
					t, a, ok := selecionarArea()
					areaEscolhida <- escolha{t, a, ok}
				}()
			case e := <-areaEscolhida:
				selecionando = false
				if e.ok {
					tela, comArea = e.tela, true
					a := e.area
					area = &a
				}
				// Esc: fica como estava.
				marcarTela()
			case ms := <-novaLista:
				if mesmosMonitores(ms, monitores) {
					continue
				}
				// Continua marcado o mesmo monitor, mesmo que a ordem mude; se
				// ele foi desligado, volta para o principal.
				escolhido := monitores[min(tela, len(monitores)-1)]
				tela = 0
				for i, m := range ms {
					if m.ID == escolhido.ID && m.Nome == escolhido.Nome {
						tela = i
					}
				}
				monitores = ms
				if comArea {
					// A área era de um monitor que pode ter mudado de lugar.
					comArea, area = false, nil
				}
				marcarTela()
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

const maxMonitores = 6

// monitoresOuPadrao: sem conseguir listar, fica a tela principal.
func monitoresOuPadrao(ms []Monitor) []Monitor {
	if len(ms) == 0 {
		return []Monitor{{Nome: "Tela principal"}}
	}
	if len(ms) > maxMonitores {
		ms = ms[:maxMonitores]
	}
	return ms
}

func mesmosMonitores(a, b []Monitor) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func areaSeHouver(comArea bool, a *Area) *Area {
	if !comArea || a == nil {
		return nil
	}
	c := *a
	return &c
}

// tituloDaArea: "Uma área da tela…" ou a área escolhida, com o tamanho.
func tituloDaArea(a *Area, m *Monitor) string {
	if a == nil || m == nil {
		return "Escolher uma área da tela…"
	}
	return fmt.Sprintf("Área de %d × %d em %s (clique para trocar)",
		int(a.L*float64(m.Largura)), int(a.A*float64(m.Altura)), m.Nome)
}
