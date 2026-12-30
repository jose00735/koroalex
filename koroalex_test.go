package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
)

type fake struct {
	mu      sync.Mutex
	did     []string
	playing bool // Kodi
	media   bool
	closed  bool // Kodi
}

func (f *fake) log(s string, a ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.did = append(f.did, fmt.Sprintf(s, a...))
}
func (f *fake) KodiUp() bool { return !f.closed }
func (f *fake) Open(n string) (string, error) {
	if n == "las series" || n == "nada" {
		return "", problem("No encuentro el programa " + n)
	}
	f.log("open %s", n)
	return n, nil
}
func (f *fake) Close(n string) (string, error) { f.log("close %s", n); return n, nil }
func (f *fake) Volume(s string, to, by int) (string, int, error) {
	f.log("volume %s %d %d", s, to, by)
	return s, to, nil
}
func (f *fake) Mute(s string, on bool) (string, error) { f.log("mute %s %v", s, on); return s, nil }
func (f *fake) HasSpeaker(n string) bool {
	return strings.Contains(n, "parlante") || strings.Contains(n, "bluetooth") || n == "televisor"
}
func (f *fake) Media(a string) bool { f.log("media %s", a); return f.media }
func (f *fake) Kodi(t string, open bool) (string, bool) {
	f.log("kodi %s %v", t, open)
	return "ok", !strings.Contains(t, "disparate")
}
func (f *fake) KodiPlaying() bool        { return f.playing }
func (f *fake) Power(a string) error     { f.log("power %s", a); return nil }
func (f *fake) Level(string) (int, bool) { return 35, true }

func TestOrders(t *testing.T) {
	for _, c := range []struct {
		said    string
		playing bool
		want    string
	}{
		{"por favor abre Kodi", false, "open kodi"},
		{"please open kodi", false, "open kodi"},
		{"que abra Firefox", false, "open firefox"},
		{"cierra Kodi", true, "close kodi"},
		{"cierra esta ventana", false, "close "},
		{"por favor sube el volumen del parlante bluetooth a 35", false, "volume parlante bluetooth 35 0"},
		{"sube el volumen del parlante bluetooth a treinta y cinco", false, "volume parlante bluetooth 35 0"},
		{"baja el volumen del parlante al 20%", false, "volume parlante 20 0"},
		{"pon el parlante al cincuenta por ciento", false, "volume parlante 50 0"},
		{"pon el volumen al máximo", false, "volume  100 0"},
		{"sube el volumen", false, "volume  -1 10"},
		{"baja el volumen del televisor", false, "volume televisor -1 -10"},
		{"sube el parlante 5", false, "volume parlante -1 5"},
		{"sube el volumen de kodi a 60", true, "kodi sube el volumen a 60 false"},
		{"silencia el parlante", false, "mute parlante true"},
		{"quita el silencio del parlante", false, "mute parlante false"},
		{"reproduce Matrix", false, "kodi reproduce matrix true"},
		{"pon el capítulo 4 de Breaking Bad", false, "kodi pon el capitulo 4 de breaking bad true"},
		{"quita los subtítulos", true, "kodi quita los subtitulos false"},
		{"pausa", true, "kodi pausa false"},
		{"pausa", false, "media pause"},
		{"siguiente canción", false, "media next"},
		{"abre las series", true, "kodi abre las series false"},
		{"bloquea la pantalla", false, "power lock"},
		{"apaga la pantalla", false, "power screen"},
		{"apaga el computador", false, ""},
		{"apaga kodi", false, "close kodi"},
		{"muestra el escritorio", false, "power desktop"},
	} {
		f := &fake{playing: c.playing, media: true}
		_, known := Orders{f, false, nil}.Do(c.said)
		got := ""
		if len(f.did) > 0 {
			got = f.did[len(f.did)-1]
		}
		if got != c.want || !known {
			t.Errorf("%q: %q, want %q", c.said, got, c.want)
		}
	}
	if _, known := (Orders{&fake{}, false, nil}).Do("un disparate"); known {
		t.Error("nonsense was understood")
	}
}

