package main

// A gravação no Wayland: a tela vem do portal ScreenCast
// (org.freedesktop.portal.ScreenCast, pelo DBus) e chega ao ffmpeg pelo
// GStreamer. O caminho e o porquê estão no começo do wayland.go.
//
// O portal, na ordem: CreateSession, SelectSources (monitor ou janela, o
// cursor desenhado na imagem e persist_mode=2 com o restore_token guardado,
// para não perguntar toda vez), Start (é aqui que o sistema mostra a janela
// de escolha) e OpenPipeWireRemote, que devolve o fd do PipeWire. Cada pedido
// responde depois, pelo sinal Response do objeto Request.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	destinoDoPortal     = "org.freedesktop.portal.Desktop"
	caminhoDoPortal     = "/org/freedesktop/portal/desktop"
	interfaceScreenCast = "org.freedesktop.portal.ScreenCast"
	interfaceRequest    = "org.freedesktop.portal.Request"
	interfaceSession    = "org.freedesktop.portal.Session"
)

// capturaPeloPortal: no Wayland a tela vem do portal.
func capturaPeloPortal() bool { return sessaoWayland(os.Getenv) }

func osRelease() string {
	b, _ := os.ReadFile("/etc/os-release")
	return string(b)
}

func caminhoDaEscolha() string {
	home, _ := os.UserHomeDir()
	return arquivoDaEscolha(os.Getenv, home)
}

// portal é uma conexão própria com o DBus da sessão: a sessão do portal
// pertence a ela e acaba junto quando ela fecha, mesmo se o programa cair.
type portal struct {
	conn     *dbus.Conn
	obj      dbus.BusObject
	sinais   chan *dbus.Signal
	emissor  string
	versao   uint32
	tipos    uint32
	cursores uint32
	sessao   dbus.ObjectPath
	fechar   sync.Once
}

func abrirPortal() (*portal, error) {
	conn, err := dbus.SessionBusPrivate()
	if err != nil {
		return nil, fmt.Errorf("não achei o DBus da sessão (%v)", err)
	}
	if err := conn.Auth(nil); err != nil {
		conn.Close()
		return nil, fmt.Errorf("o DBus da sessão recusou a conexão (%v)", err)
	}
	if err := conn.Hello(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("o DBus da sessão recusou a conexão (%v)", err)
	}
	p := &portal{conn: conn, obj: conn.Object(destinoDoPortal, caminhoDoPortal)}
	v, err := p.obj.GetProperty(interfaceScreenCast + ".version")
	if err != nil {
		conn.Close()
		registrar(fmt.Sprintf("portal: sem o ScreenCast (%v)", err))
		return nil, errors.New(semPortal(osRelease(), os.Getenv("XDG_CURRENT_DESKTOP")))
	}
	p.versao, _ = v.Value().(uint32)
	if v, err := p.obj.GetProperty(interfaceScreenCast + ".AvailableSourceTypes"); err == nil {
		p.tipos, _ = v.Value().(uint32)
	}
	if p.versao >= 2 {
		if v, err := p.obj.GetProperty(interfaceScreenCast + ".AvailableCursorModes"); err == nil {
			p.cursores, _ = v.Value().(uint32)
		}
	}
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(interfaceRequest), dbus.WithMatchMember("Response")); err != nil {
		conn.Close()
		return nil, fmt.Errorf("o DBus da sessão recusou os avisos do portal (%v)", err)
	}
	p.sinais = make(chan *dbus.Signal, 16)
	conn.Signal(p.sinais)
	if nomes := conn.Names(); len(nomes) > 0 {
		p.emissor = strings.ReplaceAll(strings.TrimPrefix(nomes[0], ":"), ".", "_")
	}
	registrar(fmt.Sprintf("portal: ScreenCast versão %d, fontes %d, cursores %d", p.versao, p.tipos, p.cursores))
	return p, nil
}

func novoToken() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "gravartela_" + hex.EncodeToString(b)
}

