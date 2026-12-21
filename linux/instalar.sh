#!/bin/sh
# Instala o Gravar Tela só para você, em ~/.local, sem sudo. Vai dentro do
# .tar.gz para Linux (quem usa o .deb não precisa dele).
#
#   ./instalar.sh            instala ou atualiza
#   ./instalar.sh --remover  tira o programa, o ícone e o atalho do menu
#
# A gravação é feita pelo ffmpeg da distribuição: sudo apt install ffmpeg
# (Ubuntu, Debian, Mint), sudo dnf install ffmpeg (Fedora, com o RPM Fusion),
# sudo pacman -S ffmpeg (Arch).
set -e
cd "$(dirname "$0")"

LOCAL="$HOME/.local"
BIN="$LOCAL/bin"
DADOS="${XDG_DATA_HOME:-$LOCAL/share}"
APPS="$DADOS/applications"
ICONES="$DADOS/icons/hicolor"

atualizar_menus() {
  command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "$ICONES" 2>/dev/null || true
  command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database -q "$APPS" 2>/dev/null || true
}

if [ "$1" = "--remover" ]; then
  rm -f "$BIN/gravar-tela" "$APPS/gravar-tela.desktop"
  rm -f "$ICONES"/*/apps/gravar-tela.png "$ICONES"/scalable/apps/gravar-tela.svg
  atualizar_menus
  echo "Gravar Tela removido. Os vídeos gravados continuam na pasta Vídeos › Gravar Tela."
  exit 0
fi

# Nunca no meio de uma gravação: trocar o programa derrubaria o ffmpeg sem salvar.
if pgrep -f "ffmpeg.*x11grab" >/dev/null 2>&1; then
  echo "Há uma gravação em andamento. Pare e salve pelo menu antes de instalar." >&2
  exit 1
fi
aberto=0
if pgrep -x gravar-tela >/dev/null 2>&1; then
  pkill -TERM -x gravar-tela || true   # salva e sai sozinho no TERM
  aberto=1
  sleep 1
fi

mkdir -p "$BIN" "$APPS"
install -m 755 gravar-tela "$BIN/gravar-tela"
for icone in icones/hicolor/*/apps/*; do
  destino="$ICONES/${icone#icones/hicolor/}"
  mkdir -p "$(dirname "$destino")"
  install -m 644 "$icone" "$destino"
done
# O atalho aponta para o caminho inteiro: ~/.local/bin nem sempre está no PATH.
sed "s|^Exec=.*|Exec=$BIN/gravar-tela|" gravar-tela.desktop > "$APPS/gravar-tela.desktop"
chmod 644 "$APPS/gravar-tela.desktop"
atualizar_menus

echo "Instalado: $BIN/gravar-tela"
echo "Abra pelo menu de aplicativos (Gravar Tela). O ícone fica na bandeja, perto do relógio."
if ! command -v ffmpeg >/dev/null 2>&1; then
  echo
  echo "! Falta o ffmpeg, que faz a gravação. No Ubuntu e no Debian: sudo apt install ffmpeg"
fi
if [ "$XDG_SESSION_TYPE" = "wayland" ]; then
  # No Wayland a imagem vem do portal pelo PipeWire, e o GStreamer a leva ao ffmpeg.
  if ! command -v gst-launch-1.0 >/dev/null 2>&1 || ! gst-inspect-1.0 pipewiresrc >/dev/null 2>&1; then
    echo
    echo "! A sua sessão é Wayland: para gravar, falta o GStreamer com o plugin do PipeWire."
    echo "  No Ubuntu e no Debian: sudo apt install gstreamer1.0-tools gstreamer1.0-pipewire gstreamer1.0-plugins-base"
    echo "  No Fedora: sudo dnf install gstreamer1 pipewire-gstreamer gstreamer1-plugins-base"
  fi
fi
case "$XDG_CURRENT_DESKTOP" in
  *GNOME*)
    if command -v gnome-extensions >/dev/null 2>&1 && ! gnome-extensions list --enabled 2>/dev/null | grep -qi appindicator; then
      echo
      echo "! O GNOME só mostra ícones na bandeja com a extensão AppIndicator:"
      echo "  sudo apt install gnome-shell-extension-appindicator  (depois saia e entre de novo na sessão)"
    fi
    ;;
esac
if [ "$aberto" = 1 ]; then
  echo
  echo "O Gravar Tela estava aberto e foi fechado para a troca. Abra de novo pelo menu."
fi
