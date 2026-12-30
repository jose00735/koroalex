package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
)

// Desktop is the real thing: Plasma 6, PipeWire and KoroKodi.
type Desktop struct {
	cfg     Config
	bus     *dbus.Conn
	kodi    *Kodi
	notice  time.Duration
	opened  atomic.Int64 // when KoroKodi was, in Unix seconds
	mu      sync.Mutex
	pending countdown                             // a shutdown on its way
	hits    chan string                           // what the last window script found
	Later   func(said, answer string, known bool) // for answers that come after Alexa stopped waiting
}

func newDesktop(c Config) (*Desktop, error) {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("session bus: %w", err)
	}
	kodi := os.Getenv("KOROALEX_KODI") // for the tests
	if kodi == "" {
		kodi = "127.0.0.1:9090"
	}
	d := &Desktop{notice: notice, cfg: c, bus: bus, kodi: &Kodi{Addr: kodi}, hits: make(chan string, 1)}
	return d, bus.Export(d.reports(), "/org/koroalex", "org.koroalex.Report")
}

type reports struct{ c chan string }

func (d *Desktop) reports() reports { return reports{d.hits} }

// Windows is called by our own KWin script.
func (r reports) Windows(token string) *dbus.Error {
	select {
	case r.c <- token:
	default:
	}
	return nil
}

func start(name string, args ...string) error {
	c := exec.Command(name, args...)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

func (d *Desktop) Open(name string) (string, error) {
	for site, url := range d.cfg.Sites {
		if score(name, site) == 1 {
			return site, start("xdg-open", url)
		}
	}
	if score(name, "navegador") == 1 || score(name, "internet") == 1 {
		return "el navegador", start("xdg-open", "https://")
	}
	a, ok := match(name, findApps(dataDirs()), d.cfg.Apps)
	if !ok {
		return "", problem("No encuentro el programa " + name)
	}
	if strings.Contains(a.ID, "kodi") {
		d.opened.Store(time.Now().Unix())
	}
	return a.Name, start("kstart", "--application", a.ID)
}

func (d *Desktop) Close(name string) (string, error) {
	if name == "" {
		n, err := d.closeWindows(nil)
		if err == nil && n == 0 {
			err = problem("No hay ninguna ventana al frente")
		}
		return "la ventana", err
	}
	a, ok := match(name, findApps(dataDirs()), d.cfg.Apps)
	if !ok {
		return "", problem("No encuentro el programa " + name)
	}
	if strings.Contains(a.ID, "kodi") {
		d.opened.Store(0)
	}
	if strings.Contains(a.ID, "kodi") && d.kodi.Call("Application.Quit", nil, nil) == nil {
		return a.Name, nil
	}
	n, err := d.closeWindows(a.windowNames())
	if err == nil && n == 0 {
		err = problem(a.Name + " no está abierto")
	}
	return a.Name, err
}

const closeScript = `const names = %s; let n = 0;
const all = names ? workspace.windowList().filter(w => w.normalWindow && (names.includes(String(w.desktopFileName).toLowerCase()) || names.includes(String(w.resourceClass).toLowerCase()))) : [workspace.activeWindow].filter(w => w && w.normalWindow);
for (const w of all) { n++; w.closeWindow(); }
callDBus(%q, "/org/koroalex", "org.koroalex.Report", "Windows", %q + n);
`

// closeWindows asks windows to close, as their X does, so a program can still offer to save.
func (d *Desktop) closeWindows(names []string) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	list, _ := json.Marshal(names)
	token := fmt.Sprintf("koroalex%d:", time.Now().UnixNano())
	f, err := os.CreateTemp(os.Getenv("XDG_RUNTIME_DIR"), "koroalex*.js")
	if err != nil {
		return 0, err
	}
	defer os.Remove(f.Name())
	fmt.Fprintf(f, closeScript, list, d.bus.Names()[0], token)
	f.Close()
	select {
	case <-d.hits:
	default:
	}
	kwin := d.bus.Object("org.kde.KWin", "/Scripting")
	var id int32
	if err := kwin.Call("org.kde.kwin.Scripting.loadScript", 0, f.Name(), token).Store(&id); err != nil {
		return 0, err
	}
	defer kwin.Call("org.kde.kwin.Scripting.unloadScript", 0, token)
	if err := d.bus.Object("org.kde.KWin", dbus.ObjectPath(fmt.Sprintf("/Scripting/Script%d", id))).Call("org.kde.kwin.Script.run", 0).Err; err != nil {
		return 0, err
	}
	end := time.After(3 * time.Second)
	for {
		select {
		case got := <-d.hits:
			if rest, ok := strings.CutPrefix(got, token); ok {
				n := 0
				fmt.Sscan(rest, &n)
				return n, nil
			}
		case <-end:
			return 0, errors.New("KWin did not answer")
		}
	}
}

// ---- speakers

type sink struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Mute        bool   `json:"mute"`
	Volume      map[string]struct {
		Value float64 `json:"value"`
	} `json:"volume"`
}

func (s sink) level() int {
	top := 0.0
	for _, c := range s.Volume {
		top = max(top, c.Value)
	}
	return int(math.Round(top / 655.36))
}

func (d *Desktop) speakerKey(name string) (string, bool) {
	best, key, found := .78, "", false
	for said, k := range d.cfg.Speakers {
		if s := score(name, said); s > best {
			best, key, found = s, k, true
		}
	}
	return key, found
}

