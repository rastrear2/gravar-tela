#!/bin/zsh
# Compila o Gravar Tela e instala o app em ~/Applications (barra de menus, sem Dock).
set -e
cd "$(dirname "$0")"
go build -o gravar-tela .
APP="$HOME/Applications/Gravar Tela.app"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS"
cp gravar-tela "$APP/Contents/MacOS/Gravar Tela"
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Gravar Tela</string>
  <key>CFBundleDisplayName</key><string>Gravar Tela</string>
  <key>CFBundleIdentifier</key><string>br.tec.rastrear.gravar-tela</string>
  <key>CFBundleExecutable</key><string>Gravar Tela</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>CFBundleVersion</key><string>1</string>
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
