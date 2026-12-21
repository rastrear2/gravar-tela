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
// ver o que vai entrar no vídeo. Em camadas: desenhar no draw(_:) de uma
// janela transparente não escurecia nada (21/12/2026).
let raiz = NSView(frame: NSRect(origin: .zero, size: tela.frame.size))
raiz.wantsLayer = true
janela.contentView = raiz
let escuro = camadaEscura(raiz.bounds, furo: area, alfa: 0.32)
raiz.layer?.addSublayer(escuro)
if let a = area {
    raiz.layer?.addSublayer(camadaDaBorda(a, largura: 3))
}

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

// ==== Camadas comuns ====

// camadaEscura: o véu escuro, com um furo transparente onde fica a área.
func camadaEscura(_ limites: NSRect, furo: NSRect?, alfa: CGFloat) -> CAShapeLayer {
    let c = CAShapeLayer()
    c.frame = limites
    c.fillRule = .evenOdd
    c.fillColor = NSColor.black.withAlphaComponent(alfa).cgColor
    c.path = caminhoComFuro(limites, furo)
    return c
}

func caminhoComFuro(_ limites: NSRect, _ furo: NSRect?) -> CGPath {
    let p = CGMutablePath()
    p.addRect(limites)
    if let f = furo, f.width > 0, f.height > 0 { p.addRect(f) }
    return p
}

func camadaDaBorda(_ r: NSRect, largura: CGFloat) -> CAShapeLayer {
    let c = CAShapeLayer()
    c.fillColor = nil
    c.strokeColor = NSColor.white.withAlphaComponent(0.95).cgColor
    c.lineWidth = largura
    c.path = CGPath(rect: r.insetBy(dx: -largura / 2, dy: -largura / 2), transform: nil)
    return c
}

func rotulo(_ t: String, tamanho: CGFloat, peso: NSFont.Weight, alfa: CGFloat = 1) -> NSTextField {
    let r = NSTextField(labelWithString: t)
    r.font = NSFont.systemFont(ofSize: tamanho, weight: peso)
    r.textColor = NSColor.white.withAlphaComponent(alfa)
    r.alignment = .center
    r.sizeToFit()
    return r
}

// ==== Seleção de área ====

// As janelas abertas, da da frente para a de trás, em coordenadas do AppKit
// (origem embaixo à esquerda da tela principal). Lidas antes de a seleção
// abrir: as janelas dela mesma ficam de fora. O tamanho e a posição não
// precisam de permissão nenhuma (o nome precisaria, e não é usado).
func janelasAbertas() -> [NSRect] {
    guard let lista = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] else {
        return []
    }
    let alturaDaPrincipal = NSScreen.screens.first?.frame.maxY ?? 0
    let eu = getpid()
    var achadas: [(quadro: NSRect, app: Int32)] = []
    for j in lista {
        // Camada 0 são as janelas comuns; Dock, barra de menus e avisos ficam acima.
        guard (j[kCGWindowLayer as String] as? Int) == 0,
              let app = j[kCGWindowOwnerPID as String] as? Int32, app != eu,
              ((j[kCGWindowAlpha as String] as? Double) ?? 1) > 0.05,
              let b = j[kCGWindowBounds as String] as? NSDictionary,
              let q = CGRect(dictionaryRepresentation: b),
              q.width >= 80, q.height >= 60 else { continue }
        achadas.append((NSRect(x: q.minX, y: alturaDaPrincipal - q.maxY, width: q.width, height: q.height), app))
    }
    // Janela inteira dentro de outra do mesmo app é peça dela (o Chrome põe
    // janelas invisíveis por cima da barra de abas): vale a de fora.
    return achadas.filter { j in
        !achadas.contains { o in o.app == j.app && o.quadro != j.quadro && o.quadro.contains(j.quadro) }
    }.map { $0.quadro }
}

var janelasAchadas: [NSRect] = []

