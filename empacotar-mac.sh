#!/bin/zsh
# Monta o Gravar Tela para distribuir no Mac: app universal (chip Apple e
# Intel) com o ffmpeg e a contagem dentro, assinado com o Developer ID, num
# .dmg com o atalho para Aplicativos.
#
# Notarização (sem ela, o Mac de outra pessoa diz que não consegue verificar o
# desenvolvedor): crie o perfil uma vez com
#   xcrun notarytool store-credentials gravar-tela --apple-id <e-mail> --team-id <TEAM_ID>
# e rode  NOTARY_PROFILE=gravar-tela ./empacotar-mac.sh
#
# O ffmpeg vem de terceiros/ffmpeg-mac-{arm64,amd64}/ffmpeg.zip (ver README).
set -e
cd "$(dirname "$0")"
VERSAO=$(cat VERSAO)
# O certificado "Developer ID Application" das Chaves (ou o de IDENTIDADE).
IDENTIDADE=${IDENTIDADE:-$(security find-identity -v -p codesigning | sed -n 's/.*"\(Developer ID Application:[^"]*\)".*/\1/p' | head -1)}
[ -n "$IDENTIDADE" ] || { echo "Sem certificado Developer ID Application nas Chaves." >&2; exit 1; }
T=dist/mac-tmp
rm -rf $T && mkdir -p $T/arm $T/amd dist

echo "• compilando (arm64 e x86_64)"
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1
GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $T/gt-arm64 .
GOARCH=amd64 CC="clang -arch x86_64" go build -trimpath -ldflags "-s -w" -o $T/gt-amd64 .
lipo -create $T/gt-arm64 $T/gt-amd64 -output $T/gravar-tela
swiftc -O -target arm64-apple-macos13 -o $T/c-arm64 contagem/contagem.swift
swiftc -O -target x86_64-apple-macos13 -o $T/c-amd64 contagem/contagem.swift
lipo -create $T/c-arm64 $T/c-amd64 -output $T/contagem

echo "• ffmpeg universal"
unzip -q -o terceiros/ffmpeg-mac-arm64/ffmpeg.zip ffmpeg -d $T/arm
unzip -q -o terceiros/ffmpeg-mac-amd64/ffmpeg.zip ffmpeg -d $T/amd
lipo -create $T/arm/ffmpeg $T/amd/ffmpeg -output $T/ffmpeg

echo "• montando o app"
APP="$T/dmg/Gravar Tela.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp $T/gravar-tela "$APP/Contents/MacOS/Gravar Tela"
cp $T/contagem $T/ffmpeg "$APP/Contents/Resources/"
cp LICENSE "$APP/Contents/Resources/LICENSE.txt"
./arte/gerar-icns.sh "$APP/Contents/Resources/icone.icns"
sed "s/VERSAO/$VERSAO/" mac/Info.plist > "$APP/Contents/Info.plist"
xattr -cr "$APP"

echo "• assinando ($IDENTIDADE)"
# De dentro para fora. O ffmpeg é quem abre a câmera e o microfone, então
# leva as mesmas permissões do app (o runtime endurecido exige).
for f in "$APP/Contents/Resources/ffmpeg" "$APP/Contents/Resources/contagem" "$APP"; do
  codesign --force --timestamp --options runtime --entitlements mac/entitlements.plist --sign "$IDENTIDADE" "$f"
done
codesign --verify --deep --strict "$APP"

echo "• .dmg"
ln -s /Applications "$T/dmg/Aplicativos"
DMG="dist/Gravar-Tela-$VERSAO-mac.dmg"
rm -f "$DMG"
hdiutil create -quiet -volname "Gravar Tela" -srcfolder "$T/dmg" -ov -format UDZO "$DMG"
codesign --force --timestamp --sign "$IDENTIDADE" "$DMG"

if [ -n "$NOTARY_PROFILE" ]; then
  echo "• notarizando (alguns minutos)"
  xcrun notarytool submit "$DMG" --keychain-profile "$NOTARY_PROFILE" --wait
  xcrun stapler staple "$DMG"
  spctl -a -t open --context context:primary-signature -v "$DMG"
else
  echo "! sem NOTARY_PROFILE: o .dmg está assinado, mas não notarizado"
fi
rm -rf $T
ls -la "$DMG"
