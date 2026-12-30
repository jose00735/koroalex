package main

import (
	"fmt"
	"regexp"
	"strings"
)

// System is what orders act on; the tests pretend one.
type System interface {
	Open(name string) (string, error)  // an app or a site; its name
	Close(name string) (string, error) // "" is the window in front
	Volume(speaker string, to, by int) (string, int, error)
	Mute(speaker string, on bool) (string, error)
	HasSpeaker(name string) bool
	Media(action string) bool // other players: pause, play, next, previous. False if there is none
	Kodi(text string, open bool) (answer string, known bool)
	KodiPlaying() bool
	KodiUp() bool // or on its way
	Power(action string) error
}

// problem is a failure with a sentence to say.
type problem string

func (p problem) Error() string { return string(p) }

type Orders struct {
	Sys   System
	Power bool
	Alias map[string]string // your own names for programs; those for KoroKodi work in every order
}

func re(s string) *regexp.Regexp { return regexp.MustCompile("^(?:" + s + ")$") }

const num = `(\d+|cien|maximo|tope|la mitad|(?:treinta|cuarenta|cincuenta|sesenta|setenta|ochenta|noventa) y [a-z]+|[a-z]+)`

var (
	openRe   = re(`(?:abre|abrir|abra|abras|abreme|open|inicia|inicie|lanza|lance|ejecuta|ejecute|enciende|encienda|prende|prenda) (.+)`)
	closeRe  = re(`(?:cierra|cerrar|cierre|cierres|close|apaga|apague|termina) (.+)`)
	windowRe = re(`(?:esta |la )?ventana(?: actual)?|esto`)
	volTo    = re(`(?:(sube|suba|subas|subele|baja|baje|bajes|bajale|pon|ponga|pongas|ajusta|ajuste|cambia|deja) )?(?:el |al )?volumen(?: (?:del|de la|de|en el|en la|al|a la) (.+?))? (?:a|al|en|hasta)(?: el| la)? ` + num + `(?: por ciento)?`)
	volBy    = re(`(sube|suba|subas|subele|baja|baje|bajes|bajale)(?: un poco| mucho)?(?: (?:el|al) volumen)?(?: (?:del|de la|de|el|al|a la|la|en el) (.+?))?(?: (?:en |un )?(\d+)(?: por ciento)?)?`)
	setTo    = re(`(?:sube|suba|baja|baje|pon|ponga|ajusta|deja) (?:el |la )?(.+?) (?:a|al|en)(?: el)? ` + num + `(?: por ciento)?`)
	muteRe   = re(`(?:silencia|silencie|calla|mutea|pon en silencio)(?: (?:el |la |a )?(.+))?|silencio`)
	unmuteRe = re(`(?:quita|quite)(?:le)? (?:el )?silencio(?: (?:del|de la|al|a la) (.+))?`)
	musicRe  = re(`(?:pon|ponga|reproduce|reproduzca) (?:la |algo de |un poco de )?musica`)
	playRe   = regexp.MustCompile(`^(?:reproduce|reproducir|reproduzca|reproduzcas|reproduceme|pon|ponga|pongas|ponme|ponnos|quiero ver|queremos ver|recomiendame|recomiende|sorprendeme) .`)
	pauseRe  = re(`(?:pausa|pause|pon pausa|para|pare|deten|detenga|stop)(?: (?:la |el )?(?:musica|video|cancion|reproduccion))?`)
	resumeRe = re(`(?:sigue|siga|continua|continue|reanuda|play|dale play)(?: (?:con )?(?:la |el )?(?:musica|video|cancion))?`)
	nextRe   = re(`(?:pon |ponga |pasa a )?(?:la )?(?:siguiente|proxima)(?: cancion)?`)
	prevRe   = re(`(?:pon |ponga |vuelve a )?(?:la )?(?:cancion )?anterior(?: cancion)?`)
	powerRe  = re(`(bloquea|bloquee|apaga|apague|reinicia|reinicie|suspende|suspenda|duerme|enciende|encienda|prende|prenda)(?: (?:el |la |mi )?(computador|computadora|compu|pc|ordenador|equipo|pantalla|monitor|sesion))`)
	cancelRe = re(`(?:cancela|cancele|no)(?: (?:el )?(?:apagado|reinicio|apagues|reinicies)(?: (?:el )?(?:computador|compu|pc|equipo))?)?`)
	deskRe   = re(`(?:muestra|muestre|ve al|ensename) (?:el )?escritorio|minimiza todo`)
)

func said(err error) string {
	if p, ok := err.(problem); ok {
		return string(p)
	}
	return "No pude hacerlo"
}

func reply(ok string, err error) (string, bool) {
	if err != nil {
		return said(err), true
	}
	return ok, true
}

// Do carries out one spoken order. known is false if nobody understood it.
func (o Orders) Do(text string) (answer string, known bool) {
	for name, app := range o.Alias {
		if app != "korokodi" || strings.Contains(plain(name), "kodi") {
			continue
		}
		called := regexp.MustCompile(`(?i)(^| )` + regexp.QuoteMeta(name) + `($|[ ,.])`)
		if called.MatchString(text) { // and it is answered with the same name
			answer, known = o.do(called.ReplaceAllString(text, "${1}kodi$2"))
			return regexp.MustCompile(`(?i)\b(koro)?kodi\b`).ReplaceAllLiteralString(answer, strings.ToUpper(name[:1])+name[1:]), known
		}
	}
	return o.do(text)
}