// pedir chama um método do ScreenCast e espera o Response do pedido.
func (p *portal) pedir(espera time.Duration, metodo string, antes []interface{}, opcoes map[string]dbus.Variant) (map[string]dbus.Variant, error) {
	token := novoToken()
	opcoes["handle_token"] = dbus.MakeVariant(token)
	esperado := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + p.emissor + "/" + token)
	ctx, fim := context.WithTimeout(context.Background(), 30*time.Second)
	defer fim()
	var pedido dbus.ObjectPath
	if err := p.obj.CallWithContext(ctx, interfaceScreenCast+"."+metodo, 0, append(antes, opcoes)...).Store(&pedido); err != nil {
		return nil, fmt.Errorf("o portal recusou o %s (%v)", metodo, err)
	}
	limite := time.After(espera)
	for {
		select {
		case s, ok := <-p.sinais:
			if !ok {
				return nil, errors.New("o DBus da sessão fechou")
			}
			if s.Name != interfaceRequest+".Response" || (s.Path != esperado && s.Path != pedido) {
				continue
			}
			var codigo uint32
			var resultados map[string]dbus.Variant
			if err := dbus.Store(s.Body, &codigo, &resultados); err != nil {
				return nil, fmt.Errorf("resposta estranha do portal ao %s (%v)", metodo, err)
			}
			switch codigo {
			case 0:
				return resultados, nil
			case 1:
				return nil, errCancelado
			}
			return nil, fmt.Errorf("o portal não deixou gravar a tela (%s, código %d)", metodo, codigo)
		case <-limite:
			return nil, fmt.Errorf("o portal não respondeu ao %s", metodo)
		}
	}
}

// escolher abre a sessão e pede a tela. Com a escolha guardada (e o portal
// na versão 4 ou mais), o sistema não pergunta de novo. Volta os fluxos e
// guarda o token novo (cada token vale uma vez só).
func (p *portal) escolher(guardada *escolhaDoPortal) ([]fluxoDoPortal, error) {
	r, err := p.pedir(30*time.Second, "CreateSession", nil, map[string]dbus.Variant{
		"session_handle_token": dbus.MakeVariant(novoToken()),
	})
	if err != nil {
		return nil, err
	}
	s, _ := r["session_handle"].Value().(string)
	if s == "" {
		return nil, errors.New("o portal não abriu a sessão de captura")
	}
	p.sessao = dbus.ObjectPath(s)

	opcoes := map[string]dbus.Variant{
		"types":    dbus.MakeVariant(tiposPedidos(p.tipos)),
		"multiple": dbus.MakeVariant(false),
	}
	if c := modoDoCursor(p.versao, p.cursores); c != 0 {
		opcoes["cursor_mode"] = dbus.MakeVariant(c)
	}
	if p.versao >= 4 {
		opcoes["persist_mode"] = dbus.MakeVariant(uint32(2))
		if guardada != nil {
			opcoes["restore_token"] = dbus.MakeVariant(guardada.Token)
		}
	}
	if _, err := p.pedir(30*time.Second, "SelectSources", []interface{}{p.sessao}, opcoes); err != nil {
		return nil, err
	}
	// A janela de escolha do sistema espera a pessoa: tempo de sobra.
	r, err = p.pedir(10*time.Minute, "Start", []interface{}{p.sessao, ""}, map[string]dbus.Variant{})
	if err != nil {
		return nil, err
	}
	fs := lerFluxos(r["streams"])
	if len(fs) == 0 {
		return nil, errors.New("o portal não entregou nenhuma tela")
	}
	f := fs[0]
	registrar(fmt.Sprintf("portal: nó %d, tipo %d, %d×%d em %d,%d (de %d fluxos)", f.No, f.Tipo, f.Largura, f.Altura, f.X, f.Y, len(fs)))
	nova := (*escolhaDoPortal)(nil)
	if t, _ := r["restore_token"].Value().(string); t != "" {
		nova = &escolhaDoPortal{Token: t, Tipo: f.Tipo, Largura: f.Largura, Altura: f.Altura}
	}
	if err := gravarEscolha(caminhoDaEscolha(), nova); err != nil {
		registrar(fmt.Sprintf("portal: não guardei a escolha (%v)", err))
	}
	return fs, nil
}

// abrirPipeWire: o fd do PipeWire em que só os nós desta sessão aparecem.
func (p *portal) abrirPipeWire() (*os.File, error) {
	ctx, fim := context.WithTimeout(context.Background(), 30*time.Second)
	defer fim()
	var fd dbus.UnixFD
	err := p.obj.CallWithContext(ctx, interfaceScreenCast+".OpenPipeWireRemote", 0, p.sessao, map[string]dbus.Variant{}).Store(&fd)
	if err != nil {
		return nil, fmt.Errorf("o portal não abriu o PipeWire (%v)", err)
	}
	return os.NewFile(uintptr(fd), "pipewire"), nil
}

