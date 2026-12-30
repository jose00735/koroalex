package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const anID = "amzn1.ask.skill.0a1b2c3d-1111-2222-3333-0123456789ab"

func TestWithSkill(t *testing.T) {
	for name, in := range map[string]string{
		"defaults": string(defaults), "comment": "power: true\nskill:\n  id: \"\"   # aquí\n  port: 1\n", "last": "skill:\n  port: 1\n  id: viejo", "none": "power: true\n", "no id": "skill:\n  port: 1\npower: true\n",
		"other id": "skill:\n\n  # el id: de Amazon\n  name: mi netflix\n  id: x\n  port: 1\n",
	} {
		out, err := withSkill([]byte(in), " "+anID+"\n")
		if err != nil || strings.Count(string(out), anID) != 1 {
			t.Errorf("%s: %v\n%s", name, err, out)
			continue
		}
		again, err := withSkill(out, anID)
		if err != nil || string(again) != string(out) {
			t.Errorf("%s: a second time changes it: %v\n%s", name, err, again)
		}
		if name == "defaults" && strings.Count(string(out), "\n") != strings.Count(in, "\n") || name == "comment" && !strings.Contains(string(out), "# aquí") {
			t.Errorf("%s lost something:\n%s", name, out)
		}
	}
	for _, bad := range []string{"", "amzn1.ask.skill.", anID + "\"\npower: true", "hola"} {
		if _, err := withSkill(defaults, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestMarks(t *testing.T) {
	j := &Journal{Dir: filepath.Join(t.TempDir(), "new")}
	for _, s := range []string{"account", "model", "account"} {
		if err := j.mark(s); err != nil {
			t.Fatal(err)
		}
	}
	if g := j.guide(); len(g) != 1 || g[0] != "model" || j.mark("otro") == nil {
		t.Error(g)
	}
}

func TestTunnel(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if lookTunnel(47890).Installed {
		t.Error("nothing is installed")
	}
	fake := func(status, funnel string) {
		os.WriteFile(filepath.Join(bin, "tailscale"), []byte("#!/bin/sh\nif [ $1 = status ]; then echo '"+status+"'; else echo '"+funnel+"'; fi\n"), 0o755)
	}
	fake(`{"BackendState":"NeedsLogin"}`, `{}`)
	if got := lookTunnel(47890); !got.Installed || got.Login {
		t.Error(got)
	}
	in := `{"BackendState":"Running","Self":{"DNSName":"pc.tail1.ts.net."}}`
	fake(in, `{}`)
	if got := lookTunnel(47890); !got.Login || got.Open || got.Address != "https://pc.tail1.ts.net" {
		t.Error(got)
	}
	fake(in, `{"Web":{"pc.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:47890"}}}},"AllowFunnel":{"pc.tail1.ts.net:443":true}}`)
	if got := lookTunnel(47890); !got.Open {
		t.Error(got)
	}
	if lookTunnel(1).Open {
		t.Error("that goes to another port")
	}
}

func TestReached(t *testing.T) {
	j := &Journal{Dir: t.TempDir()}
	s := &Skill{Now: time.Now, Journal: j}
	get := func(path, login string) *httptest.ResponseRecorder {
		r, w := httptest.NewRequest("GET", path, nil), httptest.NewRecorder()
		if login != "" {
			r.Header.Set("Tailscale-User-Login", login)
		}
		s.ServeHTTP(w, r)
		return w
	}
	if get("/", "").Code != 404 || get("/alexa", "yo").Code != 200 || !j.contact.Reached.IsZero() {
		t.Error("only the skill's own address from the internet counts")
	}
	if w := get("/alexa", ""); !strings.HasPrefix(w.Body.String(), "Funciona") || j.contact.Reached.IsZero() {
		t.Error(w.Body)
	}
}

func TestLeftToSkill(t *testing.T) {
	var c Config
	for _, d := range [][3]string{{"Netflix", "abre kodi", "cierra kodi"}, {"Película", "sigue", "pausa"}, {"Final", "para la película; ve a inicio", ""}, {"Capítulo", "siguiente capítulo", "capítulo anterior"}, {"Adelanto", "adelanta 30 segundos", "retrocede 30 segundos"}, {"Subtítulos", "pon los subtítulos", "quita los subtítulos"}, {"Sorpresa", "pon una película", ""}, {"Bloqueo", "bloquea el computador", ""}, {"Computador", "cancela", "apaga el computador"}} {
		c.Devices = append(c.Devices, Device{Name: d[0], On: d[1], Off: d[2]})
	}
	c.Devices = append(c.Devices, Device{Name: "Bafle", Speaker: "x"}, Device{Name: "Mi final", On: "para la película", Keep: true})
	c.leaveToSkill()
	if len(c.Devices) != 11 {
		t.Error("without the skill nothing goes")
	}
	c.Skill.ID = anID
	c.leaveToSkill()
	if got := strings.Join(c.Left, " "); got != "Final Capítulo Adelanto Subtítulos Sorpresa" || len(c.Devices) != 6 {
		t.Error(got, len(c.Devices))
	}
}

func TestCareful(t *testing.T) {
	did := []string{}
	s := &Skill{Film: "Netflix", On: func() bool { return true }, Do: func(order string, _ bool) (string, bool, bool) {
		did = append(did, order)
		if strings.Contains(order, "vengadores") {
			return "No encuentro vengadores en la biblioteca", false, false
		}
		return "Listo", true, false
	}}
	say := func(intent, slot, pending string) (string, string) {
		var q skillRequest
		q.Request.Type, q.Request.Intent.Name, q.Session.Attributes.Pending = "IntentRequest", intent, pending
		if slot != "" {
			_ = json.Unmarshal([]byte(`{"request":{"type":"IntentRequest","intent":{"name":"`+intent+`","slots":{"orden":{"value":"`+slot+`"},"frase":{"value":"`+slot+`"}}}}}`), &q)
		}
		return s.answer(q)
	}
	text, pending := say("Apaga", "el computador", "")
	if text != "¿Seguro que apago el computador?" || len(did) != 0 {
		t.Fatal(text, did)
	}
	if say("AMAZON.NoIntent", "", pending); len(did) != 0 {
		t.Error("no was not a no:", did)
	}
	if say("AMAZON.YesIntent", "", pending); len(did) != 1 {
		t.Error("yes did nothing")
	}
	if text, _ := say("Apaga", "la pantalla", ""); text != "Listo" {
		t.Error(text)
	}
	if text, _ := say("Libre", "reinicia el pc", ""); !strings.HasPrefix(text, "¿Seguro") {
		t.Error(text)
	}
	if text, _ := say("Pon", "vengadores", ""); !strings.HasSuffix(text, "¿Qué hago?") {
		t.Error("the conversation closed:", text)
	}
}
