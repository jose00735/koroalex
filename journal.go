package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Entry is one order in the history.
type Entry struct {
	Time   time.Time `json:"time"`
	From   string    `json:"from"` // echo, skill or pc
	Said   string    `json:"said"`
	Answer string    `json:"answer"`
	Done   bool      `json:"done"`
}

// Contact is what an Echo has done with us so far; it tells whether both are in sync.
type Contact struct {
	Searched time.Time `json:"searched"` // someone on the network looked for bridges
	Read     time.Time `json:"read"`     // an Echo read the list of devices
	Ordered  time.Time `json:"ordered"`  // an Echo used one
	Echo     string    `json:"echo"`     // its address
	List     string    `json:"list"`     // the list it read
	Serving  string    `json:"serving"`  // the list the service offers now
	Skill    time.Time `json:"skill"`
	Reached  time.Time `json:"reached"` // the skill's address was opened with a browser, from the internet
	Refused  string    `json:"refused"` // why the skill's last request was turned down
}

const keepBytes = 512 << 10

type Journal struct {
	Dir string

	mu      sync.Mutex
	contact Contact
	saved   time.Time

	Told func(said, answer string) // hears of every order
}

func openJournal() *Journal {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		h, _ := os.UserHomeDir()
		dir = filepath.Join(h, ".local/state")
	}
	j := &Journal{Dir: filepath.Join(dir, "koroalex")}
	_ = os.MkdirAll(j.Dir, 0o700)
	b, _ := os.ReadFile(j.file("contact.json"))
	_ = json.Unmarshal(b, &j.contact)
	return j
}

func (j *Journal) gate() Gate { return Gate{j.file("blocked")} }

func (j *Journal) file(name string) string { return filepath.Join(j.Dir, name) }

// failed tells from the sentence said aloud whether the order was carried out.
func failed(answer string) bool {
	for _, start := range []string{"No ", "Eso ", "Bloqueado: ", "Algo salió mal"} {
		if strings.HasPrefix(answer, start) {
			return true
		}
	}
	return answer == "" || strings.Contains(answer, "no está abierto") || strings.Contains(answer, " está apagado")
}

func (j *Journal) Add(from, said, answer string, known bool) {
	if j == nil {
		return
	}
	if j.Told != nil {
		j.Told(said, answer)
	}
	line, _ := json.Marshal(Entry{time.Now(), from, said, answer, known && !failed(answer)})
	j.mu.Lock()
	defer j.mu.Unlock()
	name := j.file("history.jsonl")
	if i, err := os.Stat(name); err == nil && i.Size() > keepBytes { // the older half goes
		if b, err := os.ReadFile(name); err == nil {
			b = b[len(b)/2:]
			b = b[bytes.IndexByte(b, '\n')+1:]
			if os.WriteFile(name+".new", b, 0o600) == nil {
				_ = os.Rename(name+".new", name)
			}
		}
	}
	f, err := os.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	f.Write(append(line, '\n'))
}

// History returns the latest orders, newest first.
func (j *Journal) History(limit int) []Entry {
	b, _ := os.ReadFile(j.file("history.jsonl"))
	lines := bytes.Split(bytes.TrimSpace(b), []byte("\n"))
	out := []Entry{}
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		var e Entry
		if json.Unmarshal(lines[i], &e) == nil {
			out = append(out, e)
		}
	}
	return out
}

// Note changes the contact; an Echo asks often, so it is only written when something new happened or a while passed.
func (j *Journal) Note(change func(*Contact)) {
	if j == nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	was := j.contact
	change(&j.contact)
	now := j.contact
	news := was.Echo != now.Echo || was.List != now.List || was.Serving != now.Serving || was.Refused != now.Refused || was.Ordered != now.Ordered || was.Read.IsZero() || was.Searched.IsZero() || was.Skill != now.Skill || was.Reached != now.Reached
	if !news && time.Since(j.saved) < 15*time.Second {
		return
	}
	b, _ := json.Marshal(now)
	name := j.file("contact.json")
	if os.WriteFile(name+".new", b, 0o600) == nil && os.Rename(name+".new", name) == nil {
		j.saved = time.Now()
	}
}