func TestAlias(t *testing.T) {
	for said, want := range map[string][2]string{"abre Cine": {"open kodi", "Abriendo Cine"}, "por favor cierra cine": {"close kodi", "Cerrando Cine"}, "reproduce Matrix en cine": {"kodi reproduce matrix true", "ok"}, "sube el volumen de cine a 60": {"kodi sube el volumen a 60 false", "ok"}, "abre cinemark": {"open cinemark", "Abriendo cinemark"}} {
		f := &fake{}
		a, _ := Orders{f, false, map[string]string{"cine": "korokodi", "musica": "kororythm"}}.Do(said)
		if f.did[len(f.did)-1] != want[0] || a != want[1] {
			t.Errorf("%s: %v, %q", said, f.did, a)
		}
	}
}

func TestApps(t *testing.T) {
	apps := []App{{ID: "org.kde.kcalc", Name: "KCalc", Names: []string{"KCalc", "KCalc", "Calculadora científica"}}, {ID: "korokodi", Name: "KoroKodi", Names: []string{"KoroKodi"}}, {ID: "kodi", Name: "Kodi", Names: []string{"Kodi"}},
		{ID: "firefox", Name: "Firefox", Names: []string{"Firefox", "Firefox", "Navegador web"}}, {ID: "vlc", Name: "Reproductor multimedia VLC", Names: []string{"Reproductor multimedia VLC", "VLC media player"}}}
	for said, want := range map[string]string{"kodi": "korokodi", "la calculadora": "org.kde.kcalc", "k calc": "org.kde.kcalc", "firefox": "firefox", "faierfox": "", "vlc": "vlc", "navegador": "firefox", "photoshop": ""} {
		if a, _ := match(said, apps, map[string]string{"kodi": "korokodi"}); a.ID != want {
			t.Errorf("%s: %q, want %q", said, a.ID, want)
		}
	}
}

func bridge() (*Bridge, *fake) {
	f := &fake{}
	b := &Bridge{Port: 80, Do: Orders{f, false, nil}.FromAlexa, Speaker: f, Devices: []Device{{Name: "Kodi", On: "abre kodi", Off: "cierra kodi"}, {Name: "Parlante", Speaker: "parlante"}}}
	b.init()
	return b, f
}