func (o Orders) do(text string) (answer string, known bool) {
	t := plain(text)
	if t == "" {
		return "No te oí", false
	}
	t = natural(t)
	if m := powerRe.FindStringSubmatch(t); m != nil {
		return o.power(m[1], m[2])
	}
	if cancelRe.MatchString(t) {
		return reply("Cancelado", o.Sys.Power("cancel"))
	}
	if deskRe.MatchString(t) {
		return reply("Listo", o.Sys.Power("desktop"))
	}
	if m := volTo.FindStringSubmatch(t); m != nil {
		if n, ok := number(m[3]); ok {
			return o.volume(m[2], n, 0, text)
		}
	}
	if m := setTo.FindStringSubmatch(t); m != nil && o.Sys.HasSpeaker(m[1]) {
		if n, ok := number(m[2]); ok {
			return o.volume(m[1], n, 0, text)
		}
	}
	if m := volBy.FindStringSubmatch(t); m != nil && (m[2] == "" || m[2] == "kodi" || o.Sys.HasSpeaker(m[2])) {
		by := 10
		if n, ok := number(m[3]); ok {
			by = n
		}
		if m[1][0] == 'b' {
			by = -by
		}
		return o.volume(m[2], -1, by, text)
	}
	if m := unmuteRe.FindStringSubmatch(t); m != nil {
		name, err := o.Sys.Mute(m[1], false)
		return reply("Vuelve a sonar "+name, err)
	}
	if m := muteRe.FindStringSubmatch(t); m != nil {
		name, err := o.Sys.Mute(m[1], true)
		return reply(name+" en silencio", err)
	}
	if musicRe.MatchString(t) {
		if o.Sys.Media("play") {
			return "Listo", true
		}
		name, err := o.Sys.Open("musica")
		return reply("Abriendo "+name, err)
	}
	// "pausa" goes to the film if there is one, otherwise to any other player
	if !o.Sys.KodiPlaying() {
		for action, r := range map[string]*regexp.Regexp{"pause": pauseRe, "play": resumeRe, "next": nextRe, "previous": prevRe} {
			if r.MatchString(t) {
				if o.Sys.Media(action) {
					return "Listo", true
				}
				return "No hay nada reproduciéndose", true
			}
		}
	}
	if m := closeRe.FindStringSubmatch(t); m != nil {
		what := m[1]
		if windowRe.MatchString(what) {
			what = ""
		}
		name, err := o.Sys.Close(what)
		if err == nil || !o.Sys.KodiPlaying() {
			return reply("Cerrando "+name, err)
		}
	}
	if m := openRe.FindStringSubmatch(t); m != nil {
		name, err := o.Sys.Open(m[1])
		if err == nil {
			return "Abriendo " + name, true
		}
		if a, ok := o.Sys.Kodi(t, false); ok { // "abre las series"
			return a, true
		}
		return reply("", err)
	}
	if a, ok := o.Sys.Kodi(t, playRe.MatchString(t)); ok {
		return a, true
	}
	return "No entendí: " + text, false
}

func (o Orders) volume(speaker string, to, by int, text string) (string, bool) {
	if speaker == "kodi" {
		if a, ok := o.Sys.Kodi(strings.Replace(natural(plain(text)), " de kodi", "", 1), false); ok {
			return a, true
		}
		return "Kodi no está abierto", true
	}
	name, level, err := o.Sys.Volume(speaker, to, by)
	return reply(fmt.Sprintf("%s al %d por ciento", name, level), err)
}

func (o Orders) power(verb, what string) (string, bool) {
	screen := what == "pantalla" || what == "monitor"
	turnOn := strings.HasPrefix(verb, "encien") || strings.HasPrefix(verb, "prend")
	switch {
	case turnOn && screen:
		return reply("Pantalla encendida", o.Sys.Power("screen on"))
	case turnOn: // it hears this, so it is on: this can only mean "do not turn off"
		if o.Sys.Power("cancel") == nil {
			return "Cancelado, sigue encendido", true
		}
		return "Ya está encendido", true
	case strings.HasPrefix(verb, "bloque"):
		return reply("Bloqueado", o.Sys.Power("lock"))
	case screen && strings.HasPrefix(verb, "apag"):
		return reply("Pantalla apagada", o.Sys.Power("screen"))
	case screen || what == "sesion":
		return "Eso no lo sé hacer", true
	case !o.Power:
		return "Eso está desactivado en la configuración de Koroalex", true
	case strings.HasPrefix(verb, "apag"):
		return reply("Se apagará en 30 segundos", o.Sys.Power("off"))
	case strings.HasPrefix(verb, "reinici"):
		return reply("Se reiniciará en 30 segundos", o.Sys.Power("restart"))
	}
	return reply("A dormir", o.Sys.Power("sleep"))
}
