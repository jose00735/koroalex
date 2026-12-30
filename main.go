// Koroalex lets Alexa open, close and control things on this PC.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

var version = "dev"

const usage = `koroalex servir           espera las órdenes de Alexa (lo hace el servicio)
koroalex ventana          abre la ventana: historial y conexión con Alexa
koroalex di "ORDEN"       prueba una orden, por ejemplo: koroalex di "abre kodi"
koroalex permite          deja que Alexa dé órdenes
koroalex bloquea          no deja que Alexa dé órdenes
koroalex modelo           escribe el modelo de la skill privada (docs/skill.md)
koroalex skill ID         guarda el id de la skill privada; después hay que reiniciar
koroalex version
`

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(2)
	}
	switch os.Args[1] { // these also work when the settings have a mistake
	case "ventana":
		window := os.Getenv("KOROALEX_WINDOW")
		if window == "" {
			window = "/usr/lib/koroalex/window"
		}
		log.Fatal(syscall.Exec(window, []string{window}, os.Environ()))
	case "config":
		fmt.Println(configFile())
		return
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	j := openJournal()
	switch os.Args[1] {
	case "servir":
		err = serve(cfg, j)
	case "permite", "bloquea":
		err = allow(j.gate(), os.Args[1] == "permite")
	case "di":
		text := strings.TrimPrefix(strings.Join(os.Args[2:], " "), "-- ")
		var a string
		var known bool
		if daemon("Order", []any{text}, &a, &known) {
			fmt.Println(a)
			if !known {
				os.Exit(1)
			}
			return
		}
		var d *Desktop
		if d, err = newDesktop(cfg); err == nil {
			d.Later = func(said, answer string, known bool) { j.Add("pc", said, answer, known) }
			a, known = Orders{d, cfg.Power, cfg.Apps}.Do(text)
			j.Add("pc", text, a, known)
			fmt.Println(a)
			for end := time.Now().Add(2 * notice); time.Now().Before(end) && d.pending.running(); {
				time.Sleep(time.Second)
			}
			if strings.HasSuffix(a, "ya la pongo") { // the rest happens while Kodi starts
				for end := time.Now().Add(90 * time.Second); time.Now().Before(end) && !d.KodiPlaying(); {
					time.Sleep(time.Second)
				}
			}
			if !known {
				os.Exit(1)
			}
		}
	case "modelo":
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		err = e.Encode(model(cfg.Skill.Name))
	case "skill", "paso": // the window's guide
		if len(os.Args) != 3 {
			log.Fatal("Falta el id o el paso")
		}
		if os.Args[1] == "skill" {
			err = saveSkill(os.Args[2])
		} else {
			err = j.mark(os.Args[2])
		}
	case "estado": // for the window
		err = json.NewEncoder(os.Stdout).Encode(status(cfg, j))
	case "olvida":
		if err = os.Remove(j.file("history.jsonl")); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	case "version":
		fmt.Println(version)
	default:
		fmt.Print(usage)
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func serve(cfg Config, j *Journal) error {
	d, err := newDesktop(cfg)
	if err != nil {
		return err
	}
	d.Later = func(said, answer string, known bool) { j.Add("kodi", said, answer, known) }
	o := Orders{d, cfg.Power, cfg.Apps}
	c := &control{gate: j.gate(), do: o.Do, alexa: o.FromAlexa, cancel: d.pending.cancel, note: j.Add}
	if err := c.export(d.bus); err != nil {
		return err
	}
	j.Told = func(said, answer string) { c.props.SetMust(busName, "Last", said+"\n"+answer) }
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 2)
	listen := func(addr string, h http.Handler) error {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		s := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 1 << 14}
		go func() { failed <- s.Serve(l) }()
		return nil
	}
	if cfg.Echo.Port > 0 {
		b := &Bridge{Devices: cfg.Devices, Allow: cfg.Echo.Allow, Port: cfg.Echo.Port, Do: o.FromAlexa, Film: d.KodiUp, Speaker: d, Journal: j, Allowed: c.gate.Allowed, Wait: 2 * time.Second}
		j.Note(func(c *Contact) { c.Serving = listID(cfg.Devices) })
		b.init()
		if err := listen(fmt.Sprintf(":%d", cfg.Echo.Port), b); err != nil {
			return err
		}
		go b.Discover(ctx)
	}
	if cfg.Skill.ID != "" {
		if err := listen(fmt.Sprintf("127.0.0.1:%d", cfg.Skill.Port), &Skill{ID: cfg.Skill.ID, Do: c.fromAlexa, Film: o.Film(), On: d.KodiUp, Get: fetch, Now: time.Now, Journal: j}); err != nil {
			return err
		}
		log.Printf("skill: waiting on 127.0.0.1:%d/alexa", cfg.Skill.Port)
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}
