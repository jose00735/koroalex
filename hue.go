package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Bridge looks like a Philips Hue bridge, which an Echo finds and uses by itself on the home
// network. Each device of the configuration is one of its lamps.
type Bridge struct {
	Devices []Device
	Allow   []string
	Port    int
	Wait    time.Duration // how long to look for other orders before turning the PC off
	Do      func(order string, open bool) (answer string, known, off bool)
	Film    func() bool // whether KoroKodi is open; nil: do not look
	Speaker interface {
		Level(speaker string) (int, bool)
		Volume(speaker string, to, by int) (string, int, error)
		Mute(speaker string, on bool) (string, error)
	}
	Journal *Journal
	Allowed func() bool // nil: always
	serial  string

	mu    sync.Mutex
	state map[int]*lamp
	asked map[string]time.Time
	index map[int]int    // from the number an Echo knows a lamp by to its place in Devices, from 1
	busy  sync.WaitGroup // orders on their way
}

type lamp struct {
	on   bool
	bri  int // 1 to 254
	at   time.Time
	todo chan func() // its orders, one at a time and as they came
}

func (b *Bridge) init() {
	id, _ := os.ReadFile("/etc/machine-id")
	b.serial = fmt.Sprintf("001788%x", sha256.Sum256(append([]byte("koroalex"), id...)))[:12]
	b.state = map[int]*lamp{}
	b.index = b.numbers()
	for i := range b.Devices {
		l := &lamp{bri: 254, todo: make(chan func(), 8)}
		b.state[i+1] = l
		go func() {
			for f := range l.todo {
				f()
			}
		}()
	}
}

func (b *Bridge) bridgeID() string { return strings.ToUpper(b.serial[:6] + "fffe" + b.serial[6:]) }
func (b *Bridge) uuid() string     { return "2f402f80-da50-11e1-9b23-" + b.serial }

func percent(bri int) int { return int(math.Round(float64(bri) / 254 * 100)) }

func (b *Bridge) light(n int) map[string]any {
	d, l := b.Devices[n-1], b.state[n]
	b.mu.Lock()
	on, bri, fresh := l.on, l.bri, time.Since(l.at) < 5*time.Second
	b.mu.Unlock()
	if d.Speaker != "" && !fresh { // someone may have used the knob; right after an order Alexa wants to hear what it asked for
		if level, sounding := b.Speaker.Level(d.Speaker); sounding || level > 0 {
			on, bri = sounding, max(1, int(math.Round(float64(level)*2.54)))
		}
	}
	if d.Speaker == "" && d.Level == "" && (d.On == "" || d.Off == "") && !fresh { // a button: it goes back by itself
		on = d.On == ""
	}
	h := sha256.Sum256([]byte(d.Name))
	return map[string]any{
		"state": map[string]any{"on": on, "bri": bri, "alert": "none", "mode": "homeautomation", "reachable": true},
		"type":  "Dimmable light", "name": d.Name, "modelid": "LWB010", "manufacturername": "Koroalex", "productname": "Hue white lamp", "swversion": "1.0",
		"uniqueid": fmt.Sprintf("00:17:88:01:%02x:%02x:%02x:%02x-0b", h[0], h[1], h[2], h[3]),
	}
}

func (b *Bridge) lights() map[string]any {
	out := map[string]any{}
	for number, n := range b.index {
		if number != 1 {
			out[strconv.Itoa(number)] = b.light(n)
		}
	}
	return out
}

// numbers comes from the names, not from the order: an Echo keeps using the numbers it once read, and
// after a change in the list "Película" must not become something else.
func (b *Bridge) numbers() map[int]int {
	out := map[int]int{}
	for i, d := range b.Devices {
		h := sha256.Sum256([]byte(d.Name))
		number := 100 + (int(h[4])<<16|int(h[5])<<8|int(h[6]))%9900
		for out[number] != 0 {
			number++
		}
		out[number] = i + 1
	}
	if len(b.Devices) > 0 {
		out[1] = 1 // up to 0.5 they were counted from one; the first still answers to that until the Echo looks again
	}
	return out
}

