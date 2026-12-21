#!/bin/zsh
# Compila o Gravar Tela e instala o app em ~/Applications (barra de menus, sem
# Dock), com a contagem 3, 2, 1 e o ícone. Para o pacote de distribuição
# (assinado, com o ffmpeg dentro), use empacotar-mac.sh.
set -e
cd "$(dirname "$0")"

# Nunca no meio de uma gravação: trocar o app derrubaria o ffmpeg sem salvar.
if pgrep -f "ffmpeg.*avfoundation" >/dev/null; then
  echo "Há uma gravação em andamento. Pare e salve pelo menu antes de reinstalar." >&2
  exit 1
fi

go build -o gravar-tela .
swiftc -O -o contagem-mac contagem/contagem.swift

APP="$HOME/Applications/Gravar Tela.app"
if pgrep -f "$APP/Contents/MacOS/" >/dev/null; then
  pkill -TERM -f "$APP/Contents/MacOS/" || true   # o app salva e sai sozinho no TERM
  sleep 1
fi
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp gravar-tela "$APP/Contents/MacOS/Gravar Tela"
cp contagem-mac "$APP/Contents/Resources/contagem"
./arte/gerar-icns.sh "$APP/Contents/Resources/icone.icns"
sed "s/VERSAO/$(cat VERSAO)/" mac/Info.plist > "$APP/Contents/Info.plist"
codesign --force --deep --sign - "$APP" >/dev/null 2>&1
echo "Instalado: $APP"
