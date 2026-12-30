#!/bin/bash
# Pictures of the window on an invisible screen, with pretended states.   tests/window.sh KOROALEX WINDOW OUT
#   GUIDE=1: every step of the private skill's guide instead
#   DARK=1: with dark desktop colours    POINTER=PROGRAM: also real clicks, in a small window
set -u
here=$(cd "$(dirname "$(readlink -f "$0")")/.." && pwd)
if [ -z "${INSIDE:-}" ]; then
  mkdir -p "$3"; t=$(readlink -f "$3"); mkdir -p "$t"/{bin,run,home,state/koroalex,data/applications,data/icons/hicolor/scalable/apps}; cp "$here/packaging/koroalex.desktop" "$t/data/applications/"; cp "$here/packaging/koroalex.svg" "$t/data/icons/hicolor/scalable/apps/"; chmod 700 "$t/run"; cp "$1" "$t/bin/koroalex"; cp "$2" "$t/bin/window"; rm -f "$t"/run/wayland-*
  printf '#!/bin/sh\ncase "$*" in *is-active*) cat %s/service;; *is-enabled*) echo enabled;; *) echo "$*" >> %s/asked;; esac\n' "$t" "$t" > "$t/bin/systemctl"
  printf '#!/bin/sh\necho "listen tcp :80: bind: permission denied"\n' > "$t/bin/journalctl"; chmod +x "$t"/bin/*
  exec env -i GUIDE="${GUIDE:-}" POINTER="${POINTER:-}" DARK="${DARK:-}" PATH="$t/bin:/usr/bin" T="$t" INSIDE=1 HOME="$t/home" XDG_DATA_HOME="$t/data" XDG_RUNTIME_DIR="$t/run" XDG_STATE_HOME="$t/state" LANG=es_CO.UTF-8 KWIN_WAYLAND_NO_PERMISSION_CHECKS=1 KWIN_SCREENSHOT_NO_PERMISSION_CHECKS=1 KOROALEX_WINDOW="$t/bin/window" KOROALEX_SCRIPT="$t/script" XDG_CONFIG_HOME="$t/conf" KOROALEX_KODI=127.0.0.1:1 \
    DBUS_SYSTEM_BUS_ADDRESS="unix:path=$t/none" PULSE_SERVER="unix:$t/none" PIPEWIRE_REMOTE=none XDG_CURRENT_DESKTOP=KDE timeout 60 dbus-run-session -- bash "$0" "${@:4}"
fi
cd "$T"
kwin_wayland --virtual --width 1200 --height 1000 --no-lockscreen --socket wayland-koro 2>kwin.log & k=$!
for _ in $(seq 50); do [ -S "$T/run/wayland-koro" ] && break; sleep .1; done
export WAYLAND_DISPLAY=wayland-koro; dbus-update-activation-environment WAYLAND_DISPLAY PATH 2>/dev/null
shot() { timeout 8 spectacle -b -n -f -o "$T/$1.png" >/dev/null 2>&1; }
history=$T/state/koroalex/history.jsonl; contact=$T/state/koroalex/contact.json
rm -f "$history" "$contact" "$T/state/koroalex/blocked"; echo inactive > service
list=$(koroalex estado | python3 -c 'import hashlib,json,sys; print(hashlib.sha256("\n".join(d["name"] for d in json.load(sys.stdin)["devices"]).encode()).hexdigest()[:12])')
mkdir -p conf; [ -z "${DARK:-}" ] || printf '[Colors:Window]\nBackgroundNormal=32,35,38\n' > conf/kdeglobals
cat > script <<'S'
9 $("t-history").click()
13 $("order").value = "abre un 'disparate'"; $("send").click()
16 [$("result").textContent, $("result").className, document.querySelectorAll(".entry").length, document.querySelectorAll(".entry.failed").length].join("|")
16.5 document.querySelector("[data-show=failed]").click(); document.querySelectorAll(".entry").length
17 document.querySelector("[data-show=all]").click(); $("search").value = "matrix"; $("search").oninput(); document.querySelectorAll(".entry").length
17.5 $("search").value = ""; $("search").oninput(); $("t-link").click()
24.5 $("t-skill").click(); [document.documentElement.dataset.wall, document.querySelectorAll('.lesson > li').length, document.querySelector('.lesson .now h3').textContent].join('|')
29 $("t-history").click(); $("forget").click(); $("forget").textContent
29.5 $("forget").click()
32 document.querySelectorAll(".entry").length + " left; " + document.documentElement.scrollWidth + "/" + innerWidth
35 $("t-link").click(); document.querySelector("[data-id=routine]").click(); document.querySelector("[data-id=routine]").scrollIntoView(); document.documentElement.dataset.wall + " " + $("headline").textContent
S
if [ -n "$GUIDE" ]; then # the steps tick by themselves when what they wait for happens; nothing here is real
  rm -f "$T/state/koroalex/guide" conf/koroalex/config.yaml; koroalex config >/dev/null; koroalex estado >/dev/null; echo active > service
  printf '#!/bin/sh\n[ "$1" = status ] && exec cat %s/ts\nexec cat %s/fn\n' "$T" "$T" > bin/tailscale; chmod +x bin/tailscale; printf '#!/bin/sh\necho %s\n' "'s \"copiado: amzn1.ask.skill.0a1b2c3d-1111-2222-3333-0123456789ab otra cosa\"'" > bin/busctl; chmod +x bin/busctl; echo '{"BackendState":"NeedsLogin"}' > ts; echo '{}' > fn
  now='document.querySelector(".lesson .now h3")?.textContent'; high='innerWidth + "/" + document.documentElement.scrollWidth'
  step() { echo "$1 document.querySelector('[data-step=$2]').click(); document.querySelector('[data-step=$2]').scrollIntoView(); $high"; }
  { echo '5 $("t-skill").click(); '"$now"; echo '8 document.querySelector(".inside .do:not(.quiet)").textContent + "|" + [...document.querySelectorAll(".inside > .do")].map(b => { b.click(); return b.textContent; })'
    echo "12 $now"; echo "17 $now"; echo "18 $now"; echo "18.2 document.querySelector('[data-step=create]').scrollIntoView(); $high"; step 21 model; step 24 endpoint; step 27 id
    echo '29.5 document.querySelector(".inside input").value = "hola"; document.querySelector(".inside input").oninput(); document.querySelector(".inside form button").click()'; echo '31 $("trouble").textContent'
    echo '31.2 document.querySelector(".inside .stack .do").click()'; echo '32 document.querySelector(".inside input").value'; echo '32.2 document.querySelector(".inside form button").click()'
    step 34 test; step 37 reach; echo "40 $now"; echo '44 $("skill").querySelector("h2").textContent + "|" + document.querySelector(".progress span").textContent'; echo '44.2 document.querySelectorAll(".help > button")[document.querySelectorAll(".help > button").length - 4].click(); $("skill").scrollTop = 1e6'; echo '47 [...document.querySelectorAll("#skill h2")].find(x => x.textContent.startsWith("Para el")).scrollIntoView(); [...document.querySelectorAll("#skill > h2")].map(x => x.textContent).join("|")'; } > script
  begin=$(date +%s%N); at() { local left=$(( ($1 * 100000000) - ($(date +%s%N) - begin) )); [ $left -le 0 ] || sleep "$(printf '%d.%09d' $((left/1000000000)) $((left%1000000000)))"; }
  koroalex ventana > app.log 2>&1 & a=$!
  at 65; shot g1_account; at 105; shot g2_tailscale
  echo '{"BackendState":"Running","Self":{"DNSName":"pc.ejemplo.ts.net."}}' > ts; at 140; shot g3_address
  echo '{"Web":{"pc.ejemplo.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:47890"}}}},"AllowFunnel":{"pc.ejemplo.ts.net:443":true}}' > fn
  at 195; shot g4_create; at 225; shot g5_model; at 255; shot g6_endpoint; at 285; shot g7_id; at 355; shot g9_test; at 385; shot g8_reach
  n=$(date -Iseconds); for m in create model endpoint test; do koroalex paso $m; done; at 395; printf '{"skill":"%s","reached":"%s"}' "$n" "$n" > "$contact"; at 460; shot g10_ready; at 485; shot g11_pc
  grep -A2 '^skill' conf/koroalex/config.yaml | head -4; cat asked; kill $a $k; wait $k 2>/dev/null; grep -E 'script|interface|koroalex|panic' app.log | head -40; exit
fi
if [ -n "$POINTER" ]; then # the window at its smallest, in the corner; then the hand opens the tab, tries an order and scrolls
  echo '9 1' > script; echo 'const small = w => { if (w.resourceClass == "koroalex") w.frameGeometry = {x: 0, y: 0, width: 720, height: 560}; }; workspace.windowList().forEach(small); workspace.windowAdded.connect(w => { small(w); w.frameGeometryChanged.connect(() => { if (w.width > 730) small(w); }); });' > small.js
  for _ in $(seq 50); do busctl --user status org.kde.KWin >/dev/null 2>&1 && break; sleep .1; done
  busctl --user call org.kde.KWin /Scripting org.kde.kwin.Scripting loadScript ss "$T/small.js" small >/dev/null; busctl --user call org.kde.KWin /Scripting org.kde.kwin.Scripting start
  koroalex ventana > app.log 2>&1 & a=$!; sleep 5; shot s1_small
  { for l in "$@"; do echo "$l"; sleep .6; done; sleep 1; } | "$POINTER" >/dev/null; shot s2_clicked
  cat "$history" 2>/dev/null; kill $a $k; exit
fi
begin=$(date +%s%N); at() { local left=$(( ($1 * 100000000) - ($(date +%s%N) - begin) )); [ $left -le 0 ] || sleep "$(printf '%d.%09d' $((left/1000000000)) $((left%1000000000)))"; }
koroalex ventana > app.log 2>&1 & a=$!
say() { printf '{"time":"%s","from":"%s","said":"%s","answer":"%s","done":%s}\n' "$(date -Iseconds -d "$1")" "$2" "$3" "$4" "$5" >> "$history"; }
at 50; shot 1_off
at 80; say '1 day ago' echo 'enciende Netflix' 'Abriendo Netflix' true; say '2 hours ago' skill 'reproduce matrix' 'Abriendo Kodi, ya la pongo' true; say '2 hours ago' kodi 'reproduce matrix' 'Reproduciendo Matrix' true; say '9 minutes ago' echo 'pon Parlante al 35 por ciento' 'Parlante bluetooth al 35 por ciento' true
at 145; shot 2_history
echo active > service; printf '{"serving":"%s"}' "$list" > "$contact"; at 205; shot 3_search
n=$(date -Iseconds); printf '{"serving":"%s","list":"%s","echo":"192.168.1.9","searched":"%s","read":"%s","ordered":"%s"}' "$list" "$list" "$n" "$n" "$n" > "$contact"; at 240; shot 4_synced
at 260; shot 5_skill; at 325; touch "$T/state/koroalex/blocked"; at 365; shot 6_routines
kill $a $k; wait $k 2>/dev/null; grep -E 'script|interface|koroalex|panic' app.log | head -30
