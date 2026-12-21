package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestArquivoDaEscolha(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if got := arquivoDaEscolha(env(nil), "/home/ana"); got != "/home/ana/.config/gravar-tela/wayland.json" {
		t.Errorf("sem XDG_CONFIG_HOME: %s", got)
	}
	if got := arquivoDaEscolha(env(map[string]string{"XDG_CONFIG_HOME": "/cfg"}), "/home/ana"); got != "/cfg/gravar-tela/wayland.json" {
		t.Errorf("com XDG_CONFIG_HOME: %s", got)
	}
	// Caminho relativo não vale (a especificação do XDG manda ignorar).
	if got := arquivoDaEscolha(env(map[string]string{"XDG_CONFIG_HOME": "cfg"}), "/home/ana"); got != "/home/ana/.config/gravar-tela/wayland.json" {
		t.Errorf("relativo: %s", got)
	}
}

func TestEscolhaGuardada(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "gravar-tela", "wayland.json")
	if lerEscolha(caminho) != nil {
		t.Fatal("sem arquivo, sem escolha")
	}
	e := &escolhaDoPortal{Token: "abc-123", Tipo: fonteMonitor, Largura: 1920, Altura: 1080}
	if err := gravarEscolha(caminho, e); err != nil {
		t.Fatal(err)
	}
	if got := lerEscolha(caminho); !reflect.DeepEqual(got, e) {
		t.Errorf("leu %+v, gravou %+v", got, e)
	}
	if info, err := os.Stat(caminho); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("o token é só do usuário: %v %v", info.Mode(), err)
	}
	if err := gravarEscolha(caminho, nil); err != nil {
		t.Fatal(err)
	}
	if lerEscolha(caminho) != nil {
		t.Error("escolher de novo apaga a escolha")
	}
	if err := gravarEscolha(caminho, nil); err != nil {
		t.Errorf("apagar o que não existe não é erro: %v", err)
	}
	os.WriteFile(caminho, []byte("{estragado"), 0o600)
	if lerEscolha(caminho) != nil {
		t.Error("arquivo estragado vale como sem escolha")
	}
}

func TestTituloDoPortal(t *testing.T) {
	for _, c := range []struct {
		e    *escolhaDoPortal
		quer string
	}{
		{nil, "Escolher tela ou janela…"},
		{&escolhaDoPortal{Token: "x", Tipo: fonteMonitor, Largura: 2560, Altura: 1440}, "Tela inteira de 2560 × 1440 (clique para escolher de novo)"},
		{&escolhaDoPortal{Token: "x", Tipo: fonteJanela, Largura: 800, Altura: 600}, "Uma janela de 800 × 600 (clique para escolher de novo)"},
		{&escolhaDoPortal{Token: "x"}, "Tela escolhida (clique para escolher de novo)"},
	} {
		if got := tituloDoPortal(c.e); got != c.quer {
			t.Errorf("%+v: %q, queria %q", c.e, got, c.quer)
		}
	}
}

func TestTiposECursor(t *testing.T) {
	if got := tiposPedidos(0); got != 3 {
		t.Errorf("sem a propriedade: %d", got)
	}
	if got := tiposPedidos(7); got != 3 {
		t.Errorf("monitor, janela e virtual: %d", got)
	}
	if got := tiposPedidos(1); got != 1 {
		t.Errorf("só monitor: %d", got)
	}
	if got := tiposPedidos(4); got != 1 {
		t.Errorf("só virtual: %d", got)
	}
	if got := modoDoCursor(4, 7); got != cursorEmbutido {
		t.Errorf("com o embutido: %d", got)
	}
	if got := modoDoCursor(4, 1); got != 0 {
		t.Errorf("sem o embutido: %d", got)
	}
	if got := modoDoCursor(1, 7); got != 0 {
		t.Errorf("versão 1 não tem cursor_mode: %d", got)
	}
}