// ask says "/lights/2" for the second device; its real number is looked up here.
func ask(b *Bridge, method, path, body, from, host string) *httptest.ResponseRecorder {
	if p := strings.Split(path, "/"); len(p) > 4 && p[3] == "lights" && len(p[4]) < 3 {
		for number, n := range b.index {
			if number != 1 && strconv.Itoa(n) == p[4] {
				p[4] = strconv.Itoa(number)
				path = strings.Join(p, "/")
				break
			}
		}
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr, r.Host = from+":5000", host
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	return w
}

func TestBridge(t *testing.T) {
	b, f := bridge()
	const echo, me = "192.168.1.9", "192.168.1.2"
	if w := ask(b, "GET", "/api/koroalex/lights", "", echo, me); !strings.Contains(w.Body.String(), `"name":"Parlante"`) || !strings.Contains(w.Body.String(), `"bri":89`) {
		t.Error(w.Body)
	}
	for _, c := range [][3]string{{"1", `{"on":true}`, "open kodi"}, {"1", `{"on":false}`, "close kodi"}, {"2", `{"on":true,"bri":89}`, "volume parlante 35 0"}, {"2", `{"on":false}`, "mute parlante true"}} {
		w := ask(b, "PUT", "/api/koroalex/lights/"+c[0]+"/state", c[1], echo, me)
		b.busy.Wait()
		if got := f.did[len(f.did)-1]; w.Code != 200 || got != c[2] {
			t.Errorf("%s: %q, want %q", c[1], got, c[2])
		}
	}
	n := len(f.did)
	ask(b, "PUT", "/api/x/lights/1/state", `{"on":true}`, echo, me) // "enciende Kodi", as an Echo says it
	ask(b, "PUT", "/api/x/lights/1/state", `{"on":true,"bri":254}`, echo, me)
	if b.busy.Wait(); len(f.did) != n+1 {
		t.Error("one order was done twice:", f.did[n:])
	}
	n = len(f.did)
	do := b.Do
	b.Do = func(s string, open bool) (string, bool, bool) {
		time.Sleep(300 * time.Millisecond)
		return do(s, open)
	}
	began := time.Now()
	if ask(b, "PUT", "/api/x/lights/1/state", `{"on":false}`, echo, me); time.Since(began) > 50*time.Millisecond {
		t.Error("the Echo was kept waiting")
	}
	b.busy.Wait()
	n = len(f.did)
	for _, c := range [][2]string{{"8.8.8.8", me}, {echo, "evil.example"}} {
		if w := ask(b, "PUT", "/api/koroalex/lights/1/state", `{"on":true}`, c[0], c[1]); w.Code != 403 {
			t.Errorf("%v was let in", c)
		}
	}
	b.Allow = []string{"192.168.1.10"}
	if w := ask(b, "GET", "/api/x/lights", "", echo, me); w.Code != 403 || len(f.did) != n {
		t.Error("not on the list, but let in")
	}
	if !asksForUs("M-SEARCH * HTTP/1.1\r\nMAN: \"ssdp:discover\"\r\nST: ssdp:all\r\n") || asksForUs("NOTIFY * HTTP/1.1\r\n") {
		t.Error("discovery")
	}
}

func TestSkill(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	now := time.Now()
	cert := func(name string) (*x509.Certificate, []byte) {
		c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
		der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		c, _ = x509.ParseCertificate(der)
		return c, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	good, goodPEM := cert("echo-api.amazon.com")
	bad, badPEM := cert("example.com")
	roots := x509.NewCertPool()
	roots.AddCert(good)
	roots.AddCert(bad)
	const right = "https://s3.amazonaws.com/echo.api/cert.pem"
	send := func(id, from string, at time.Time, spoil bool, pemBytes []byte) (int, string, []string) {
		f := &fake{}
		s := &Skill{ID: "amzn1.mine", Do: Orders{f, false, nil}.FromAlexa, Film: "Netflix", On: f.KodiUp, Roots: roots, Now: time.Now, Get: func(string) ([]byte, error) { return pemBytes, nil }}
		body, _ := json.Marshal(map[string]any{"context": map[string]any{"System": map[string]any{"application": map[string]any{"applicationId": id}}},
			"request": map[string]any{"type": "IntentRequest", "timestamp": at.UTC().Format(time.RFC3339), "intent": map[string]any{"name": "Reproduce", "slots": map[string]any{"orden": map[string]any{"value": "matrix"}}}}})
		sum := sha256.Sum256(body)
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		if spoil {
			body = bytes.Replace(body, []byte("matrix"), []byte("shrekk"), 1)
		}
		r := httptest.NewRequest(http.MethodPost, "/alexa", bytes.NewReader(body))
		r.Header.Set("Signature-256", base64.StdEncoding.EncodeToString(sig))
		r.Header.Set("SignatureCertChainUrl", from)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code, w.Body.String(), f.did
	}
	if code, body, did := send("amzn1.mine", right, now, false, goodPEM); code != 200 || !strings.Contains(body, `"text":"ok"`) || did[len(did)-1] != "kodi reproduce matrix false" {
		t.Error(code, body, did)
	}
	for name, c := range map[string]struct {
		id, from string
		at       time.Time
		spoil    bool
		pem      []byte
	}{"another skill": {"amzn1.other", right, now, false, goodPEM}, "old": {"amzn1.mine", right, now.Add(-time.Hour), false, goodPEM}, "changed": {"amzn1.mine", right, now, true, goodPEM},
		"other name": {"amzn1.mine", right, now, false, badPEM}, "other place": {"amzn1.mine", "https://s3.amazonaws.com/echo.api/../evil/c.pem", now, false, goodPEM}, "http": {"amzn1.mine", "http://s3.amazonaws.com/echo.api/c.pem", now, false, goodPEM}} {
		if code, _, did := send(c.id, c.from, c.at, c.spoil, c.pem); code != 400 || len(did) != 0 {
			t.Errorf("%s: %d %v", name, code, did)
		}
	}
}

func TestDefaults(t *testing.T) {
	var c Config
	if err := yaml.UnmarshalWithOptions(defaults, &c, yaml.Strict()); err != nil || len(c.Devices) == 0 || c.Power || c.Skill.ID != "" {
		t.Error(err, c)
	}
	for _, d := range c.Devices { // every device must hold orders Koroalex knows
		for _, order := range []string{d.On, d.Off} {
			if order != "" {
				if _, known := (Orders{&fake{}, false, nil}).Do(order); !known {
					t.Errorf("%s: %q", d.Name, order)
				}
			}
		}
	}
}

func TestJournal(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	b, _ := bridge()
	b.Journal = openJournal()
	const echo, me = "192.168.1.9", "192.168.1.2"
	ask(b, "GET", "/api/x/lights", "", me, me) // this PC itself
	if !b.Journal.contact.Read.IsZero() {
		t.Error("asking ourselves counted as an Echo")
	}
	ask(b, "GET", "/api/x/lights/1", "", echo, me)
	if !b.Journal.contact.Read.IsZero() {
		t.Error("asking about one device counted as reading the list")
	}
	ask(b, "GET", "/api/x/lights", "", echo, me)
	ask(b, "PUT", "/api/x/lights/1/state", `{"on":true}`, echo, me)
	b.busy.Wait()
	ask(b, "PUT", "/api/x/lights/2/state", `{"on":true,"bri":89}`, echo, me)
	b.busy.Wait()
	b.Journal.Add("pc", "abre nada", "No encuentro el programa nada", true)
	j := openJournal() // as the window reads it
	if c := j.contact; c.Echo != echo || c.List != listID(b.Devices) || c.Ordered.IsZero() {
		t.Errorf("%+v", c)
	}
	h := j.History(10)
	if len(h) != 3 || h[0].Done || !h[1].Done || h[1].Said != "pon Parlante al 35 por ciento" || h[2].Said != "enciende Kodi" || h[2].Answer != "Abriendo Kodi" {
		t.Errorf("%+v", h)
	}
	for range 5000 {
		j.Add("pc", strings.Repeat("x", 100), "Listo", true)
	}
	if h := j.History(1e6); len(h) < 1000 || len(h) > 4000 {
		t.Error("the history does not stay small:", len(h))
	}
}

// Taking a device away must not turn the others into something else for an Echo that knows them.
func TestNumbersStay(t *testing.T) {
	list := func(names ...string) map[string]string {
		b := &Bridge{}
		for _, n := range names {
			b.Devices = append(b.Devices, Device{Name: n, On: "abre x"})
		}
		b.init()
		out := map[string]string{}
		for number, l := range b.lights() {
			out[l.(map[string]any)["name"].(string)] = number
		}
		return out
	}
	all := list("Netflix", "Película", "Final", "Capítulo", "Adelanto", "Subtítulos", "Sorpresa", "Bafle", "Música", "Bloqueo", "Pantalla del computador", "Escritorio", "Computador", "Reinicio", "Suspensión")
	some := list("Computador", "Bafle", "Netflix", "Película")
	if len(all) != 15 || len(some) != 4 {
		t.Fatal(all, some)
	}
	for name, number := range some {
		if all[name] != number || len(number) < 3 {
			t.Errorf("%s was %s and is %s", name, all[name], number)
		}
	}
	b, f := bridge()
	const echo, me = "192.168.1.9", "192.168.1.2"
	r := httptest.NewRequest("PUT", "/api/x/lights/4/state", strings.NewReader(`{"on":true}`))
	r.RemoteAddr, r.Host = echo+":5000", me
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "not available") || len(f.did) != 0 {
		t.Error("an old number did something:", w.Body, f.did)
	}
}
