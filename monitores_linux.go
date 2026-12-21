package main

import (
	"os/exec"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/xproto"
)

// listarMonitores: os monitores pelo RandR 1.5 (o mesmo que o "xrandr
// --listmonitors" mostra), com o nome do modelo lido do EDID; sem o RandR,
// pelo programa xrandr; sem nada, a tela do X inteira como um monitor só.
// Em pixels, na posição de cada um dentro da tela do X: é o que o x11grab usa.
func listarMonitores() []Monitor {
	X, err := xgb.NewConn()
	if err != nil {
		return monitoresDoX(monitoresPeloXrandr())
	}
	defer X.Close()
	xs := monitoresPeloRandR(X)
	if len(xs) == 0 {
		xs = monitoresPeloXrandr()
	}
	if len(xs) == 0 {
		t := xproto.Setup(X).DefaultScreen(X)
		xs = []monitorX{{Largura: int(t.WidthInPixels), Altura: int(t.HeightInPixels), Principal: true}}
	}
	return monitoresDoX(xs)
}

func monitoresPeloRandR(X *xgb.Conn) []monitorX {
	if randr.Init(X) != nil {
		return nil
	}
	v, err := randr.QueryVersion(X, 1, 5).Reply()
	if err != nil || v == nil || (v.MajorVersion == 1 && v.MinorVersion < 5) {
		return nil
	}
	raiz := xproto.Setup(X).DefaultScreen(X).Root
	r, err := randr.GetMonitors(X, raiz, true).Reply()
	if err != nil || r == nil {
		return nil
	}
	edid := atomoX(X, "EDID")
	var xs []monitorX
	for _, m := range r.Monitors {
		if m.Width == 0 || m.Height == 0 {
			continue
		}
		x := monitorX{Largura: int(m.Width), Altura: int(m.Height), Esquerda: int(m.X), Topo: int(m.Y), Principal: m.Primary}
		if n, err := xproto.GetAtomName(X, m.Name).Reply(); err == nil && n != nil {
			x.Conector = n.Name
		}
		for _, saida := range m.Outputs {
			if edid == 0 {
				break
			}
			p, err := randr.GetOutputProperty(X, saida, edid, xproto.GetPropertyTypeAny, 0, 64, false, false).Reply()
			if err == nil && p != nil {
				if modelo := modeloDoEDID(p.Data); modelo != "" {
					x.Modelo = modelo
					break
				}
			}
		}
		xs = append(xs, x)
	}
	return xs
}

func monitoresPeloXrandr() []monitorX {
	out, err := exec.Command("xrandr", "--listmonitors").Output()
	if err != nil {
		return nil
	}
	return lerXrandr(string(out))
}

func atomoX(X *xgb.Conn, nome string) xproto.Atom {
	r, err := xproto.InternAtom(X, true, uint16(len(nome)), nome).Reply()
	if err != nil || r == nil {
		return 0
	}
	return r.Atom
}
