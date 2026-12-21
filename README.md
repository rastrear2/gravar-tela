# Gravar Tela

Grava a tela do computador para vídeos explicativos: com ou sem o som do
microfone, com a webcam num círculo no canto e uma contagem 3, 2, 1 antes de
começar. Fica na barra de menus do Mac e perto do relógio no Windows e no
Linux.

**Software livre e de código aberto**, licença [GPL-3.0](LICENSE): qualquer
pessoa pode usar, estudar, copiar, modificar e redistribuir, de graça, para
qualquer fim. Quem distribuir uma versão modificada precisa manter a mesma
licença e abrir o código dela também. A gravação é feita pelo
[ffmpeg](https://ffmpeg.org), que vai junto nos pacotes do Mac e do Windows,
também GPL (no Linux, é o da distribuição).

Criado e mantido por **Marcos Moraes** ([@socramjunio2](https://github.com/socramjunio2)), o principal contribuidor.

## Por que este projeto existe

Hoje, boa parte dos gravadores de tela é paga ou cheia de limites: assinatura
mensal, gravação cortada depois de alguns minutos, marca d'água no vídeo,
cadastro obrigatório, vídeo enviado para a nuvem de outra empresa e os
recursos úteis (webcam, áudio, qualidade alta) guardados no plano pago.

O Gravar Tela foi feito para quem quer um programa **gratuito, sem fins
lucrativos e sem pegadinhas**: sem limite de tempo, sem marca d'água, sem
cadastro, sem propaganda e sem mandar nada para a internet. O vídeo é gravado
direto no seu computador e é só seu. O código é aberto para qualquer pessoa
conferir o que o programa faz, melhorar e compartilhar.

## Instalar

**[Baixe a versão mais recente](https://github.com/rastrear2/gravar-tela/releases/latest)**, com o `.dmg` para Mac, o instalador para Windows e o `.deb` e o `.tar.gz` para Linux.

| Sistema | Arquivo | Observação |
|---|---|---|
| Mac (macOS 13 ou mais novo, chip Apple ou Intel) | `Gravar-Tela-<versão>-mac.dmg` | Abra o .dmg e arraste o Gravar Tela para Aplicativos. Na primeira gravação o Mac pede a permissão de Gravação de Tela (e de Microfone e Câmera, se usar). |
| Windows 10 ou 11, 64 bits | `Gravar-Tela-<versão>-windows.exe` | Instala só para o seu usuário, sem pedir administrador. O ícone fica perto do relógio (se não aparecer, clique na setinha ^). |
| Linux com X11 (Ubuntu, Debian, Mint e derivados), 64 bits | `Gravar-Tela-<versão>-linux-amd64.deb` (ou `arm64`) | `sudo apt install ./Gravar-Tela-<versão>-linux-amd64.deb`: já instala o ffmpeg da distribuição. Veja [Linux](#linux) abaixo. |
| Outro Linux com X11 | `Gravar-Tela-<versão>-linux-amd64.tar.gz` (ou `arm64`) | Descompacte e rode `./instalar.sh`: instala só para o seu usuário, em `~/.local`, sem sudo. Instale antes o ffmpeg da distribuição. |

Os vídeos ficam em **Filmes › Gravar Tela** (Mac) ou **Vídeos › Gravar Tela** (Windows e Linux).

### Linux

- **Sessão X11 (Xorg), sim; Wayland, ainda não.** No Wayland o sistema não
  deixa um programa capturar a tela desse jeito, e o vídeo sairia preto: o
  Gravar Tela avisa antes de gravar, em vez de gravar um vídeo vazio. Para
  usar no Ubuntu, na tela de login clique no seu nome, depois na engrenagem
  no canto de baixo à direita, e escolha **Ubuntu em Xorg** (ou **GNOME em
  Xorg**). A gravação no Wayland (pelo PipeWire e o portal de captura de tela)
  fica para uma próxima versão.
- **O ffmpeg é o da distribuição** (`sudo apt install ffmpeg`). O `.deb` já
  pede ele; quem usa o `.tar.gz` instala antes.
- **O ícone na bandeja** usa o padrão AppIndicator. O Ubuntu já vem com ele;
  em outro GNOME, instale e ligue a extensão: `sudo apt install
  gnome-shell-extension-appindicator`, e saia e entre de novo na sessão. O KDE
  e as versões atuais do Cinnamon, do MATE e do XFCE costumam mostrar o ícone
  sem nada a mais.
- **O microfone** é o padrão do sistema, pelo PulseAudio (no PipeWire, pelo
  pipewire-pulse, que já vem nas distribuições atuais). **A webcam** é a
  primeira em `/dev/video*`.
- Os avisos de erro aparecem numa janela do `zenity` (GNOME) ou do `kdialog`
  (KDE); sem eles, numa notificação. O registro fica em
  `~/.local/state/gravar-tela/gravar-tela.log`.
- Sem compositor (alguns XFCE e gerenciadores de janelas leves), a contagem
  aparece num quadro no meio da tela, sem escurecer o resto.
- Para tirar: `sudo apt remove gravar-tela`, ou `./instalar.sh --remover` de
  dentro da pasta do `.tar.gz`.

## Usar

Clique no ícone e escolha **Gravar com áudio** ou **Gravar sem áudio**. Aparece
a contagem e, quando ela some, a gravação começa (no Mac, o tempo aparece ao lado
do ícone: 🔴 REC). Para terminar, **Parar e salvar**: o vídeo abre selecionado
na pasta.

No menu também dá para escolher **o que gravar**: um dos monitores ligados
(aparecem pelo nome) ou **uma área da tela**. Com a área, na hora de gravar a
tela escurece e você arrasta um retângulo; só ele entra no vídeo (Esc cancela).
Dá ainda para mostrar a webcam no canto (e escolher qual) e desligar a contagem.

Pelo Terminal: `gravar-tela -terminal [-som] [-webcam] [-tela 1] [-contagem 3] [-duracao 90s]` (o número de cada monitor aparece em `gravar-tela -listar`).

## Montar os pacotes

Precisa de Go 1.27, Xcode (Mac), `brew install makensis imagemagick`. O
pacote do Linux também é montado no Mac, sem Docker nem `dpkg-deb`.

O ffmpeg não está no repositório. Baixe os zips e ponha em `terceiros/`:

- `terceiros/ffmpeg-mac-arm64/ffmpeg.zip` e `terceiros/ffmpeg-mac-amd64/ffmpeg.zip`:
  builds estáticos de https://ffmpeg.martin-riedl.de (release, GPL v3).
- `terceiros/ffmpeg-win64/ffmpeg.zip`: o *release essentials* de
  https://www.gyan.dev/ffmpeg/builds/ (GPL v3).

Depois:

```sh
./instalar.sh            # só no seu Mac, para usar (usa o ffmpeg do Homebrew)
./empacotar-mac.sh       # dist/Gravar-Tela-<versão>-mac.dmg, assinado com o Developer ID das Chaves
./empacotar-windows.sh   # dist/Gravar-Tela-<versão>-windows.exe
./empacotar-linux.sh     # dist/Gravar-Tela-<versão>-linux-{amd64,arm64}.{deb,tar.gz}
```

A prova no Linux de verdade é o workflow [`linux.yml`](.github/workflows/linux.yml)
do GitHub Actions, que só roda quando alguém pede (`gh workflow run linux.yml`):
compila, roda os testes num Xvfb com dois monitores (sem e com compositor),
grava 4 s pelo Terminal e confere o vídeo, e instala o `.deb` e o `.tar.gz`.

A versão está no arquivo `VERSAO`.

**Notarização do Mac.** Sem ela, o Mac de outra pessoa recusa abrir o app
("não foi possível verificar o desenvolvedor"). Uma vez só, com uma senha de
app criada em appleid.apple.com:

```sh
xcrun notarytool store-credentials gravar-tela --apple-id <e-mail> --team-id <TEAM_ID>
NOTARY_PROFILE=gravar-tela ./empacotar-mac.sh
```

**Windows.** O instalador não é assinado com certificado de código: na
primeira vez o Windows mostra "O Windows protegeu o computador". Clique em
**Mais informações › Executar assim mesmo**.

## Como funciona

- `gravacao.go`: monta o comando do ffmpeg (tela, câmera recortada em círculo
  com máscara pronta, microfone no mesmo aparelho da imagem para a voz bater
  com a boca) e para com "q", que fecha o MP4 direito.
- `plataforma_darwin.go` / `plataforma_windows.go` / `plataforma_linux.go`: os
  aparelhos de cada sistema (avfoundation; ddagrab, gdigrab e dshow; x11grab,
  pulse e v4l2) e onde fica o ffmpeg.
- `menu.go`: o menu. Encerrado pelo sistema no meio de uma gravação, salva antes de sair.
- `contagem/contagem.swift` (Mac) e `contagem_desenho.go` + `contagem_windows.go`
  (Windows) ou `contagem_linux.go` (Linux): o 3, 2, 1. A captura grava a janela da contagem, então o ffmpeg
  só abre depois que ela some.
- `x11.go`, `x11_linux.go`, `monitores_linux.go`, `selecao_linux.go`: o Linux
  conversa com o X11 em Go puro (sem cgo), pelo
  [xgb](https://github.com/jezek/xgb): monitores pelo RandR, a contagem e a
  seleção de área em janelas por cima de tudo. As contas que não dependem do
  Linux (argumentos do ffmpeg, frações da área, janela sob o mouse) ficam em
  `x11.go`, com testes que rodam em qualquer sistema.
- `arte/icone.svg`: o ícone (`icone-1024.png` é ele renderizado).

## Contribuir

O código é aberto para todos. Achou um defeito ou tem uma ideia? Abra uma
[issue](https://github.com/rastrear2/gravar-tela/issues). Quer mexer no código?
Faça um fork e mande um pull request: veja [CONTRIBUTING.md](CONTRIBUTING.md).
Quem contribuir entra em [AUTHORS.md](AUTHORS.md).

## Autor

**Marcos Moraes** ([@socramjunio2](https://github.com/socramjunio2)), criador e
principal contribuidor.

© 2026 Marcos Moraes e contribuidores. Distribuído sob a [GPL-3.0](LICENSE).
