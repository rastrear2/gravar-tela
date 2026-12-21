package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework CoreGraphics -framework AppKit -framework Foundation
#import <AppKit/AppKit.h>
#import <CoreGraphics/CoreGraphics.h>
#include <string.h>

typedef struct {
	unsigned int id;
	int largura, altura, principal, embutida;
	char nome[128];
} monitorC;

// listarMonitoresC: as telas na ordem do CGGetActiveDisplayList, que é a
// mesma do "Capture screen N" do avfoundation. O nome vem do NSScreen, que
// só é lido na linha principal quando o app está rodando.
static int listarMonitoresC(monitorC *saida, int max) {
	CGDirectDisplayID ids[16];
	uint32_t n = 0;
	if (CGGetActiveDisplayList(16, ids, &n) != kCGErrorSuccess) return 0;
	if ((int)n > max) n = max;
	CGDirectDisplayID *lista = ids; // o bloco não captura vetor de C
	void (^ler)(void) = ^{
		NSArray<NSScreen *> *telas = [NSScreen screens];
		for (uint32_t i = 0; i < n; i++) {
			monitorC *m = &saida[i];
			memset(m, 0, sizeof(*m));
			m->id = lista[i];
			CGDisplayModeRef modo = CGDisplayCopyDisplayMode(lista[i]);
			if (modo) {
				m->largura = (int)CGDisplayModeGetPixelWidth(modo);
				m->altura = (int)CGDisplayModeGetPixelHeight(modo);
				CGDisplayModeRelease(modo);
			} else {
				m->largura = (int)CGDisplayPixelsWide(lista[i]);
				m->altura = (int)CGDisplayPixelsHigh(lista[i]);
			}
			m->principal = CGDisplayIsMain(lista[i]) ? 1 : 0;
			m->embutida = CGDisplayIsBuiltin(lista[i]) ? 1 : 0;
			for (NSScreen *t in telas) {
				NSNumber *num = t.deviceDescription[@"NSScreenNumber"];
				if (num && num.unsignedIntValue == lista[i]) {
					NSString *nome = t.localizedName;
					if (nome) strlcpy(m->nome, nome.UTF8String, sizeof(m->nome));
				}
			}
		}
	};
	if ([NSThread isMainThread] || NSApp == nil || ![NSApp isRunning]) {
		ler();
	} else {
		dispatch_sync(dispatch_get_main_queue(), ler);
	}
	return (int)n;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// listarMonitores: as telas ligadas, na ordem da captura (o índice é o N do
// "Capture screen N").
func listarMonitores() []Monitor {
	var buf [16]C.monitorC
	n := int(C.listarMonitoresC(&buf[0], 16))
	ms := make([]Monitor, 0, n)
	for i := 0; i < n; i++ {
		c := buf[i]
		// O nome do sistema vem no idioma dele ("Built-in Retina Display"):
		// a tela do próprio Mac ganha um nome nosso; a externa, o modelo.
		nome := C.GoString((*C.char)(unsafe.Pointer(&c.nome[0])))
		switch {
		case c.embutida != 0:
			nome = "Tela do Mac"
		case nome == "":
			nome = fmt.Sprintf("Monitor %d", i+1)
		default:
			nome = "Monitor " + nome
		}
		ms = append(ms, Monitor{
			Nome: nome, Largura: int(c.largura), Altura: int(c.altura),
			Principal: c.principal != 0, Embuti: c.embutida != 0, ID: uint32(c.id),
		})
	}
	return ms
}
