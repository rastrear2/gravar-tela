#!/bin/zsh
# Monta o Gravar Tela para Linux, daqui do Mac (ou de um Linux): o programa
# para amd64 e arm64 (Go puro, sem cgo), um .tar.gz que instala em ~/.local
# e um .deb, que depende do ffmpeg da distribuição (o ffmpeg não vai junto) e
# recomenda o GStreamer com o plugin do PipeWire e o portal de captura, que
# são a gravação no Wayland (o X11 não precisa deles).
#
# Precisa do ImageMagick (magick, ou convert no 6) para os ícones. O .deb é montado à mão, sem
# o dpkg-deb: é um arquivo ar com debian-binary, control.tar.gz e
# data.tar.gz, nessa ordem.
set -e
cd "$(dirname "$0")"
VERSAO=$(cat VERSAO)
# O mantenedor do .deb: o autor dos commits deste repositório (ou MANTENEDOR).
if [ -z "$MANTENEDOR" ]; then
  nome=$(git config user.name || true) email=$(git config user.email || true)
  if [ -n "$nome" ] && [ -n "$email" ]; then MANTENEDOR="$nome <$email>"; else MANTENEDOR="Gravar Tela <gravar-tela@users.noreply.github.com>"; fi
fi
T=dist/linux-tmp
rm -rf $T && mkdir -p $T/icones dist

# tar com dono root e sem os metadados do Mac (._arquivos, atributos).
if tar --version 2>/dev/null | grep -q bsdtar; then
  TAR=(env COPYFILE_DISABLE=1 tar --format ustar --uid 0 --gid 0 --uname root --gname root --no-xattrs --no-mac-metadata)
else
  TAR=(tar --format=ustar --owner=0 --group=0 --numeric-owner)
fi

md5_de() {
  if command -v md5sum >/dev/null; then md5sum "$1" | cut -d' ' -f1; else md5 -q "$1"; fi
}

# ar_membro <arquivo> <nome>: o cabeçalho de 60 bytes do formato ar e o
# conteúdo, com um \n de enchimento quando o tamanho é ímpar.
ar_membro() {
  local tam=$(wc -c < "$1" | tr -d ' ')
  printf '%-16s%-12s%-6s%-6s%-8s%-10s`\n' "$2" "$(date +%s)" 0 0 100644 "$tam"
  cat "$1"
  if (( tam % 2 )); then printf '\n'; fi
}

MAGICK=$(command -v magick || command -v convert || true)
[ -n "$MAGICK" ] || { echo "Falta o ImageMagick (brew install imagemagick)." >&2; exit 1; }

echo "• ícones"
TAMANHOS=(16 24 32 48 64 128 256 512)
for t in $TAMANHOS; do
  mkdir -p $T/icones/hicolor/${t}x${t}/apps
  $MAGICK arte/icone-1024.png -resize ${t}x${t} -strip $T/icones/hicolor/${t}x${t}/apps/gravar-tela.png
done
mkdir -p $T/icones/hicolor/scalable/apps
cp arte/icone.svg $T/icones/hicolor/scalable/apps/gravar-tela.svg

for ARQ in amd64 arm64; do
  echo "• $ARQ: compilando"
  GOOS=linux GOARCH=$ARQ CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o $T/gravar-tela-$ARQ .

  echo "• $ARQ: .tar.gz"
  P=$T/tar-$ARQ/gravar-tela-$VERSAO-linux-$ARQ
  mkdir -p $P
  install -m 755 $T/gravar-tela-$ARQ $P/gravar-tela
  install -m 755 linux/instalar.sh $P/instalar.sh
  install -m 644 linux/gravar-tela.desktop $P/gravar-tela.desktop
  install -m 644 LICENSE $P/LICENSE.txt
  cp -R $T/icones $P/icones
  find $P/icones -type d -exec chmod 755 {} + && find $P/icones -type f -exec chmod 644 {} +
  $TAR -czf dist/Gravar-Tela-$VERSAO-linux-$ARQ.tar.gz -C $T/tar-$ARQ gravar-tela-$VERSAO-linux-$ARQ

  echo "• $ARQ: .deb"
  R=$T/deb-$ARQ/raiz
  C=$T/deb-$ARQ/controle
  mkdir -p $R/usr/bin $R/usr/share/applications $R/usr/share/icons $R/usr/share/doc/gravar-tela $C
  install -m 755 $T/gravar-tela-$ARQ $R/usr/bin/gravar-tela
  install -m 644 linux/gravar-tela.desktop $R/usr/share/applications/gravar-tela.desktop
  cp -R $T/icones/hicolor $R/usr/share/icons/hicolor
  install -m 644 LICENSE $R/usr/share/doc/gravar-tela/copyright
  find $R -type d -exec chmod 755 {} + && find $R/usr/share -type f -exec chmod 644 {} +
  (cd $R && find usr -type f | sort | while read -r f; do printf '%s  %s\n' "$(md5_de "$f")" "$f"; done) > $C/md5sums
  cat > $C/control <<EOF
Package: gravar-tela
Version: $VERSAO
Architecture: $ARQ
Maintainer: $MANTENEDOR
Installed-Size: $(du -sk $R | cut -f1)
Depends: ffmpeg
Recommends: gstreamer1.0-tools, gstreamer1.0-pipewire, gstreamer1.0-plugins-base, xdg-desktop-portal
Suggests: zenity, libnotify-bin, xdg-utils, gnome-shell-extension-appindicator
Section: video
Priority: optional
Homepage: https://github.com/rastrear2/gravar-tela
Description: gravador de tela com áudio e webcam, gratuito e de código aberto
 Grava a tela do computador para vídeos explicativos: com ou sem o som do
 microfone, com a webcam num círculo no canto e uma contagem 3, 2, 1 antes
 de começar. Fica na bandeja, perto do relógio. Sem limite de tempo, sem
 marca d'água e sem cadastro.
 .
 Grava em sessões X11 (Xorg) e Wayland. No Wayland, a tela ou a janela é
 escolhida na janela do próprio sistema (o portal de captura de tela), e a
 imagem chega pelo PipeWire e pelo GStreamer.
EOF
  chmod 644 $C/control $C/md5sums
  printf '2.0\n' > $T/deb-$ARQ/debian-binary
  $TAR -czf $T/deb-$ARQ/control.tar.gz -C $C ./control ./md5sums
  $TAR -czf $T/deb-$ARQ/data.tar.gz -C $R ./usr
  DEB=dist/Gravar-Tela-$VERSAO-linux-$ARQ.deb
  {
    printf '!<arch>\n'
    ar_membro $T/deb-$ARQ/debian-binary debian-binary
    ar_membro $T/deb-$ARQ/control.tar.gz control.tar.gz
    ar_membro $T/deb-$ARQ/data.tar.gz data.tar.gz
  } > $DEB
done

rm -rf $T
ls -la dist/Gravar-Tela-$VERSAO-linux-*