func (b *Bridge) config() map[string]any {
	return map[string]any{"name": "Koroalex", "bridgeid": b.bridgeID(), "modelid": "BSB002", "apiversion": "1.24.0", "swversion": "1941132080", "mac": b.serial, "linkbutton": true, "datastoreversion": "70", "factorynew": false}
}

// set takes note of an order and carries it out behind the scenes: the Echo stays silent, and may
// complain, until it is answered.
func (b *Bridge) set(n int, on *bool, bri *int) (off bool) {
	d, l := b.Devices[n-1], b.state[n]
	b.mu.Lock()
	was, since := l.on, time.Since(l.at)
	blocked := b.Allowed != nil && !b.Allowed()
	if bri != nil {
		l.bri, l.on = max(1, min(254, *bri)), *bri > 0
	}
	if on != nil {
		l.on = *on
	}
	l.at = time.Now()
	isOn, level := l.on, percent(l.bri)
	b.mu.Unlock()
	// "enciende X" comes twice, as on and as 100 %; twice "la siguiente" would skip one
	if (d.Speaker == "" && d.Level == "" || blocked) && isOn == was && (since < time.Second || bri != nil && since < 5*time.Second) {
		return false
	}
	b.busy.Add(1)
	began, needs := time.Now(), make(chan bool, 1)
	select {
	case l.todo <- func() {
		defer b.busy.Done()
		if blocked {
			b.log(d, isOn, bri != nil, level, refusal)
			needs <- false
			return
		}
		needs <- b.carryOut(d, isOn, bri != nil, level, began)
		log.Printf("echo: %s took %d ms", d.Name, time.Since(began).Milliseconds())
	}:
	default: // something is stuck; more of the same would not help
		b.busy.Done()
		return false
	}
	// With KoroKodi closed a film order fails at once, and the Echo gets to know. Nobody else waits.
	if b.Film != nil && d.Speaker == "" && !d.Alone && !b.Film() {
		select {
		case off = <-needs:
		case <-time.After(300 * time.Millisecond):
		}
	}
	return off
}

// crowd: Alexa switched other things at the same moment, as with "apaga todo".
func (b *Bridge) crowd(d Device, at time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, other := range b.Devices {
		if t := b.state[i+1].at; other.Name != d.Name && t.Sub(at).Abs() < 3*time.Second {
			return true
		}
	}
	return false
}

// several orders of one device are separated by ";"; the first one gives the answer.
func (b *Bridge) each(orders string) (answer string, off bool) {
	for i, o := range strings.Split(orders, ";") {
		a, _, closed := b.Do(strings.TrimSpace(o), false)
		if i == 0 {
			answer = a
		}
		if closed {
			return answer + ". Primero di «Alexa, enciende " + strings.TrimSuffix(answer, " está apagado") + "»", true
		}
	}
	return
}

func (b *Bridge) carryOut(d Device, isOn, leveled bool, level int, at time.Time) (off bool) {
	order := map[bool]string{true: d.On, false: d.Off}[isOn]
	if d.Alone && !strings.HasPrefix(order, "cancela") {
		time.Sleep(b.Wait)
		if b.crowd(d, at) {
			b.log(d, isOn, false, level, "No lo hice: Alexa movió varias cosas a la vez")
			return false
		}
	}
	var a string
	switch {
	case d.Speaker != "" && isOn && leveled:
		name, n, err := b.Speaker.Volume(d.Speaker, level, 0)
		a, _ = reply(fmt.Sprintf("%s al %d por ciento", name, n), err)
	case d.Speaker != "":
		name, err := b.Speaker.Mute(d.Speaker, !isOn)
		a, _ = reply(map[bool]string{true: name + " en silencio", false: "Vuelve a sonar " + name}[!isOn], err)
	case leveled && isOn && d.Level != "":
		a, off = b.each(strings.ReplaceAll(d.Level, "{}", strconv.Itoa(level)))
	case order == "":
		a = "No hay nada que hacer ahí"
	default:
		a, off = b.each(order)
	}
	b.log(d, isOn, leveled, level, a)
	return off
}

