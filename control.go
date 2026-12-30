package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	busName = "org.koroalex.Daemon"
	busPath = dbus.ObjectPath("/org/koroalex/Daemon")
	refusal = "Bloqueado: las órdenes de Alexa no están permitidas"
)

// Gate is the switch of the widget: whether Alexa may give orders. It is a file, so it outlives a restart.
type Gate struct{ File string }

func (g Gate) Allowed() bool { _, err := os.Stat(g.File); return errors.Is(err, fs.ErrNotExist) }

func (g Gate) Set(allowed bool) error {
	if !allowed {
		return os.WriteFile(g.File, nil, 0o600)
	}
	if err := os.Remove(g.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// control is what the widget and the other commands of this program use over the session bus.
type control struct {
	mu     sync.Mutex
	gate   Gate
	props  *prop.Properties
	do     func(string) (string, bool)
	alexa  func(text string, open bool) (answer string, known, off bool)
	cancel func() bool
	note   func(from, said, answer string, known bool)
}

func (c *control) SetAllowed(allowed bool) *dbus.Error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.gate.Set(allowed); err != nil {
		return dbus.MakeFailedError(err)
	}
	if !allowed { // blocking also stops a shutdown on its way
		c.cancel()
	}
	c.props.SetMust(busName, "Allowed", allowed)
	log.Printf("orders from Alexa allowed: %v", allowed)
	return nil
}

// fromAlexa is for orders that arrive through the skill.
func (c *control) fromAlexa(text string, open bool) (string, bool, bool) {
	if !c.gate.Allowed() {
		return refusal, true, false
	}
	return c.alexa(text, open)
}

// Order is an order of this PC, which is always allowed.
func (c *control) Order(text string) (string, bool, *dbus.Error) {
	a, known := c.do(text)
	c.note("pc", text, a, known)
	return a, known, nil
}

func (c *control) export(bus *dbus.Conn) error {
	var err error
	c.props, err = prop.Export(bus, busPath, prop.Map{busName: {
		"Allowed": {Value: c.gate.Allowed(), Emit: prop.EmitTrue},
		"Last":    {Value: "", Emit: prop.EmitTrue},
	}})
	if err != nil {
		return err
	}
	if err := bus.Export(c, busPath, busName); err != nil {
		return err
	}
	node := &introspect.Node{Name: string(busPath), Interfaces: []introspect.Interface{introspect.IntrospectData, prop.IntrospectData,
		{Name: busName, Methods: introspect.Methods(c), Properties: c.props.Introspection(busName)}}}
	if err := bus.Export(introspect.NewIntrospectable(node), busPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}
	r, err := bus.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err == nil && r != dbus.RequestNameReplyPrimaryOwner {
		err = errors.New("koroalex is already running")
	}
	return err
}

// daemon calls the running service; false if there is none.
func daemon(method string, args []any, out ...any) bool {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer bus.Close()
	call := bus.Object(busName, busPath).Call(busName+"."+method, dbus.FlagNoAutoStart, args...)
	return call.Err == nil && call.Store(out...) == nil
}

func allow(g Gate, allowed bool) error {
	if daemon("SetAllowed", []any{allowed}) {
		return nil
	}
	return g.Set(allowed)
}

// ---- a shutdown gives half a minute to change one's mind

const notice = 30 * time.Second

type countdown struct {
	mu   sync.Mutex
	stop chan struct{}
}

// begin runs f after a while unless it is cancelled. A new one takes the place of the last.
func (c *countdown) begin(wait time.Duration, f func()) (cancelled <-chan struct{}) {
	c.cancel()
	stop := make(chan struct{})
	c.mu.Lock()
	c.stop = stop
	c.mu.Unlock()
	go func() {
		select {
		case <-stop:
		case <-time.After(wait):
			if c.cancelIf(stop) {
				f()
			}
		}
	}()
	return stop
}

// cancelIf ends the wait if it is still the current one.
func (c *countdown) cancelIf(stop chan struct{}) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stop != stop || stop == nil {
		return false
	}
	close(stop)
	c.stop = nil
	return true
}

func (c *countdown) running() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.stop != nil }

func (c *countdown) cancel() bool {
	c.mu.Lock()
	stop := c.stop
	c.mu.Unlock()
	return c.cancelIf(stop)
}

// announce shows the notice with its button; it goes away with the countdown.
func (d *Desktop) announce(title string, stop <-chan struct{}) {
	n := d.bus.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	signals := make(chan *dbus.Signal, 16)
	d.bus.Signal(signals)
	match := []dbus.MatchOption{dbus.WithMatchInterface("org.freedesktop.Notifications"), dbus.WithMatchMember("ActionInvoked")}
	_ = d.bus.AddMatchSignal(match...)
	defer func() { _ = d.bus.RemoveMatchSignal(match...); d.bus.RemoveSignal(signals) }()
	var id uint32
	if n.Call("org.freedesktop.Notifications.Notify", 0, "Koroalex", uint32(0), "koroalex", title, "Guarda lo que tengas abierto. Lo pidió Alexa.",
		[]string{"cancel", "Cancelar"}, map[string]dbus.Variant{"urgency": dbus.MakeVariant(byte(2)), "desktop-entry": dbus.MakeVariant("koroalex")}, int32(0)).Store(&id) != nil {
		return
	}
	defer n.Call("org.freedesktop.Notifications.CloseNotification", 0, id)
	for {
		select {
		case <-stop:
			return
		case s := <-signals:
			if s != nil && s.Name == "org.freedesktop.Notifications.ActionInvoked" && len(s.Body) == 2 && s.Body[0] == id {
				d.pending.cancel()
				return
			}
		}
	}
}

// OpenWindow is for the widget.
func (c *control) OpenWindow() *dbus.Error {
	self, err := os.Executable()
	if err == nil {
		err = start(self, "ventana")
	}
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}
