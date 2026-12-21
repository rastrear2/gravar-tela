// contagem: a tela de 3, 2, 1 antes de gravar.
//
// Escurece a tela de leve e mostra, no meio, um painel com um anel que se
// esvazia a cada segundo e o número grande; no fim, "● Gravando" e some.
// Deixa o mouse passar. A janela APARECE na captura do macOS: quem esconde a
// contagem do vídeo é o gravador, que corta tudo até o fim dela.
//
// Uso: contagem [segundos] [tela] [x y largura altura]
//      contagem selecionar
//
// A tela é o N do "Capture screen N" do avfoundation (a ordem do
// CGGetActiveDisplayList), e não a ordem do NSScreen.screens, que é outra.
// Com a área (frações da tela, a partir do canto de cima à esquerda), o
// painel fica no meio dela e só o lado de fora escurece.
//
// "selecionar" cobre todas as telas para a pessoa arrastar um retângulo;
// escreve "tela x y largura altura" e sai com 0, ou sai com 1 no Esc.
import AppKit
import QuartzCore

let args = CommandLine.arguments
let app = NSApplication.shared
app.setActivationPolicy(.accessory)

func idsDasTelas() -> [CGDirectDisplayID] {
    var ids = [CGDirectDisplayID](repeating: 0, count: 16)
    var n: UInt32 = 0
    guard CGGetActiveDisplayList(16, &ids, &n) == .success else { return [] }
    return Array(ids.prefix(Int(n)))
}

func numeroDaTela(_ t: NSScreen) -> CGDirectDisplayID {
    (t.deviceDescription[NSDeviceDescriptionKey("NSScreenNumber")] as? NSNumber)?.uint32Value ?? 0
}

func telaDoIndice(_ i: Int) -> NSScreen {
    let ids = idsDasTelas()
    if i < ids.count, let t = NSScreen.screens.first(where: { numeroDaTela($0) == ids[i] }) {
        return t
    }
    return NSScreen.main ?? NSScreen.screens[0]
}

if args.count > 1 && args[1] == "selecionar" {
    selecionar()
}

let segundos = max(1, Int(args.count > 1 ? args[1] : "3") ?? 3)
let indice = Int(args.count > 2 ? args[2] : "0") ?? 0
let tela = telaDoIndice(indice)
// A área em pontos da janela (origem embaixo à esquerda, como no AppKit).
var area: NSRect? = nil
if args.count > 6, let x = Double(args[3]), let y = Double(args[4]), let l = Double(args[5]), let a = Double(args[6]) {
    let w = tela.frame.width, h = tela.frame.height
    area = NSRect(x: x * w, y: h - (y + a) * h, width: l * w, height: a * h)
}

let janela = NSWindow(contentRect: tela.frame, styleMask: .borderless, backing: .buffered, defer: false)
janela.isOpaque = false
janela.backgroundColor = .clear
janela.level = .screenSaver
janela.ignoresMouseEvents = true
janela.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary]

// O fundo escurecido; com área, ela fica clara e com borda, para a pessoa
// ver o que vai entrar no vídeo.
class Fundo: NSView {
    var area: NSRect?
    override func draw(_ r: NSRect) {
        NSColor.black.withAlphaComponent(0.32).setFill()
        bounds.fill()
        if let a = area {
            NSColor.clear.setFill()
            a.fill(using: .copy)
            NSColor.white.withAlphaComponent(0.9).setStroke()
            let borda = NSBezierPath(rect: a.insetBy(dx: -1.5, dy: -1.5))
            borda.lineWidth = 3
            borda.stroke()
        }
    }
}
let raiz = Fundo(frame: NSRect(origin: .zero, size: tela.frame.size))
raiz.area = area
janela.contentView = raiz

// O painel de vidro no meio (da tela, ou da área).
let lado: CGFloat = 320
let meio = area.map { CGPoint(x: $0.midX, y: $0.midY) } ?? CGPoint(x: raiz.bounds.midX, y: raiz.bounds.midY)
let painel = NSVisualEffectView(frame: NSRect(x: meio.x - lado / 2, y: meio.y - lado / 2, width: lado, height: lado))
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

// ==== Seleção de área ====

// A janela sem borda só recebe o teclado (o Esc) se disser que pode.
class JanelaDeSelecao: NSWindow {
    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { true }
}

class VistaDeSelecao: NSView {
    let indice: Int
    let escala: CGFloat
    var inicio: NSPoint?
    var fim: NSPoint?
    static var todas: [VistaDeSelecao] = []

    init(frame: NSRect, indice: Int, escala: CGFloat) {
        self.indice = indice
        self.escala = escala
        super.init(frame: frame)
    }
    required init?(coder: NSCoder) { nil }

    var selecao: NSRect? {
        guard let a = inicio, let b = fim else { return nil }
        return NSRect(x: min(a.x, b.x), y: min(a.y, b.y), width: abs(a.x - b.x), height: abs(a.y - b.y))
            .intersection(bounds)
    }

