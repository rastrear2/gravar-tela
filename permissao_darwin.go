package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework CoreGraphics -framework AVFoundation -framework Foundation
#import <CoreGraphics/CoreGraphics.h>
#import <AVFoundation/AVFoundation.h>

// pedirAcesso devolve 1 se o app pode usar o aparelho (video=1 câmera,
// video=0 microfone). Na primeira vez, mostra a pergunta do macOS e espera
// a resposta.
static int pedirAcesso(int video) {
	AVMediaType tipo = video ? AVMediaTypeVideo : AVMediaTypeAudio;
	AVAuthorizationStatus s = [AVCaptureDevice authorizationStatusForMediaType:tipo];
	if (s == AVAuthorizationStatusAuthorized) return 1;
	if (s != AVAuthorizationStatusNotDetermined) return 0;
	dispatch_semaphore_t pronto = dispatch_semaphore_create(0);
	__block BOOL ok = NO;
	[AVCaptureDevice requestAccessForMediaType:tipo completionHandler:^(BOOL deixou) {
		ok = deixou;
		dispatch_semaphore_signal(pronto);
	}];
	dispatch_semaphore_wait(pronto, DISPATCH_TIME_FOREVER);
	return ok ? 1 : 0;
}
*/
import "C"

import "errors"

// garantirPermissoes confere as permissões do macOS ANTES de chamar o
// ffmpeg, porque ele não pede nenhuma (21/12/2026):
//   - sem a de tela, o avfoundation não lista a tela, o app desistia antes
//     de capturar e o macOS nunca perguntava nada;
//   - sem a do microfone (ou da câmera), o avfoundation recebe o aparelho
//     fechado e sai com "Error opening input files: Invalid argument".
//
// Os pedidos aqui são os oficiais: na primeira vez o macOS mostra a pergunta
// e põe o app na lista dos Ajustes.
func garantirPermissoes(som, webcam bool) error {
	if !bool(C.CGPreflightScreenCaptureAccess()) && !bool(C.CGRequestScreenCaptureAccess()) {
		return errors.New("o Gravar Tela ainda não tem permissão para gravar a tela.\n\n" +
			"Em Ajustes do Sistema › Privacidade e Segurança › Gravação de Tela, ligue a chave do Gravar Tela. " +
			"Depois saia do Gravar Tela e abra de novo: o macOS só aplica essa permissão quando o app reabre.")
	}
	if som && C.pedirAcesso(0) == 0 {
		return errors.New("o Gravar Tela não tem permissão para usar o microfone.\n\n" +
			"Em Ajustes do Sistema › Privacidade e Segurança › Microfone, ligue a chave do Gravar Tela, " +
			"ou use Gravar sem áudio.")
	}
	if webcam && C.pedirAcesso(1) == 0 {
		return errors.New("o Gravar Tela não tem permissão para usar a câmera.\n\n" +
			"Em Ajustes do Sistema › Privacidade e Segurança › Câmera, ligue a chave do Gravar Tela, " +
			"ou desligue a webcam no menu.")
	}
	return nil
}
