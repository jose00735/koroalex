"""Koroalex with the real KWin, programs and KoroKodi, inside KoroKodi's isolated session:
   KOROALEX=path/to/koroalex SCRIPT=tests/live.py korokodi/tests/live.sh PACKAGE OUT LIBRARY"""
import json, os, pathlib, subprocess, sys, time, urllib.request
T = pathlib.Path(sys.argv[1])
exe = str(T.parent / "koroalex")
(T / "bin").mkdir(exist_ok=True)
(T / "data/applications").mkdir(parents=True, exist_ok=True)
log = T / "speaker.log"; log.write_text("")
def tool(name, text):
    f = T / "bin" / name; f.write_text(text); f.chmod(0o755); return f
tool("pactl", f'''#!/bin/sh
case "$*" in *list*) echo '[{{"name":"hdmi-out","description":"HDMI","mute":false,"volume":{{"l":{{"value":65536}}}}}},{{"name":"bluez_output.AA","description":"MX","mute":false,"volume":{{"l":{{"value":32768}}}}}}]';;
get-default-sink) echo hdmi-out;; *) echo "$*" >> {log};; esac
''')
again = tool("kodi-again", f'''#!/bin/sh
exec bwrap --overlay-src "$ROOT" --overlay-src "$T/pkg" --tmp-overlay / --dev-bind /dev /dev --proc /proc --ro-bind /sys /sys --tmpfs /tmp --ro-bind /home /home --bind "$T" "$T" --ro-bind "$DATA" "$DATA" --setenv KOROKODI_DATA "$DATA" /usr/lib/korokodi/korokodi.bin --windowing=wayland --audio-backend=alsa
''')
(T / "data/applications/korokodi.desktop").write_text(f"[Desktop Entry]\nType=Application\nName=KoroKodi\nExec={again}\n")
env = {**os.environ, "PATH": f"{T}/bin:/usr/bin", "KOROALEX_KODI": "127.0.0.1:19090", "LANG": "es_CO.UTF-8"}
subprocess.run(["dbus-update-activation-environment", "T", "ROOT", "DATA"], env=env)
bad = 0
def until(what, test, limit=15):
    global bad
    end = time.time() + limit
    while time.time() < end:
        if test(): print("ok   ", what, flush=True); return
        time.sleep(.3)
    bad += 1; print("WRONG", what, flush=True)
def say(text):
    r = subprocess.run([exe, "di", text], env=env, capture_output=True, text=True, timeout=95)
    return (r.stdout + r.stderr).strip()
def order(text, test, limit=15):
    a = say(text); until(f"«{text}» → {a}", test, limit)
def rpc(method, **p):
    import socket
    try:
        with socket.create_connection(("127.0.0.1", 19090), 2) as s:
            s.settimeout(3); s.sendall(json.dumps({"jsonrpc": "2.0", "id": 9, "method": method, "params": p}).encode()); buf = b""
            while True:
                got = s.recv(65536)
                if not got: return None
                buf += got
                d, at = json.JSONDecoder(), 0; text = buf.decode(errors="ignore")
                while at < len(text):
                    try: m, at = d.raw_decode(text, at)
                    except ValueError: break
                    if m.get("id") == 9: return m.get("result")
    except OSError:
        return None
runs = lambda name: any((p / "comm").exists() and (p / "comm").read_text().strip() == name and str(T) in (p / "environ").read_bytes().decode(errors="ignore") for p in pathlib.Path("/proc").glob("[0-9]*") if os.access(p / "environ", os.R_OK))
playing = lambda name: name in json.dumps(rpc("Player.GetItem", playerid=1, properties=["file"]) or "") and bool(rpc("Player.GetActivePlayers"))
speaker = lambda s: s in log.read_text()
until("KoroKodi has its library", lambda: len((rpc("VideoLibrary.GetMovies") or {}).get("movies", [])) >= 4, 60)
if "second" not in str(T):  # an output folder with this name does only the second half
    order("por favor abre la calculadora", lambda: runs("kcalc")); time.sleep(2)
    order("cierra la calculadora", lambda: not runs("kcalc"))
    order("cierra la calculadora", lambda: True)
    order("por favor sube el volumen del parlante bluetooth a 35", lambda: speaker("set-sink-volume bluez_output.AA 35%"))
    order("baja el volumen", lambda: speaker("set-sink-volume hdmi-out 90%"))
    order("silencia el parlante", lambda: speaker("set-sink-mute bluez_output.AA 1"))
    order("reproduce shrek dos", lambda: playing("Shrek 2"))
    order("pausa", lambda: (rpc("Player.GetProperties", playerid=1, properties=["speed"]) or {}).get("speed") == 0)
order("cierra kodi", lambda: rpc("JSONRPC.Ping") is None, 20)
time.sleep(2)
order("reproduce matrix", lambda: playing("Matrix"), 40)
# as an Echo would
conf = pathlib.Path(env["XDG_CONFIG_HOME"]) / "koroalex/config.yaml"
conf.write_text(conf.read_text().replace("port: 80 ", "port: 18080 "))
d = subprocess.Popen([exe, "servir"], env=env)
def web(path, body=None):
    r = urllib.request.Request("http://127.0.0.1:18080" + path, data=body and json.dumps(body).encode(), method="PUT" if body else "GET")
    return json.load(urllib.request.urlopen(r, timeout=4))
try:
    time.sleep(1); lights = web("/api/x/lights"); print("devices:", [(l["name"], l["state"]["bri"]) for l in lights.values()])
    web("/api/x/lights/2/state", {"on": True, "bri": 51}); until("Echo: speaker at 20", lambda: speaker("bluez_output.AA 20%"))
    web("/api/x/lights/3/state", {"on": False}); until("Echo: the film pauses", lambda: (rpc("Player.GetProperties", playerid=1, properties=["speed"]) or {}).get("speed") == 0)
    web("/api/x/lights/1/state", {"on": False}); until("Echo: Kodi closes", lambda: rpc("JSONRPC.Ping") is None)
finally:
    d.terminate(); d.wait(5)
sys.exit(bad)