func (b *Bridge) log(d Device, isOn, leveled bool, level int, a string) {
	log.Printf("echo: %s on=%v: %s", d.Name, isOn, a)
	asked := map[bool]string{true: "enciende ", false: "apaga "}[isOn] + d.Name
	if isOn && leveled && (d.Speaker != "" || d.Level != "") {
		asked = fmt.Sprintf("pon %s al %d por ciento", d.Name, level)
	}
	b.Journal.Add("echo", asked, a, true)
}

// allowed: only this home's network, and never a web page that reached us through a made-up name.
func (b *Bridge) allowed(r *http.Request) bool {
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := from.Addr().Unmap()
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if _, err := netip.ParseAddr(host); err != nil {
		return false
	}
	if len(b.Allow) > 0 && !ip.IsLoopback() {
		return slices.Contains(b.Allow, ip.String())
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

// note remembers what the Echo did. This PC asking itself does not count.
func (b *Bridge) note(r *http.Request, p []string) {
	from, _, _ := net.SplitHostPort(r.RemoteAddr)
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	if from == host || strings.HasPrefix(from, "127.") || from == "::1" {
		return
	}
	b.follow(r, p)
	b.Journal.Note(func(c *Contact) {
		switch {
		case r.Method == http.MethodPut:
			c.Echo, c.Ordered = from, time.Now()
		case r.Method == http.MethodGet && p[0] == "api" && (len(p) == 2 && p[1] != "config" || len(p) == 3 && p[2] == "lights"): // the whole list; one lamp alone proves nothing
			c.Echo, c.Read, c.List = from, time.Now(), listID(b.Devices)
		}
	})
}

// follow writes down, once every ten minutes, which devices an Echo asks about: when one is missing in
// the Alexa app, this tells whether the Echo ever saw it.
func (b *Bridge) follow(r *http.Request, p []string) {
	if r.Method != http.MethodGet || p[0] != "api" {
		return
	}
	what := ""
	if len(p) == 3 && p[2] == "lights" || len(p) == 2 && p[1] != "config" {
		what = fmt.Sprintf("the whole list, %d devices", len(b.Devices))
	} else if len(p) == 4 && p[2] == "lights" {
		if n, err := strconv.Atoi(p[3]); err == nil && b.index[n] > 0 {
			what = b.Devices[b.index[n]-1].Name
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if what == "" || time.Since(b.asked[what]) < 10*time.Minute {
		return
	}
	if b.asked == nil {
		b.asked = map[string]time.Time{}
	}
	b.asked[what] = time.Now()
	log.Printf("echo: read %s", what)
}

func (b *Bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !b.allowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	send := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	p := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	b.note(r, p)
	switch {
	case p[0] == "description.xml":
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprintf(w, description, r.Host, r.Host, b.serial, b.uuid())
	case p[0] != "api":
		http.NotFound(w, r)
	case len(p) == 1 && r.Method == http.MethodPost:
		send([]any{map[string]any{"success": map[string]any{"username": "koroalex"}}})
	case r.Method == http.MethodGet && len(p) == 2 && p[1] != "config":
		send(map[string]any{"lights": b.lights(), "groups": struct{}{}, "config": b.config(), "scenes": struct{}{}, "schedules": struct{}{}, "sensors": struct{}{}, "rules": struct{}{}})
	case r.Method == http.MethodGet && p[len(p)-1] == "config":
		send(b.config())
	case len(p) == 3 && p[2] == "lights" && r.Method == http.MethodGet:
		send(b.lights())
	case len(p) >= 4 && p[2] == "lights":
		number, err := strconv.Atoi(p[3])
		n := b.index[number]
		if err != nil || n == 0 {
			send([]any{map[string]any{"error": map[string]any{"type": 3, "address": r.URL.Path, "description": "resource not available"}}})
			return
		}
		if len(p) == 4 && r.Method == http.MethodGet {
			send(b.light(n))
			return
		}
		if len(p) != 5 || p[4] != "state" || r.Method != http.MethodPut {
			http.Error(w, "not supported", http.StatusMethodNotAllowed)
			return
		}
		var want struct {
			On  *bool `json:"on"`
			Bri *int  `json:"bri"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&want) != nil || want.On == nil && want.Bri == nil {
			http.Error(w, "bad state", http.StatusBadRequest)
			return
		}
		off := b.set(n, want.On, want.Bri)
		if off || b.Allowed != nil && !b.Allowed() { // what a real lamp says when it cannot
			send([]any{map[string]any{"error": map[string]any{"type": 201, "address": r.URL.Path, "description": "parameter is not modifiable. Device is set to off."}}})
			return
		}
		var ok []any
		if want.On != nil {
			ok = append(ok, map[string]any{"success": map[string]any{fmt.Sprintf("/lights/%d/state/on", number): *want.On}})
		}
		if want.Bri != nil {
			ok = append(ok, map[string]any{"success": map[string]any{fmt.Sprintf("/lights/%d/state/bri", number): *want.Bri}})
		}
		send(ok)
	default:
		send(struct{}{})
	}
}

const description = `<?xml version="1.0" encoding="UTF-8" ?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion><URLBase>http://%s/</URLBase>
<device><deviceType>urn:schemas-upnp-org:device:Basic:1</deviceType><friendlyName>Koroalex (%s)</friendlyName><manufacturer>Royal Philips Electronics</manufacturer><manufacturerURL>http://www.philips.com</manufacturerURL><modelDescription>Philips hue Personal Wireless Lighting</modelDescription><modelName>Philips hue bridge 2015</modelName><modelNumber>BSB002</modelNumber><modelURL>http://www.meethue.com</modelURL><serialNumber>%s</serialNumber><UDN>uuid:%s</UDN></device></root>
`

func (b *Bridge) answers(ip string) (out []string) {
	for _, st := range [][2]string{{"upnp:rootdevice", "uuid:" + b.uuid() + "::upnp:rootdevice"}, {"uuid:" + b.uuid(), "uuid:" + b.uuid()}, {"urn:schemas-upnp-org:device:basic:1", "uuid:" + b.uuid()}} {
		out = append(out, fmt.Sprintf("HTTP/1.1 200 OK\r\nHOST: 239.255.255.250:1900\r\nEXT:\r\nCACHE-CONTROL: max-age=100\r\nLOCATION: http://%s:%d/description.xml\r\nSERVER: Linux/3.14.0 UPnP/1.0 IpBridge/1.24.0\r\nhue-bridgeid: %s\r\nST: %s\r\nUSN: %s\r\n\r\n", ip, b.Port, b.bridgeID(), st[0], st[1]))
	}
	return
}

func asksForUs(packet string) bool {
	p := strings.ToLower(packet)
	return strings.HasPrefix(p, "m-search") && strings.Contains(p, "ssdp:discover") &&
		(strings.Contains(p, "ssdp:all") || strings.Contains(p, "upnp:rootdevice") || strings.Contains(p, "device:basic:1"))
}

// home is the address and card this PC uses on the network.
func home() (string, *net.Interface) {
	c, err := net.Dial("udp4", "239.255.255.250:1900") // nothing is sent
	if err != nil {
		return "", nil
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).IP
	all, _ := net.Interfaces()
	for _, i := range all {
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
				return ip.String(), &i
			}
		}
	}
	return "", nil
}

// Discover answers Echos that look for bridges, and follows the PC from network to network.
func (b *Bridge) Discover(ctx context.Context) {
	for ctx.Err() == nil {
		ip, card := home()
		if card != nil {
			c, err := net.ListenMulticastUDP("udp4", card, &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
			if err == nil {
				log.Printf("echo: waiting on %s (%s)", ip, card.Name)
				b.listen(ctx, c, ip)
				c.Close()
				continue
			}
			log.Printf("echo: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Second):
		}
	}
}

func (b *Bridge) listen(ctx context.Context, c *net.UDPConn, ip string) {
	buf := make([]byte, 2048)
	for ctx.Err() == nil {
		c.SetReadDeadline(time.Now().Add(15 * time.Second))
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			if now, _ := home(); now != ip {
				return
			}
			if e, ok := err.(net.Error); !ok || !e.Timeout() {
				return
			}
			continue
		}
		if asksForUs(string(buf[:n])) && (from.IP.IsPrivate() || from.IP.IsLoopback()) {
			if from.IP.String() != ip {
				b.Journal.Note(func(c *Contact) { c.Searched = time.Now() })
			}
			for _, a := range b.answers(ip) {
				c.WriteToUDP([]byte(a), from)
			}
		}
	}
}
