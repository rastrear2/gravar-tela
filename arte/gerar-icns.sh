#!/bin/zsh
# Gera o .icns do Mac a partir de arte/icone-1024.png (que vem de icone.svg).
# Uso: arte/gerar-icns.sh <destino.icns>
set -e
ORIGEM="$(cd "$(dirname "$0")" && pwd)/icone-1024.png"
TMP=$(mktemp -d)
SET="$TMP/icone.iconset"
mkdir -p "$SET"
for t in 16 32 128 256 512; do
  sips -z $t $t "$ORIGEM" --out "$SET/icon_${t}x${t}.png" >/dev/null
  sips -z $((t*2)) $((t*2)) "$ORIGEM" --out "$SET/icon_${t}x${t}@2x.png" >/dev/null
done
iconutil -c icns "$SET" -o "$1"
rm -rf "$TMP"
