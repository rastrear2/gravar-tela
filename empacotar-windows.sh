#!/bin/zsh
# Monta o instalador do Gravar Tela para Windows (64 bits), daqui do Mac:
# o programa, o ffmpeg.exe e o ícone num instalador NSIS em português.
# Precisa do makensis (brew install makensis) e do ImageMagick (magick).
#
# O ffmpeg vem de terceiros/ffmpeg-win64/ffmpeg.zip (ver README).
set -e
cd "$(dirname "$0")"
VERSAO=$(cat VERSAO)
T=dist/win-tmp
rm -rf $T && mkdir -p $T dist

echo "• compilando"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H=windowsgui -s -w" -o $T/GravarTela.exe .

echo "• ffmpeg e ícone"
unzip -q -o -j terceiros/ffmpeg-win64/ffmpeg.zip '*/bin/ffmpeg.exe' '*/LICENSE' -d $T
mv $T/LICENSE $T/LICENSE-ffmpeg.txt
cp LICENSE $T/LICENSE.txt
magick arte/icone-1024.png -define icon:auto-resize=256,128,64,48,32,24,16 $T/gravar-tela.ico

echo "• instalador"
makensis -V2 -DVERSAO=$VERSAO -DORIGEM="$PWD/$T" -DSAIDA="$PWD/dist/Gravar-Tela-$VERSAO-windows.exe" windows/instalador.nsi
rm -rf $T
ls -la "dist/Gravar-Tela-$VERSAO-windows.exe"