// fecharSessao encerra a sessão do portal (o ícone de "gravando" do sistema
// some) e a conexão.
func (p *portal) fecharSessao() {
	p.fechar.Do(func() {
		if p.sessao != "" {
			ctx, fim := context.WithTimeout(context.Background(), 5*time.Second)
			p.conn.Object(destinoDoPortal, p.sessao).CallWithContext(ctx, interfaceSession+".Close", 0)
			fim()
		}
		p.conn.Close()
	})
}

// gstreamerQueFalta: o programa e os elementos do GStreamer que não estão
// instalados.
func gstreamerQueFalta() []string {
	if !existe("gst-launch-1.0") {
		return []string{"o gst-launch-1.0"}
	}
	if !existe("gst-inspect-1.0") {
		return nil // sem como conferir; o gst-launch-1.0 avisa se faltar
	}
	var falta []string
	for _, e := range elementosDoGstreamer {
		if exec.Command("gst-inspect-1.0", e).Run() != nil {
			falta = append(falta, "o "+e)
		}
	}
	return falta
}

// prepararWayland pede a tela ao portal e mede a imagem. Volta a fonte da
// gravação, pronta para ligar depois da contagem.
func prepararWayland() (*pontePipeWire, error) {
	if falta := gstreamerQueFalta(); len(falta) > 0 {
		return nil, errors.New(faltaGstreamer(falta, osRelease()))
	}
	p, err := abrirPortal()
	if err != nil {
		return nil, err
	}
	fs, err := p.escolher(lerEscolha(caminhoDaEscolha()))
	if err != nil {
		p.fecharSessao()
		return nil, err
	}
	f := fs[0]
	l, a, err := p.medir(f.No)
	if err != nil {
		registrar(fmt.Sprintf("portal: a sonda não mediu a imagem (%v); vale o tamanho do portal", err))
		l, a = f.Largura, f.Altura
	}
	if l <= 0 || a <= 0 {
		p.fecharSessao()
		return nil, errors.New("não consegui saber o tamanho da tela que o portal entregou")
	}
	return &pontePipeWire{portal: p, no: f.No, largura: l, altura: a, parou: make(chan struct{})}, nil
}

// medir: o tamanho de verdade da imagem, em pixels, por um quadro só.
func (p *portal) medir(no uint32) (int, int, error) {
	pw, err := p.abrirPipeWire()
	if err != nil {
		return 0, 0, err
	}
	defer pw.Close()
	ctx, fim := context.WithTimeout(context.Background(), 10*time.Second)
	defer fim()
	cmd := exec.CommandContext(ctx, "gst-launch-1.0", argsDaSonda(no)...)
	cmd.ExtraFiles = []*os.File{pw}
	out, err := cmd.CombinedOutput()
	if l, a, ok := tamanhoNasCaps(string(out)); ok {
		registrar(fmt.Sprintf("portal: a imagem tem %d×%d", l, a))
		return l, a, nil
	}
	return 0, 0, fmt.Errorf("%v: %s", err, ultimaLinha(string(out)))
}

// pontePipeWire é a Fonte da gravação no Wayland: o gst-launch-1.0 lendo o
// nó do portal e escrevendo os quadros crus num cano que o ffmpeg lê.
type pontePipeWire struct {
	portal          *portal
	no              uint32
	largura, altura int

	gst    *exec.Cmd
	erros  saidaComTrava
	parou  chan struct{}
	erro   error
	fechar sync.Once
}

