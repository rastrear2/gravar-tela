#!/bin/bash
# Prova da gravação no Wayland, sem tela de verdade: um Sway sem monitor
# (headless), o PipeWire, o WirePlumber e o portal do wlroots, que escolhe a
# saída sozinho (chooser_type=none). Grava 4 s pelo Terminal e confere o
# vídeo. Roda dentro de um dbus-run-session (o DBus da sessão é só dela):
#
#   dbus-run-session -- bash .github/prova-wayland.sh ./gravar-tela
set -euo pipefail

BIN=$(realpath "${1:-./gravar-tela}")
REG=/tmp/wayland
mkdir -p "$REG"

XDG_RUNTIME_DIR=$(mktemp -d /tmp/runtime-XXXX)
chmod 700 "$XDG_RUNTIME_DIR"
XDG_CONFIG_HOME=$(mktemp -d /tmp/config-XXXX)
export XDG_RUNTIME_DIR XDG_CONFIG_HOME
export XDG_CURRENT_DESKTOP=sway XDG_SESSION_TYPE=wayland XDG_SESSION_DESKTOP=sway
export WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman WLR_HEADLESS_OUTPUTS=1
unset DISPLAY WAYLAND_DISPLAY

registros() {
  echo "::group::registros do Wayland"
  for f in "$REG"/*.log ~/.local/state/gravar-tela/gravar-tela.log; do
    [ -f "$f" ] || continue
    echo "===== $f"
    tail -n 80 "$f"
  done
  echo "::endgroup::"
  cp ~/.local/state/gravar-tela/gravar-tela.log "$REG/gravar-tela.log" 2>/dev/null || true
}
trap registros EXIT

# O som e a imagem do sistema: PipeWire e o gerente de sessão dele.
pipewire > "$REG/pipewire.log" 2>&1 &
for i in $(seq 50); do [ -S "$XDG_RUNTIME_DIR/pipewire-0" ] && break; sleep 0.1; done
wireplumber > "$REG/wireplumber.log" 2>&1 &

# O Sway sem monitor, com uma saída virtual de 1280×720.
cat > "$XDG_CONFIG_HOME/sway.cfg" <<'EOF'
output HEADLESS-1 mode 1280x720
xwayland disable
EOF
sway -d -c "$XDG_CONFIG_HOME/sway.cfg" > "$REG/sway.log" 2>&1 &
soquete=""
for i in $(seq 100); do
  soquete=$(ls "$XDG_RUNTIME_DIR" | grep -E '^wayland-[0-9]+$' | head -1 || true)
  [ -n "$soquete" ] && break
  sleep 0.1
done
[ -n "$soquete" ] || { echo "::error::o Sway não abriu"; exit 1; }
export WAYLAND_DISPLAY=$soquete
for i in $(seq 50); do ls "$XDG_RUNTIME_DIR"/sway-ipc.*.sock > /dev/null 2>&1 && break; sleep 0.1; done
SWAYSOCK=$(ls "$XDG_RUNTIME_DIR"/sway-ipc.*.sock | head -1)
export SWAYSOCK
swaymsg -t get_outputs

# O fundo de uma cor conhecida.
swaybg -o '*' -c '#3366cc' > "$REG/swaybg.log" 2>&1 &
sleep 1

# O que o DBus abrir sozinho (a loja de permissões do portal) enxerga o Wayland.
dbus-update-activation-environment WAYLAND_DISPLAY SWAYSOCK XDG_CURRENT_DESKTOP XDG_SESSION_TYPE \
  XDG_SESSION_DESKTOP XDG_RUNTIME_DIR XDG_CONFIG_HOME

# O portal: o do wlroots para o ScreenCast, escolhendo a saída sem perguntar.
mkdir -p "$XDG_CONFIG_HOME/xdg-desktop-portal" "$XDG_CONFIG_HOME/xdg-desktop-portal-wlr"
for arq in portals.conf sway-portals.conf; do
  printf '[preferred]\ndefault=wlr\norg.freedesktop.impl.portal.ScreenCast=wlr\n' > "$XDG_CONFIG_HOME/xdg-desktop-portal/$arq"
done
cat > "$XDG_CONFIG_HOME/xdg-desktop-portal-wlr/config" <<'EOF'
[screencast]
output_name=HEADLESS-1
chooser_type=none
max_fps=30
EOF
/usr/libexec/xdg-desktop-portal-wlr -r -l DEBUG -c "$XDG_CONFIG_HOME/xdg-desktop-portal-wlr/config" > "$REG/xdpw.log" 2>&1 &
sleep 1
/usr/libexec/xdg-desktop-portal -r -v > "$REG/xdg-desktop-portal.log" 2>&1 &

# O portal responde? O -listar pergunta a versão do ScreenCast, sem gravar.
pronto=""
for i in $(seq 30); do
  if "$BIN" -listar > "$REG/listar.txt" 2>&1 && grep -q "^portal: ScreenCast versão" "$REG/listar.txt"; then
    pronto=1
    break
  fi
  sleep 0.5
done
cat "$REG/listar.txt"
[ -n "$pronto" ] || { echo "::error::o portal ScreenCast não respondeu"; exit 1; }
grep -q "^GStreamer: gst-launch-1.0 e pipewiresrc instalados" "$REG/listar.txt"

# confere <vídeo> <segundos de relógio que a gravação levou>
confere() {
  ffprobe -v error -show_entries stream=codec_type,codec_name,width,height -show_entries format=duration -of default=nw=1 "$1" | tee "$REG/probe.txt"
  grep -q "codec_type=video" "$REG/probe.txt"
  duracao=$(sed -n 's/^duration=//p' "$REG/probe.txt")
  awk -v d="$duracao" 'BEGIN { exit !(d > 2) }' || { echo "::error::$1 tem só $duracao s"; exit 1; }
  # Nem mais longo que o tempo de relógio: quadro repetido demais
  # desencontra a imagem do microfone.
  echo "duração $duracao s; o programa rodou $2 s"
  awk -v d="$duracao" -v r="$2" 'BEGIN { exit !(d <= r) }' || { echo "::error::$1 tem $duracao s, mais que os $2 s de relógio"; exit 1; }
  # A cor do fundo (#3366cc = 51, 102, 204) tem de estar no vídeo.
  cor=$(ffmpeg -v error -ss 2 -i "$1" -frames:v 1 -vf scale=1:1 -f rawvideo -pix_fmt rgb24 - | od -An -tu1)
  echo "cor média: $cor"
  set -- $cor
  [ "$3" -gt 150 ] && [ "$1" -lt 110 ] || { echo "::error::o vídeo não tem a cor do fundo ($cor)"; exit 1; }
}

# Gravar 4 s, com a contagem (sem XWayland, ela vai pelo Terminal). No
# meio, o nó do PipeWire que o portal criou tem de existir.
inicio=$(date +%s.%N)
"$BIN" -terminal -duracao 4s -contagem 1 -mostrar=false -saida /tmp/wayland.mp4 < /dev/null > "$REG/gravar.txt" 2>&1 &
gravando=$!
sleep 4
pw-cli ls Node | tee "$REG/nos.txt" || true
wait "$gravando" || { cat "$REG/gravar.txt"; echo "::error::a gravação falhou"; exit 1; }
relogio=$(awk -v a="$inicio" -v b="$(date +%s.%N)" 'BEGIN { printf "%.1f", b - a }')
cat "$REG/gravar.txt"
grep -q "xdpw\|xdg-desktop-portal-wlr" "$REG/nos.txt" && echo "nó do portal no PipeWire: sim" || echo "::warning::o nó do portal não apareceu no pw-cli"
confere /tmp/wayland.mp4 "$relogio"

# A escolha guardada (só no portal com a versão 4 ou mais).
if [ -f "$XDG_CONFIG_HOME/gravar-tela/wayland.json" ]; then
  echo "escolha guardada:"; sed 's/"restore_token": ".*"/"restore_token": "(guardado)"/' "$XDG_CONFIG_HOME/gravar-tela/wayland.json"
  # Mais três vezes: o portal do wlroots do Ubuntu às vezes não manda o
  # primeiro quadro, e o programa tem de se virar (religa o GStreamer).
  for n in 1 2 3; do
    inicio=$(date +%s.%N)
    "$BIN" -terminal -duracao 3s -mostrar=false -saida /tmp/wayland-de-novo-$n.mp4 < /dev/null
    relogio=$(awk -v a="$inicio" -v b="$(date +%s.%N)" 'BEGIN { printf "%.1f", b - a }')
    confere /tmp/wayland-de-novo-$n.mp4 "$relogio"
  done
  grep -c "religando" ~/.local/state/gravar-tela/gravar-tela.log | sed 's/^/vezes que o GStreamer foi religado por falta do primeiro quadro: /' || true
else
  echo "o portal não devolveu restore_token (versão < 4): a escolha não fica guardada"
fi
echo "Wayland: gravou e conferiu"