func (d *Desktop) HasSpeaker(name string) bool { _, ok := d.speakerKey(name); return ok }

// sink finds a speaker; "" is the one in use.
func (d *Desktop) sink(name string) (sink, string, error) {
	key := ""
	if name != "" {
		var ok bool
		if key, ok = d.speakerKey(name); !ok {
			return sink{}, "", problem("No conozco el parlante " + name)
		}
	}
	out, err := exec.Command("pactl", "-f", "json", "list", "sinks").Output()
	if err != nil {
		return sink{}, "", err
	}
	var all []sink
	if err := json.Unmarshal(out, &all); err != nil {
		return sink{}, "", err
	}
	def, _ := exec.Command("pactl", "get-default-sink").Output()
	for _, s := range all {
		if key == "" && s.Name == strings.TrimSpace(string(def)) || key != "" && strings.Contains(strings.ToLower(s.Name+" "+s.Description), strings.ToLower(key)) {
			if name == "" {
				return s, "Volumen", nil
			}
			return s, strings.ToUpper(name[:1]) + name[1:], nil
		}
	}
	if name == "" {
		name = "ningún parlante"
	}
	return sink{}, "", problem("No está conectado " + name)
}

func (d *Desktop) Volume(speaker string, to, by int) (string, int, error) {
	s, name, err := d.sink(speaker)
	if err != nil {
		return "", 0, err
	}
	if to < 0 {
		to = s.level() + by
	}
	to = max(0, min(100, to))
	if s.Mute && to > 0 {
		_ = exec.Command("pactl", "set-sink-mute", s.Name, "0").Run()
	}
	return name, to, exec.Command("pactl", "set-sink-volume", s.Name, fmt.Sprintf("%d%%", to)).Run()
}

func (d *Desktop) Mute(speaker string, on bool) (string, error) {
	s, name, err := d.sink(speaker)
	if err != nil {
		return "", err
	}
	if speaker == "" {
		name = "El sonido"
	}
	return name, exec.Command("pactl", "set-sink-mute", s.Name, map[bool]string{true: "1", false: "0"}[on]).Run()
}

// Level is what Alexa sees of a speaker.
func (d *Desktop) Level(speaker string) (int, bool) {
	s, _, err := d.sink(speaker)
	return s.level(), err == nil && !s.Mute
}

// ---- other players

func (d *Desktop) Media(action string) bool {
	var names []string
	if d.bus.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names) != nil {
		return false
	}
	did := false
	for _, n := range names {
		if !strings.HasPrefix(n, "org.mpris.MediaPlayer2.") {
			continue
		}
		p := d.bus.Object(n, "/org/mpris/MediaPlayer2")
		v, err := p.GetProperty("org.mpris.MediaPlayer2.Player.PlaybackStatus")
		status, _ := v.Value().(string)
		if err != nil || (action == "play") != (status == "Paused") || action != "play" && status != "Playing" {
			continue
		}
		method := map[string]string{"play": "Play", "pause": "Pause", "next": "Next", "previous": "Previous"}[action]
		if p.Call("org.mpris.MediaPlayer2.Player."+method, 0).Err == nil {
			did = true
			if action != "pause" { // pause silences everything; the rest is for one
				return true
			}
		}
	}
	return did
}

// ---- KoroKodi

func (d *Desktop) opening() bool { return time.Now().Unix()-d.opened.Load() < int64(startup.Seconds()) }

func (d *Desktop) KodiUp() bool { return d.kodi.Up() || d.opening() }

func (d *Desktop) KodiPlaying() bool { return d.kodi.Playing() }

func (d *Desktop) Kodi(text string, open bool) (string, bool) {
	if d.kodi.Up() {
		return d.kodi.Order(text, 4*time.Second)
	}
	if !d.opening() {
		if !open {
			return "", false
		}
		if _, err := d.Open("kodi"); err != nil {
			return said(err), true
		}
	}
	go func() { // Alexa does not wait this long
		for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
			if !d.kodi.Up() {
				continue
			}
			if a, known := d.kodi.Order(text, 5*time.Second); a != "" {
				log.Printf("kodi: %s", a)
				if d.Later != nil {
					d.Later(text, a, known)
				}
				return
			}
		}
		log.Print("kodi did not get ready")
	}()
	return "Abriendo Kodi, ya la pongo", true
}

func (d *Desktop) Power(action string) error {
	switch action {
	case "lock":
		return exec.Command("loginctl", "lock-session").Run()
	case "screen":
		return exec.Command("kscreen-doctor", "--dpms", "off").Run()
	case "desktop":
		return d.bus.Object("org.kde.KWin", "/KWin").Call("org.kde.KWin.showDesktop", 0, true).Err
	case "screen on":
		return exec.Command("kscreen-doctor", "--dpms", "on").Run()
	case "cancel":
		if !d.pending.cancel() {
			return problem("No había nada que cancelar")
		}
		return nil
	case "sleep":
		return exec.Command("systemctl", "suspend").Run()
	}
	method := map[string]string{"off": "logoutAndShutdown", "restart": "logoutAndReboot"}[action]
	stop := d.pending.begin(d.notice, func() {
		if err := d.bus.Object("org.kde.Shutdown", "/Shutdown").Call("org.kde.Shutdown."+method, 0).Err; err != nil {
			log.Print("shutdown: ", err)
		}
	})
	go d.announce(map[string]string{"off": "El computador se apagará en 30 segundos", "restart": "El computador se reiniciará en 30 segundos"}[action], stop)
	return nil
}