func listID(devices []Device) string {
	names := []string{}
	for _, d := range devices {
		names = append(names, d.Name)
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(names, "\n"))))[:12]
}

type deviceStatus struct {
	Name  string   `json:"name"`
	Say   []string `json:"say"`
	Means []string `json:"means"`
}

// theme follows the desktop's colours: "dark" or "light".
func theme() string {
	dir, _ := os.UserConfigDir()
	b, _ := os.ReadFile(filepath.Join(dir, "kdeglobals"))
	_, window, _ := strings.Cut(string(b), "[Colors:Window]")
	window, _, _ = strings.Cut(window, "\n[")
	if _, color, ok := strings.Cut(window, "BackgroundNormal="); ok {
		var r, g, bl int
		if n, _ := fmt.Sscanf(color, "%d,%d,%d", &r, &g, &bl); n == 3 && r*299+g*587+bl*114 < 128000 {
			return "dark"
		}
	}
	return "light"
}

// status is everything the window shows.
func status(cfg Config, j *Journal) map[string]any {
	output := func(name string, args ...string) string {
		b, _ := exec.Command(name, args...).Output()
		return strings.TrimSpace(string(b))
	}
	ip, _ := home()
	c := j.contact
	service := output("systemctl", "--user", "is-active", "koroalex")
	problem := ""
	if service != "active" {
		problem = output("journalctl", "--user", "-u", "koroalex", "-n", "1", "-o", "cat", "--no-pager")
	}
	answers := false
	if ip != "" && cfg.Echo.Port > 0 {
		web := http.Client{Timeout: time.Second}
		if r, err := web.Get(fmt.Sprintf("http://%s/description.xml", net.JoinHostPort(ip, fmt.Sprint(cfg.Echo.Port)))); err == nil {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
			r.Body.Close()
			answers = strings.Contains(string(b), "Koroalex")
		}
	}
	devices, routines := []deviceStatus{}, []map[string]any{}
	for _, d := range cfg.Devices {
		s := deviceStatus{Name: d.Name, Say: []string{"Alexa, enciende " + d.Name, "Alexa, apaga " + d.Name}, Means: []string{d.On, d.Off}}
		if d.Speaker != "" || d.Level != "" {
			s.Say = append(s.Say, "Alexa, pon "+d.Name+" al 35 por ciento")
			s.Means = append(s.Means, "volumen al 35")
		}
		if d.Speaker != "" {
			s.Means[0], s.Means[1] = "quita el silencio", "silencia"
		}
		for i, off := range []bool{false, true} { // what does nothing is not offered
			if d.Speaker == "" && [2]string{d.On, d.Off}[i] == "" {
				k := i - (2 - len(s.Say))
				s.Say, s.Means = slices.Delete(s.Say, k, k+1), slices.Delete(s.Means, k, k+1)
			}
			if phrase := [2]string{d.SayOn, d.SayOff}[i]; phrase != "" {
				for _, p := range strings.Split(phrase, "|") {
					routines = append(routines, map[string]any{"phrase": strings.TrimSpace(p), "device": d.Name, "off": off})
				}
			}
		}
		devices = append(devices, s)
	}
	list := listID(cfg.Devices)
	return map[string]any{
		"version": version, "theme": theme(), "service": service, "enabled": output("systemctl", "--user", "is-enabled", "koroalex") == "enabled", "problem": problem,
		"address": ip, "port": cfg.Echo.Port, "answers": answers, "contact": c,
		"restart": service == "active" && c.Serving != list, // the settings changed after it started
		"synced":  service == "active" && answers && !c.Read.IsZero() && c.List == list && c.Serving == list,
		"stale":   !c.Read.IsZero() && c.List != list,
		"devices": devices, "routines": routines, "allowed": j.gate().Allowed(), "config": configFile(),
		"skill":   map[string]any{"on": cfg.Skill.ID != "", "name": cfg.Skill.Name, "port": cfg.Skill.Port, "id": cfg.Skill.ID, "tunnel": lookTunnel(cfg.Skill.Port), "reached": !c.Reached.IsZero(), "seen": !c.Skill.IsZero(), "refused": c.Refused},
		"left":    append([]string{}, cfg.Left...),
		"guide":   j.guide(),
		"history": j.History(500),
	}
}