// O Response do Start passa pelo codificador e pelo decodificador do godbus,
// como chegaria do barramento.
func TestLerFluxosDoStart(t *testing.T) {
	type fluxo struct {
		No    uint32
		Props map[string]dbus.Variant
	}
	streams := []fluxo{
		{57, map[string]dbus.Variant{
			"source_type":     dbus.MakeVariant(uint32(fonteMonitor)),
			"size":            dbus.MakeVariant(struct{ L, A int32 }{1280, 720}),
			"position":        dbus.MakeVariant(struct{ X, Y int32 }{1920, 0}),
			"id":              dbus.MakeVariant("0"),
			"pipewire-serial": dbus.MakeVariant(uint64(4242)),
		}},
		{58, map[string]dbus.Variant{}},
	}
	corpo := []interface{}{uint32(0), map[string]dbus.Variant{
		"streams":       dbus.MakeVariant(streams),
		"restore_token": dbus.MakeVariant("tok"),
	}}
	msg := &dbus.Message{Type: dbus.TypeSignal, Headers: map[dbus.HeaderField]dbus.Variant{
		dbus.FieldPath:      dbus.MakeVariant(dbus.ObjectPath("/org/freedesktop/portal/desktop/request/1_42/gravartela_1")),
		dbus.FieldInterface: dbus.MakeVariant(interfaceRequestDeTeste),
		dbus.FieldMember:    dbus.MakeVariant("Response"),
		dbus.FieldSignature: dbus.MakeVariant(dbus.SignatureOf(corpo...)),
	}, Body: corpo}
	var buf bytes.Buffer
	if err := msg.EncodeTo(&buf, binary.LittleEndian); err != nil {
		t.Fatal(err)
	}
	lido, err := dbus.DecodeMessage(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var codigo uint32
	var resultados map[string]dbus.Variant
	if err := dbus.Store(lido.Body, &codigo, &resultados); err != nil {
		t.Fatal(err)
	}
	fs := lerFluxos(resultados["streams"])
	quer := []fluxoDoPortal{
		{No: 57, Tipo: fonteMonitor, Largura: 1280, Altura: 720, X: 1920, Y: 0, Serial: 4242},
		{No: 58},
	}
	if !reflect.DeepEqual(fs, quer) {
		t.Errorf("fluxos:\n %+v\nqueria\n %+v", fs, quer)
	}
	if fs := lerFluxos(dbus.MakeVariant("nada")); len(fs) != 0 {
		t.Errorf("valor estranho: %+v", fs)
	}
}

const interfaceRequestDeTeste = "org.freedesktop.portal.Request"

func TestTamanhoNasCaps(t *testing.T) {
	saida := `Setting pipeline to PAUSED ...
Pipeline is live and does not need PREROLL ...
/GstPipeline:pipeline0/GstPipeWireSrc:pipewiresrc0.GstPad:src: caps = video/x-raw, format=(string)BGRx, width=(int)2560, height=(int)1600, framerate=(fraction)0/1, max-framerate=(fraction)60/1
/GstPipeline:pipeline0/GstVideoConvert:videoconvert0.GstPad:src: caps = video/x-raw, format=(string)BGRx, width=(int)2560, height=(int)1600
Got EOS from element "pipeline0".`
	l, a, ok := tamanhoNasCaps(saida)
	if !ok || l != 2560 || a != 1600 {
		t.Errorf("caps: %d×%d %v", l, a, ok)
	}
	if _, _, ok := tamanhoNasCaps("ERROR: from element /GstPipeline:pipeline0/GstPipeWireSrc:pipewiresrc0: target not found"); ok {
		t.Error("sem caps, sem tamanho")
	}
}

func TestTamanhoTravado(t *testing.T) {
	for _, c := range []struct{ l, a, largura, ql, qa int }{
		{3840, 2160, 1920, 1920, 1080},
		{1280, 720, 1920, 1280, 720}, // não estica
		{1366, 768, 0, 1366, 768},
		{1001, 751, 0, 1000, 750}, // pares, para o H.264
		{2560, 1600, 1920, 1920, 1200},
		{2879, 1799, 1920, 1920, 1200},
	} {
		if l, a := tamanhoTravado(c.l, c.a, c.largura); l != c.ql || a != c.qa {
			t.Errorf("%d×%d até %d: %d×%d, queria %d×%d", c.l, c.a, c.largura, l, a, c.ql, c.qa)
		}
	}
}

func TestArgsDaPonte(t *testing.T) {
	got := strings.Join(argsDoGstreamer(57, 30, 1920, 1080), " ")
	quer := "-q -e pipewiresrc fd=3 path=57 do-timestamp=true always-copy=true keepalive-time=33 " +
		"! videoconvert ! videoscale add-borders=true ! videorate " +
		"! video/x-raw,format=BGRx,width=1920,height=1080,pixel-aspect-ratio=1/1,framerate=30/1 ! fdsink fd=4 sync=false"
	if got != quer {
		t.Errorf("gst:\n %s\nqueria\n %s", got, quer)
	}
	got = strings.Join(argsDaSonda(57), " ")
	if !strings.Contains(got, "pipewiresrc fd=3 path=57 num-buffers=1") || !strings.HasPrefix(got, "-v ") {
		t.Errorf("sonda: %s", got)
	}
	got = strings.Join(argsDoRawvideo(1920, 1080, 30), " ")
	if got != "-thread_queue_size 512 -f rawvideo -pix_fmt bgr0 -video_size 1920x1080 -framerate 30 -i pipe:3" {
		t.Errorf("ffmpeg: %s", got)
	}
}

func TestComandosDeInstalar(t *testing.T) {
	ubuntu := "NAME=\"Ubuntu\"\nID=ubuntu\nID_LIKE=debian\nVERSION_ID=\"24.04\"\n"
	debian := "ID=debian\nVERSION_ID=\"13\"\n"
	fedora := "ID=fedora\nVERSION_ID=42\n"
	mint := "ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n"
	arch := "ID=arch\n"
	manjaro := "ID=manjaro\nID_LIKE=arch\n"
	for _, c := range []struct{ os, quer string }{
		{ubuntu, "sudo apt install gstreamer1.0-tools gstreamer1.0-pipewire gstreamer1.0-plugins-base"},
		{debian, "sudo apt install gstreamer1.0-tools gstreamer1.0-pipewire gstreamer1.0-plugins-base"},
		{mint, "sudo apt install gstreamer1.0-tools gstreamer1.0-pipewire gstreamer1.0-plugins-base"},
		{fedora, "sudo dnf install gstreamer1 pipewire-gstreamer gstreamer1-plugins-base"},
		{arch, "sudo pacman -S gstreamer gst-plugin-pipewire gst-plugins-base"},
		{manjaro, "sudo pacman -S gstreamer gst-plugin-pipewire gst-plugins-base"},
		{"ID=gentoo\n", ""},
	} {
		if got := comandoDoGstreamer(c.os); got != c.quer {
			t.Errorf("%q: %q, queria %q", c.os, got, c.quer)
		}
	}
	if got := faltaGstreamer([]string{"o pipewiresrc"}, ubuntu); !strings.Contains(got, "o pipewiresrc") || !strings.Contains(got, "gstreamer1.0-pipewire") {
		t.Errorf("aviso: %s", got)
	}
	if got := faltaGstreamer([]string{"o gst-launch-1.0"}, "ID=gentoo\n"); !strings.Contains(got, "gerenciador de pacotes") {
		t.Errorf("aviso sem comando: %s", got)
	}
	for _, c := range []struct{ os, mesa, quer string }{
		{ubuntu, "ubuntu:GNOME", "sudo apt install xdg-desktop-portal xdg-desktop-portal-gnome"},
		{debian, "KDE", "sudo apt install xdg-desktop-portal xdg-desktop-portal-kde"},
		{fedora, "sway", "sudo dnf install xdg-desktop-portal xdg-desktop-portal-wlr"},
		{arch, "Hyprland", "sudo pacman -S xdg-desktop-portal xdg-desktop-portal-hyprland"},
	} {
		if got := comandoDoPortal(c.os, c.mesa); got != c.quer {
			t.Errorf("%s %s: %q, queria %q", c.os, c.mesa, got, c.quer)
		}
	}
	if got := semPortal(ubuntu, "GNOME"); !strings.Contains(got, "xdg-desktop-portal-gnome") || !strings.Contains(got, "Xorg") {
		t.Errorf("sem portal: %s", got)
	}
}
