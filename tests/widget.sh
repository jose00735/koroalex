#!/bin/bash
# The panel widget in a Plasma of its own on an invisible screen.   tests/widget.sh KOROALEX OUT   (POINTER=PROGRAM clicks it)
set -u
here=$(cd "$(dirname "$(readlink -f "$0")")/.." && pwd)
if [ -z "${INSIDE:-}" ]; then
  mkdir -p "$2"; t=$(readlink -f "$2"); mkdir -p "$t"/{bin,run,home,state,conf/koroalex,cache,data/plasma/plasmoids,data/icons/hicolor/scalable/apps}; chmod 700 "$t/run"; cp "$1" "$t/bin/koroalex"; rm -f "$t"/run/wayland-*
  rm -rf "$t/data/plasma/plasmoids/org.koroalex.widget"; cp -r "$here/widget" "$t/data/plasma/plasmoids/org.koroalex.widget"; cp "$here/packaging/koroalex.svg" "$t/data/icons/hicolor/scalable/apps/"
  sed 's/^  port: 80 .*/  port: 0/; s/^power: .*/power: false/' "$here/config.yaml" > "$t/conf/koroalex/config.yaml"
  printf '[KDE]\nwidgetStyle=Breeze\n' > "$t/conf/kdeglobals"
  printf '[General]\nLastSeenVersion=99.0.0\n' > "$t/conf/plasma-welcomerc"; printf '[Module-kded_plasma_welcome]\nautoload=false\n' > "$t/conf/kded6rc"
  exec env -i PATH="$t/bin:/usr/bin" T="$t" INSIDE=1 POINTER="${POINTER:-}" CLICKS="${CLICKS:-}" HOME="$t/home" XDG_DATA_HOME="$t/data" XDG_RUNTIME_DIR="$t/run" XDG_STATE_HOME="$t/state" XDG_CONFIG_HOME="$t/conf" XDG_CACHE_HOME="$t/cache" LANG=es_CO.UTF-8 KOROALEX_KODI=127.0.0.1:1 \
    KWIN_WAYLAND_NO_PERMISSION_CHECKS=1 KWIN_SCREENSHOT_NO_PERMISSION_CHECKS=1 DBUS_SYSTEM_BUS_ADDRESS="unix:path=$t/none" PULSE_SERVER="unix:$t/none" PIPEWIRE_REMOTE=none XDG_CURRENT_DESKTOP=KDE timeout 60 dbus-run-session -- bash "$0"
fi
cd "$T"
kwin_wayland --virtual --width 1280 --height 720 --no-lockscreen --socket wayland-koro 2>kwin.log & k=$!
for _ in $(seq 50); do [ -S "$T/run/wayland-koro" ] && break; sleep .1; done
export WAYLAND_DISPLAY=wayland-koro QT_QPA_PLATFORM=wayland; dbus-update-activation-environment WAYLAND_DISPLAY QT_QPA_PLATFORM PATH 2>/dev/null
shot() { timeout 8 spectacle -b -n -f -o "$T/$1.png" >/dev/null 2>&1; }
koroalex servir > koroalex.log 2>&1 & s=$!
plasmashell --no-respawn > plasma.log 2>&1 & p=$!
for _ in $(seq 60); do busctl --user status org.kde.plasmashell >/dev/null 2>&1 && break; sleep .2; done; shot 0; sleep 9; shot 1_allowed
koroalex bloquea; sleep 1.2; shot 2_blocked
if [ -n "$POINTER" ]; then { for l in $CLICKS; do echo "${l//_/ }"; sleep .5; done; sleep 1.5; } | "$POINTER" > /dev/null; ls state/koroalex/blocked 2>&1; shot 3_clicked; fi
kill $p $s $k; sleep 1; kill -9 $p $k 2>/dev/null; grep -iE "koroalex" plasma.log | head; tail -4 koroalex.log