    override var acceptsFirstResponder: Bool { true }
    override func acceptsFirstMouse(for e: NSEvent?) -> Bool { true }
    override func resetCursorRects() { addCursorRect(bounds, cursor: .crosshair) }

    override func draw(_ r: NSRect) {
        NSColor.black.withAlphaComponent(0.4).setFill()
        bounds.fill()
        guard let s = selecao, s.width > 0, s.height > 0 else {
            escrever("Arraste para escolher a área que vai ser gravada", tamanho: 22, peso: .semibold,
                     meio: CGPoint(x: bounds.midX, y: bounds.midY + 16))
            escrever("Esc cancela", tamanho: 15, peso: .regular,
                     meio: CGPoint(x: bounds.midX, y: bounds.midY - 18), alfa: 0.75)
            return
        }
        NSColor.clear.setFill()
        s.fill(using: .copy)
        NSColor.white.setStroke()
        let borda = NSBezierPath(rect: s.insetBy(dx: -1, dy: -1))
        borda.lineWidth = 2
        borda.stroke()
        // O tamanho em pixels, como vai sair no vídeo.
        let texto = "\(Int((s.width * escala).rounded())) × \(Int((s.height * escala).rounded()))"
        let y = s.minY > 40 ? s.minY - 22 : s.maxY + 22
        escrever(texto, tamanho: 14, peso: .semibold, meio: CGPoint(x: s.midX, y: y), fundo: true)
    }

    func escrever(_ t: String, tamanho: CGFloat, peso: NSFont.Weight, meio: CGPoint, alfa: CGFloat = 1, fundo: Bool = false) {
        let atributos: [NSAttributedString.Key: Any] = [
            .font: NSFont.systemFont(ofSize: tamanho, weight: peso),
            .foregroundColor: NSColor.white.withAlphaComponent(alfa),
        ]
        let s = NSAttributedString(string: t, attributes: atributos)
        let tam = s.size()
        let origem = CGPoint(x: meio.x - tam.width / 2, y: meio.y - tam.height / 2)
        if fundo {
            NSColor.black.withAlphaComponent(0.7).setFill()
            NSBezierPath(roundedRect: NSRect(origin: origem, size: tam).insetBy(dx: -8, dy: -4), xRadius: 6, yRadius: 6).fill()
        }
        s.draw(at: origem)
    }

    override func mouseDown(with e: NSEvent) {
        for v in VistaDeSelecao.todas where v !== self {
            v.inicio = nil
            v.fim = nil
            v.needsDisplay = true
        }
        inicio = convert(e.locationInWindow, from: nil)
        fim = inicio
        needsDisplay = true
    }

    override func mouseDragged(with e: NSEvent) {
        fim = convert(e.locationInWindow, from: nil)
        needsDisplay = true
    }

    override func mouseUp(with e: NSEvent) {
        fim = convert(e.locationInWindow, from: nil)
        guard let s = selecao, s.width >= 24, s.height >= 24 else {
            // Clique sem arrastar: continua esperando.
            inicio = nil
            fim = nil
            needsDisplay = true
            return
        }
        let w = bounds.width, h = bounds.height
        // Frações a partir do canto de cima à esquerda.
        print(String(format: "%d %.5f %.5f %.5f %.5f", indice, s.minX / w, (h - s.maxY) / h, s.width / w, s.height / h))
        fflush(stdout)
        exit(0)
    }

    override func keyDown(with e: NSEvent) {
        if e.keyCode == 53 { exit(1) } // Esc
    }

    override func rightMouseUp(with e: NSEvent) { exit(1) }
}

func selecionar() -> Never {
    let ids = idsDasTelas()
    var janelas: [NSWindow] = []
    for t in NSScreen.screens {
        guard let i = ids.firstIndex(of: numeroDaTela(t)) else { continue }
        let j = JanelaDeSelecao(contentRect: t.frame, styleMask: .borderless, backing: .buffered, defer: false)
        j.isOpaque = false
        j.backgroundColor = .clear
        j.level = .screenSaver
        j.ignoresMouseEvents = false
        j.acceptsMouseMovedEvents = true
        j.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        let v = VistaDeSelecao(frame: NSRect(origin: .zero, size: t.frame.size), indice: i, escala: t.backingScaleFactor)
        VistaDeSelecao.todas.append(v)
        j.contentView = v
        j.orderFrontRegardless()
        janelas.append(j)
    }
    if janelas.isEmpty { exit(1) }
    app.activate(ignoringOtherApps: true)
    // A janela que recebe o Esc: a da tela onde está o mouse.
    let mouse = NSEvent.mouseLocation
    let chave = janelas.first(where: { NSMouseInRect(mouse, $0.frame, false) }) ?? janelas[0]
    chave.makeKeyAndOrderFront(nil)
    chave.makeFirstResponder(chave.contentView)
    NSCursor.crosshair.set()
    app.run()
    exit(1)
}
