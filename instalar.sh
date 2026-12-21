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
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Gravar Tela</string>
  <key>CFBundleDisplayName</key><string>Gravar Tela</string>
  <key>CFBundleIdentifier</key><string>br.tec.rastrear.gravar-tela</string>
  <key>CFBundleExecutable</key><string>Gravar Tela</string>
  <key>CFBundleIconFile</key><string>icone</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.1</string>
  <key>CFBundleVersion</key><string>2</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSCameraUsageDescription</key><string>Para mostrar a sua webcam no canto do vídeo.</string>
  <key>NSMicrophoneUsageDescription</key><string>Para gravar a sua voz junto com a tela.</string>
</dict>
</plist>
PLIST
codesign --force --deep --sign - "$APP" >/dev/null 2>&1
echo "Instalado: $APP"