// oQueFicaSob: a janela da frente sob o ponto (coordenadas do AppKit); fora
// de qualquer janela, a tela inteira.
func oQueFicaSob(_ p: NSPoint) -> (NSRect, Bool)? {
    if let j = janelasAchadas.first(where: { NSMouseInRect(p, $0, false) }) {
        return (j, true)
    }
    if let t = NSScreen.screens.first(where: { NSMouseInRect(p, $0.frame, false) }) {
        return (t.frame, false)
    }
    return nil
}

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
    // O que está sob o mouse (janela ou a tela toda), já em coordenadas desta
    // vista e cortado nela; vale o clique sem arrastar.
    var destaque: NSRect?
    var destaqueEJanela = false
    let escuro: CAShapeLayer
    let borda = CAShapeLayer()
    let aviso: NSView
    let medida = NSTextField(labelWithString: "")
    static var todas: [VistaDeSelecao] = []

    init(frame: NSRect, indice: Int, escala: CGFloat) {
        self.indice = indice
        self.escala = escala
        escuro = camadaEscura(NSRect(origin: .zero, size: frame.size), furo: nil, alfa: 0.45)
        // O aviso no meio: um cartão escuro com duas linhas.
        let titulo = rotulo("Clique numa janela ou arraste para escolher a área", tamanho: 22, peso: .semibold)
        let dica = rotulo("Esc ou o botão direito cancelam", tamanho: 15, peso: .regular, alfa: 0.75)
        let w = max(titulo.frame.width, dica.frame.width) + 56
        let h: CGFloat = 96
        // No alto da tela, para não cobrir a janela destacada.
        let cartao = NSView(frame: NSRect(x: (frame.width - w) / 2, y: frame.height * 0.86 - h, width: w, height: h))
        cartao.wantsLayer = true
        cartao.layer?.backgroundColor = NSColor(calibratedWhite: 0.08, alpha: 0.85).cgColor
        cartao.layer?.cornerRadius = 18
        titulo.frame.origin = CGPoint(x: (w - titulo.frame.width) / 2, y: 48)
        dica.frame.origin = CGPoint(x: (w - dica.frame.width) / 2, y: 20)
        cartao.addSubview(titulo)
        cartao.addSubview(dica)
        aviso = cartao
        super.init(frame: frame)
        wantsLayer = true
        layer?.addSublayer(escuro)
        borda.fillColor = nil
        borda.strokeColor = NSColor.white.cgColor
        borda.lineWidth = 2
        layer?.addSublayer(borda)
        addSubview(aviso)
        medida.font = NSFont.monospacedDigitSystemFont(ofSize: 13, weight: .semibold)
        medida.textColor = .white
        medida.drawsBackground = true
        medida.backgroundColor = NSColor(calibratedWhite: 0, alpha: 0.75)
        medida.isHidden = true
        addSubview(medida)
    }
    required init?(coder: NSCoder) { nil }

    var selecao: NSRect? {
        guard let a = inicio, let b = fim else { return nil }
        let r = NSRect(x: min(a.x, b.x), y: min(a.y, b.y), width: abs(a.x - b.x), height: abs(a.y - b.y))
            .intersection(bounds)
        return r.width > 0 && r.height > 0 ? r : nil
    }

    override var acceptsFirstResponder: Bool { true }
    override func acceptsFirstMouse(for e: NSEvent?) -> Bool { true }
    override func resetCursorRects() { addCursorRect(bounds, cursor: .crosshair) }

    override func updateTrackingAreas() {
        super.updateTrackingAreas()
        trackingAreas.forEach { removeTrackingArea($0) }
        addTrackingArea(NSTrackingArea(rect: bounds, options: [.mouseMoved, .activeAlways, .inVisibleRect], owner: self))
    }

    // destacar: põe o destaque em todas as telas (só a do mouse fica com ele).
    static func destacar(_ global: NSPoint) {
        let achado = oQueFicaSob(global)
        for v in todas {
            v.destaque = nil
            if let (r, janela) = achado, let w = v.window {
                let local = r.intersection(w.frame).offsetBy(dx: -w.frame.minX, dy: -w.frame.minY)
                if local.width > 0, local.height > 0, NSMouseInRect(global, w.frame, false) {
                    v.destaque = local
                    v.destaqueEJanela = janela
                }
            }
            v.atualizar()
        }
    }

    override func mouseMoved(with e: NSEvent) {
        if inicio == nil { VistaDeSelecao.destacar(NSEvent.mouseLocation) }
    }

    // Sem animação: o furo acompanha o mouse na hora.
    func atualizar() {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        let arrastando = selecao != nil
        let s = selecao ?? destaque
        escuro.path = caminhoComFuro(bounds, s)
        if let s = s {
            borda.path = CGPath(rect: s.insetBy(dx: -1.5, dy: -1.5), transform: nil)
            // O destaque é azul; a área arrastada, branca.
            borda.strokeColor = arrastando ? NSColor.white.cgColor : NSColor.systemBlue.cgColor
            borda.lineWidth = arrastando ? 2 : 3
            borda.isHidden = false
            // O tamanho em pixels, como vai sair no vídeo (antes de reduzir).
            var texto = "\(Int((s.width * escala).rounded())) × \(Int((s.height * escala).rounded()))"
            if !arrastando {
                texto += destaqueEJanela ? " · clique para gravar esta janela" : " · clique para gravar a tela inteira"
            }
            medida.stringValue = " \(texto) "
            medida.sizeToFit()
            var y = s.minY > 34 ? s.minY - medida.frame.height - 8 : s.maxY + 8
            if y + medida.frame.height > bounds.maxY { y = s.maxY - medida.frame.height - 8 }
            let x = min(max(s.midX - medida.frame.width / 2, 8), bounds.maxX - medida.frame.width - 8)
            medida.frame.origin = CGPoint(x: x, y: y)
            medida.isHidden = false
        } else {
            borda.isHidden = true
            medida.isHidden = true
        }
        aviso.isHidden = arrastando
        CATransaction.commit()
    }

    override func mouseDown(with e: NSEvent) {
        for v in VistaDeSelecao.todas where v !== self {
            v.inicio = nil
            v.fim = nil
            v.atualizar()
            v.aviso.isHidden = true
        }
        inicio = convert(e.locationInWindow, from: nil)
        fim = inicio
        atualizar()
    }

    override func mouseDragged(with e: NSEvent) {
        fim = convert(e.locationInWindow, from: nil)
        atualizar()
    }

    override func mouseUp(with e: NSEvent) {
        fim = convert(e.locationInWindow, from: nil)
        var escolhida = selecao
        if escolhida == nil || escolhida!.width < 24 || escolhida!.height < 24 {
            // Clique sem arrastar: vale a janela (ou a tela) destacada.
            escolhida = destaque
        }
        guard let s = escolhida, s.width >= 24, s.height >= 24 else {
            inicio = nil
            fim = nil
            atualizar()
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
    janelasAchadas = janelasAbertas()
    let ids = idsDasTelas()
    var janelas: [NSWindow] = []
    for t in NSScreen.screens {
        guard let i = ids.firstIndex(of: numeroDaTela(t)) else { continue }
        let j = JanelaDeSelecao(contentRect: t.frame, styleMask: .borderless, backing: .buffered, defer: false)
        j.isOpaque = false
        j.backgroundColor = .clear
        j.hasShadow = false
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
    VistaDeSelecao.destacar(mouse)
    app.run()
    exit(1)
}
