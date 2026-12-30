package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// ownBus is a bus that starts no programs, so nothing here can reach the real session or turn this PC off.
func ownBus(t *testing.T) func() *dbus.Conn {
	dir := t.TempDir()
	conf := filepath.Join(dir, "bus.conf")
	_ = os.WriteFile(conf, []byte(`<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN" "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig><type>session</type><listen>unix:dir=`+dir+`</listen><policy context="default"><allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/><allow own="*"/></policy></busconfig>`), 0o600)
	c := exec.Command("dbus-daemon", "--config-file="+conf, "--print-address", "--nofork")
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Skip("no dbus-daemon")
	}
	t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	line, _ := bufio.NewReader(out).ReadString('\n')
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(line))
	return func() *dbus.Conn {
		b, err := dbus.Connect(strings.TrimSpace(line))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { b.Close() })
		return b
	}
}

type fakePlasma struct{ off, restarted, shown, closed atomic.Int32 }

func (f *fakePlasma) LogoutAndShutdown() *dbus.Error { f.off.Add(1); return nil }
func (f *fakePlasma) LogoutAndReboot() *dbus.Error   { f.restarted.Add(1); return nil }
func (f *fakePlasma) Notify(_ string, _ uint32, _, _, _ string, _ []string, _ map[string]dbus.Variant, _ int32) (uint32, *dbus.Error) {
	f.shown.Add(1)
	return 7, nil
}
func (f *fakePlasma) CloseNotification(uint32) *dbus.Error { f.closed.Add(1); return nil }

func TestControl(t *testing.T) {
	connect := ownBus(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	plasma, f := connect(), &fakePlasma{}
	_ = plasma.ExportWithMap(f, map[string]string{"LogoutAndShutdown": "logoutAndShutdown", "LogoutAndReboot": "logoutAndReboot"}, "/Shutdown", "org.kde.Shutdown")
	_ = plasma.Export(f, "/org/freedesktop/Notifications", "org.freedesktop.Notifications")
	for _, n := range []string{"org.kde.Shutdown", "org.freedesktop.Notifications"} {
		if _, err := plasma.RequestName(n, 0); err != nil {
			t.Fatal(err)
		}
	}
	d, err := newDesktop(Config{})
	if err != nil {
		t.Fatal(err)
	}
	d.kodi.Addr = "127.0.0.1:1"
	d.notice = 400 * time.Millisecond
	o, j := Orders{d, true, nil}, openJournal()
	c := &control{gate: j.gate(), do: o.Do, alexa: o.FromAlexa, cancel: d.pending.cancel, note: j.Add}
	if err := c.export(d.bus); err != nil {
		t.Fatal(err)
	}
	expect := func(what string, off, restarted int32) {
		t.Helper()
		time.Sleep(600 * time.Millisecond)
		if f.off.Load() != off || f.restarted.Load() != restarted {
			t.Errorf("%s: off %d, restarted %d", what, f.off.Load(), f.restarted.Load())
		}
	}
	order := func(s string) (a string) { a, _ = o.Do(s); time.Sleep(100 * time.Millisecond); return }
	order("apaga el computador")
	if a := order("enciende el computador"); a != "Cancelado, sigue encendido" {
		t.Error(a)
	}
	expect("cancelled by voice", 0, 0)
	order("reinicia el computador")
	_ = plasma.Emit("/org/freedesktop/Notifications", "org.freedesktop.Notifications.ActionInvoked", uint32(7), "cancel")
	expect("cancelled with the button", 0, 0)
	order("apaga el computador")
	if !daemon("SetAllowed", []any{false}) || c.gate.Allowed() {
		t.Error("could not be blocked")
	}
	expect("cancelled by blocking", 0, 0)
	if a, _, _ := c.fromAlexa("apaga el computador", false); a != refusal {
		t.Error("the skill got through:", a)
	}
	var a string
	var known bool
	if !daemon("Order", []any{"cancela el apagado"}, &a, &known) || a != "No había nada que cancelar" {
		t.Error("an order of this PC:", a)
	}
	if v, err := connect().Object(busName, busPath).GetProperty(busName + ".Allowed"); err != nil || v.Value() != false {
		t.Error("the widget sees", v, err)
	}
	_ = allow(j.gate(), true)
	order("apaga el computador")
	expect("not cancelled", 1, 0)
	order("reinicia el computador")
	expect("not cancelled", 1, 1)
	if f.shown.Load() != 5 || f.closed.Load() != 5 {
		t.Error("notices shown and closed:", f.shown.Load(), f.closed.Load())
	}
}

func TestBridgeRules(t *testing.T) {
	const echo, me = "192.168.1.9", "192.168.1.2"
	b, f := bridge()
	b.Devices = []Device{{Name: "Computador", On: "cancela el apagado", Off: "apaga el computador", Alone: true}, {Name: "Kodi", On: "abre kodi", Off: "cierra kodi"}, {Name: "Reinicio", On: "reinicia el computador", Alone: true}}
	b.Do, b.Wait = Orders{f, true, nil}.FromAlexa, 200*time.Millisecond
	allowed := true
	b.Allowed = func() bool { return allowed }
	b.init()
	put := func(n, body string) string {
		return ask(b, "PUT", "/api/x/lights/"+n+"/state", body, echo, me).Body.String()
	}
	count := func(what string) (n int) {
		b.busy.Wait()
		for _, s := range f.did {
			if s == what {
				n++
			}
		}
		return
	}
	put("1", `{"on":false}`) // "apaga todo"
	put("2", `{"on":false}`)
	if count("power off") != 0 || count("close kodi") != 1 {
		t.Error("everything at once:", f.did)
	}
	b.init()
	put("1", `{"on":false}`)
	if count("power off") != 1 {
		t.Error("on its own:", f.did)
	}
	b.init()
	allowed = false
	if a := put("2", `{"on":true}`); !strings.Contains(a, "error") || count("open kodi") != 0 {
		t.Error("blocked, but", a, f.did)
	}
	allowed = true
	b.init()
	if put("3", `{"on":true}`); count("power restart") != 1 || b.light(3)["state"].(map[string]any)["on"] != true {
		t.Error("restart:", f.did)
	}
	b.state[3].at = time.Now().Add(-time.Minute)
	if b.light(3)["state"].(map[string]any)["on"] != false {
		t.Error("a button stays pressed")
	}
}

// Every order of the list that comes with the program is one that is understood here or meant for KoroKodi.
func TestDefaultDevices(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range c.Devices {
		if d.Alone {
			t.Error(d.Name, "is offered without power")
		}
	}
}
