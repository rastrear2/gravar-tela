// contagem: a tela de 3, 2, 1 antes de gravar.
//
// Escurece a tela de leve e mostra, no meio, um painel com um anel que se
// esvazia a cada segundo e o número grande; no fim, "● Gravando" e some.
// Deixa o mouse passar. A janela APARECE na captura do macOS: quem esconde a
// contagem do vídeo é o gravador, que corta tudo até o fim dela.
//
// Uso: contagem [segundos] [tela]
import AppKit
import QuartzCore

let args = CommandLine.arguments
let segundos = max(1, Int(args.count > 1 ? args[1] : "3") ?? 3)
let indice = Int(args.count > 2 ? args[2] : "0") ?? 0

let app = NSApplication.shared
app.setActivationPolicy(.accessory)

let telas = NSScreen.screens
let tela = indice < telas.count ? telas[indice] : (NSScreen.main ?? telas[0])

let janela = NSWindow(contentRect: tela.frame, styleMask: .borderless, backing: .buffered, defer: false)
janela.isOpaque = false
janela.backgroundColor = .clear
janela.level = .screenSaver
janela.ignoresMouseEvents = true
janela.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary]

let raiz = NSView(frame: NSRect(origin: .zero, size: tela.frame.size))
raiz.wantsLayer = true
raiz.layer?.backgroundColor = NSColor.black.withAlphaComponent(0.32).cgColor
janela.contentView = raiz

// O painel de vidro no meio.
let lado: CGFloat = 320
let painel = NSVisualEffectView(frame: NSRect(x: (raiz.bounds.width - lado) / 2, y: (raiz.bounds.height - lado) / 2, width: lado, height: lado))
painel.material = .hudWindow
painel.blendingMode = .behindWindow
painel.state = .active
painel.appearance = NSAppearance(named: .darkAqua)
painel.wantsLayer = true
painel.layer?.cornerRadius = 64
painel.layer?.masksToBounds = true
painel.layer?.borderWidth = 1
painel.layer?.borderColor = NSColor.white.withAlphaComponent(0.14).cgColor
raiz.addSubview(painel)

// O anel: a trilha apagada e o progresso que esvazia.
let centro = CGPoint(x: lado / 2, y: lado / 2 + 14)
let raio: CGFloat = 104
let caminho = CGMutablePath()
caminho.addArc(center: centro, radius: raio, startAngle: .pi / 2, endAngle: .pi / 2 - 2 * .pi, clockwise: true)

let trilha = CAShapeLayer()
trilha.path = caminho
trilha.fillColor = nil
trilha.strokeColor = NSColor.white.withAlphaComponent(0.14).cgColor
trilha.lineWidth = 10
painel.layer?.addSublayer(trilha)

let anel = CAShapeLayer()
anel.path = caminho
anel.fillColor = nil
anel.strokeColor = NSColor(calibratedRed: 1.0, green: 0.27, blue: 0.23, alpha: 1).cgColor
anel.lineWidth = 10
anel.lineCap = .round
painel.layer?.addSublayer(anel)

let numero = NSTextField(labelWithString: "")
numero.font = NSFont.systemFont(ofSize: 120, weight: .heavy)
numero.textColor = .white
numero.alignment = .center
numero.frame = NSRect(x: 0, y: centro.y - 78, width: lado, height: 150)
painel.addSubview(numero)

let legenda = NSTextField(labelWithString: "A gravação começa em")
legenda.font = NSFont.systemFont(ofSize: 16, weight: .semibold)
legenda.textColor = NSColor.white.withAlphaComponent(0.75)
legenda.alignment = .center
legenda.frame = NSRect(x: 0, y: 22, width: lado, height: 22)
painel.addSubview(legenda)

func animarAnel() {
    let a = CABasicAnimation(keyPath: "strokeEnd")
    a.fromValue = 1.0
    a.toValue = 0.0
    a.duration = 1.0
    a.timingFunction = CAMediaTimingFunction(name: .linear)
    anel.strokeEnd = 0.0
    anel.add(a, forKey: "esvaziar")
}

func pulsar(_ v: NSView) {
    guard let l = v.layer else { return }
    let s = CABasicAnimation(keyPath: "transform.scale")
    s.fromValue = 1.35
    s.toValue = 1.0
    s.duration = 0.35
    s.timingFunction = CAMediaTimingFunction(name: .easeOut)
    l.add(s, forKey: "pulsar")
    let f = CABasicAnimation(keyPath: "opacity")
    f.fromValue = 0.0
    f.toValue = 1.0
    f.duration = 0.25
    l.add(f, forKey: "aparecer")
}

numero.wantsLayer = true
var falta = segundos
func mostrar() {
    numero.stringValue = "\(falta)"
    // o número cresce a partir do centro
    numero.layer?.anchorPoint = CGPoint(x: 0.5, y: 0.5)
    numero.layer?.position = CGPoint(x: numero.frame.midX, y: numero.frame.midY)
    pulsar(numero)
    animarAnel()
}

func gravando() {
    trilha.isHidden = true
    anel.isHidden = true
    numero.stringValue = ""
    legenda.isHidden = true
    let bola = NSView(frame: NSRect(x: lado / 2 - 34, y: lado / 2 + 6, width: 68, height: 68))
    bola.wantsLayer = true
    bola.layer?.backgroundColor = NSColor(calibratedRed: 1.0, green: 0.23, blue: 0.19, alpha: 1).cgColor
    bola.layer?.cornerRadius = 34
    bola.layer?.shadowColor = NSColor.red.cgColor
    bola.layer?.shadowOpacity = 0.8
    bola.layer?.shadowRadius = 18
    bola.layer?.shadowOffset = .zero
    painel.addSubview(bola)
    let texto = NSTextField(labelWithString: "Gravando")
    texto.font = NSFont.systemFont(ofSize: 30, weight: .bold)
    texto.textColor = .white
    texto.alignment = .center
    texto.frame = NSRect(x: 0, y: lado / 2 - 62, width: lado, height: 40)
    painel.addSubview(texto)
    bola.layer?.anchorPoint = CGPoint(x: 0.5, y: 0.5)
    bola.layer?.position = CGPoint(x: bola.frame.midX, y: bola.frame.midY)
    pulsar(bola)
    DispatchQueue.main.asyncAfter(deadline: .now() + 0.45) {
        NSAnimationContext.runAnimationGroup({ ctx in
            ctx.duration = 0.2
            janela.animator().alphaValue = 0
        }, completionHandler: { app.terminate(nil) })
    }
}

janela.alphaValue = 0
janela.orderFrontRegardless()
NSAnimationContext.runAnimationGroup { ctx in
    ctx.duration = 0.15
    janela.animator().alphaValue = 1
}
mostrar()
Timer.scheduledTimer(withTimeInterval: 1.0, repeats: true) { t in
    falta -= 1
    if falta <= 0 {
        t.invalidate()
        gravando()
    } else {
        mostrar()
    }
}
app.run()