// saidaComTrava junta o que o gst-launch-1.0 escreve.
type saidaComTrava struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *saidaComTrava) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *saidaComTrava) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (f *pontePipeWire) Abrir(fps, largura int) (*os.File, []string, error) {
	pw, err := f.portal.abrirPipeWire()
	if err != nil {
		return nil, nil, err
	}
	defer pw.Close()
	r, w, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	defer w.Close()
	l, a := tamanhoTravado(f.largura, f.altura, largura)
	args := argsDoGstreamer(f.no, fps, l, a)
	f.gst = exec.Command("gst-launch-1.0", args...)
	f.gst.ExtraFiles = []*os.File{pw, w} // fd 3 e fd 4
	f.gst.Stdout = &f.erros
	f.gst.Stderr = &f.erros
	if err := f.gst.Start(); err != nil {
		r.Close()
		return nil, nil, fmt.Errorf("não consegui iniciar o gst-launch-1.0: %w", err)
	}
	registrar("gst-launch-1.0 " + strings.Join(args, " "))
	go func() {
		err := f.gst.Wait()
		if err != nil {
			if saida := strings.TrimSpace(f.erros.String()); saida != "" {
				registrar("gst-launch-1.0: " + saida)
				err = fmt.Errorf("a captura do Wayland parou (%s)", ultimaLinha(saida))
			} else {
				err = fmt.Errorf("a captura do Wayland parou (%v)", err)
			}
		} else {
			err = errors.New("a captura do Wayland terminou")
		}
		f.erro = err
		close(f.parou)
	}()
	return r, argsDoRawvideo(l, a, fps), nil
}

func (f *pontePipeWire) Parou() <-chan struct{} { return f.parou }

func (f *pontePipeWire) Erro() error {
	select {
	case <-f.parou:
		return f.erro
	default:
		return nil
	}
}

// Fechar vem depois que o ffmpeg já fechou o MP4: o GStreamer recebe o
// SIGINT (com o -e, termina o fluxo direito), e a sessão do portal acaba.
func (f *pontePipeWire) Fechar() {
	f.fechar.Do(func() {
		if f.gst != nil && f.gst.Process != nil {
			select {
			case <-f.parou:
			default:
				f.gst.Process.Signal(syscall.SIGINT)
				select {
				case <-f.parou:
				case <-time.After(3 * time.Second):
					f.gst.Process.Kill()
					<-f.parou
				}
			}
		}
		f.portal.fecharSessao()
	})
}

// escolherPeloPortal: o item "Escolher tela ou janela…" do menu. Abre a
// janela do sistema sem a escolha antiga, guarda a nova e fecha a sessão na
// hora (sem ela aberta, o sistema não mostra que a tela está sendo gravada).
func escolherPeloPortal() (string, error) {
	p, err := abrirPortal()
	if err != nil {
		return "", err
	}
	defer p.fecharSessao()
	if p.versao < 4 {
		return tituloDoPortal(nil), errors.New("o portal de captura desta sessão não guarda a escolha: " +
			"a janela de escolha do sistema aparece a cada gravação")
	}
	if _, err := p.escolher(nil); err != nil {
		return tituloDoPortal(lerEscolha(caminhoDaEscolha())), err
	}
	return tituloDoPortal(lerEscolha(caminhoDaEscolha())), nil
}

// tituloDaEscolhaGuardada: o título do item do portal no menu.
func tituloDaEscolhaGuardada() string { return tituloDoPortal(lerEscolha(caminhoDaEscolha())) }

// descreverCaptura: o que o -listar mostra no Wayland, sem abrir a janela de
// escolha (abrir é só na hora de gravar).
func descreverCaptura() string {
	if !capturaPeloPortal() {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "sessão: Wayland (%s); a tela vem do portal ScreenCast\n", os.Getenv("XDG_CURRENT_DESKTOP"))
	if p, err := abrirPortal(); err != nil {
		fmt.Fprintf(&b, "portal: %v\n", err)
	} else {
		fmt.Fprintf(&b, "portal: ScreenCast versão %d, fontes %d (1 monitor, 2 janela), cursores %d (2 embutido)\n", p.versao, p.tipos, p.cursores)
		p.fecharSessao()
	}
	if falta := gstreamerQueFalta(); len(falta) > 0 {
		fmt.Fprintf(&b, "GStreamer: %s\n", faltaGstreamer(falta, osRelease()))
	} else {
		fmt.Fprintln(&b, "GStreamer: gst-launch-1.0 e pipewiresrc instalados")
	}
	fmt.Fprintf(&b, "escolha guardada: %s\n", tituloDaEscolhaGuardada())
	fmt.Fprintf(&b, "câmera: %s\n", escolherCamera(camerasDoSistema()))
	return b.String()
}
