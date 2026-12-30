package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNatural(t *testing.T) {
	for want, said := range map[string][]string{
		"reproduce matrix": {"reproduce matrix", "quiero ver matrix", "me puedes reproducir matrix por favor", "oye quiero ver esa película que se llama matrix",
			"podrías reproducir la peli de matrix en netflix", "dale play a matrix", "tengo ganas de ver matrix", "vamos a ver matrix", "necesito que me reproduzcas matrix", "me provoca ver matrix", "quiero que reproduzca matrix porfa", "veamos matrix", "me gustaría ver matrix ahora"},
		"reproduce la pelicula matrix": {"quisiera ver la película matrix"},
		"pon matrix":                   {"pon matrix", "ponme matrix", "póngame matrix", "colócame la película de matrix", "me pones matrix", "quiero poner matrix", "hágame el favor y me pone matrix", "puedes poner matrix"},
		"reproduce breaking bad":       {"sigue con breaking bad", "quiero ver breaking bad donde me quedé", "continúa breaking bad", "quiero seguir viendo breaking bad"},
		"pausa":                        {"pausa", "pausa la película", "ponla en pausa", "pon pausa", "espera un momento", "páusala", "para un momentico", "pausa eso", "un momento", "ya vengo", "dale pausa", "me regalas una pausa", "pausa un segundo que me están llamando", "puedes pausar la peli por favor"},
		"sigue":                        {"sigue", "continúa", "dale play", "dale", "sigue con la película", "quita la pausa", "sigamos viendo", "reanuda la serie", "ya volvimos", "hágale con la película", "listo sigamos con la película", "siga donde íbamos", "que siga la película"},
		"para la pelicula":             {"quita la película", "para la película", "ya no quiero ver más", "deja de reproducir", "quita eso", "quita esa película tan aburrida", "detén la serie"},
		"siguiente capitulo":           {"siguiente capítulo", "pon el siguiente capítulo", "el que sigue", "pasa al próximo episodio", "otro capítulo", "ponme el próximo capítulo", "pon otro capítulo"},
		"capitulo anterior":            {"capítulo anterior", "pon el capítulo anterior", "vuelve al capítulo anterior", "devuélvete un capítulo"},
		"adelanta 30 segundos":         {"adelanta", "adelanta un poquito", "adelanta la película", "adelántala tantico"},
		"adelanta 5 minutos":           {"adelanta 5 minutos", "adelántale 5 minutos", "avanza 5 minutos"},
		"adelanta 90 segundos":         {"salta la intro", "sáltate la introducción", "quita el opening"},
		"retrocede 30 segundos":        {"devuélvela un poco", "devuelve la película", "échala para atrás un poquito", "retrocede", "regresa un poco", "échela pa atrás"},
		"retrocede 15 segundos":        {"qué dijo", "no entendí", "repite eso", "no alcancé a escuchar"},
		"ve al minuto 0":               {"ponla desde el principio", "empieza de nuevo", "pon la desde el inicio", "haz que inicie desde el minuto cero", "haz que inicio desde el minuto cero", "que empiece desde cero", "vuelve a empezar", "ponla desde el minuto cero", "empiézala de cero", "pon la película desde el comienzo"},
		"pon los subtitulos":           {"pon subtítulos", "activa los subtítulos", "ponle subtítulos", "quiero subtítulos"},
		"quita los subtitulos":         {"quita los subtítulos", "sin subtítulos", "no quiero subtítulos", "desactiva los subtítulos"},
		"sube el volumen":              {"más duro", "póngalo más durito", "súbele", "no se oye", "está muy bajito", "ponle más volumen", "súbele un poquito"},
		"baja el volumen":              {"más pasito", "bájele un tris al volumen", "bájale", "está muy duro", "suena muy fuerte", "bájale tantico"},
		"silencio":                     {"silencio", "ponlo en silencio", "quítale el sonido", "ponlo en mudo"},
		"cuanto falta":                 {"cuánto falta", "cuánto le falta para que se acabe", "a qué hora termina", "falta mucho"},
		"que estamos viendo":           {"qué estamos viendo", "cómo se llama esta película", "qué película es esta"},
		"pon una pelicula":             {"sorpréndeme", "pon algo", "qué me recomiendas", "recomiéndame una película", "no sé qué ver", "pon cualquier cosa", "quiero ver algo bueno", "sorpréndeme con una película", "recomiéndame algo", "pon otra película", "cámbiame la película"},
		"reproduce algo de comedia":    {"quiero ver algo para reírme", "quiero ver una película de risa", "queremos ver algo divertido"},
		"pon algo de terror":           {"pon algo de miedo", "ponme una película de terror", "pon una peli de sustos"},
		"pon algo de ninos":            {"pon algo para los niños", "ponga una película para niños"},
		"abre kodi":                    {"abre kodi", "entra a kodi", "me abres kodi por favor", "puedes abrir kodi", "quiero que abras kodi"},
		"enciende kodi":                {"préndeme kodi", "enciende kodi"},
		"cierra kodi":                  {"cierra kodi", "sal de kodi", "quita kodi", "quiero cerrar kodi", "cierra", "ciérrate", "que se cierre", "apágate", "que se apague", "cierra mi kodi", "ciérralo", "quiero salir", "que cierre kodi", "cierra kodi que ya me voy a dormir"},
		"apaga el computador":          {"apaga el computador", "me apagas el computador por favor", "quiero que apagues el computador", "apaga el computador que ya terminé"},
		"bloquea el computador":        {"bloquea el computador", "me puedes bloquear el computador", "ponle clave al computador"},
		"suspende el computador":       {"suspende el computador", "manda a dormir el computador", "pon a dormir el computador", "duerme el computador"},
		"muestra el escritorio":        {"muestra el escritorio", "minimiza todo", "esconde las ventanas", "muéstrame el escritorio"},
		"cancela":                      {"no", "cancela", "no lo apagues", "cancela el apagado", "mejor no", "no apagues el computador"},
		"pon algo de guerra":           {"estoy buscando una peli de guerra"},
		"pon shrek":                    {"prende kodi y pon shrek", "oye ponme por favor la película de shrek"},
		"reproduce el gigante de hierro desde el principio": {"reproduce el gigante de hierro desde el principio", "quiero ver el gigante de hierro desde el principio"},
		"pon titanic":                           {"será que me puedes poner titanic"},
		"reproduce algo de terror":              {"queremos ver una de miedo"},
		"adelanta dos minutos":                  {"adelántela dos minutos", "adelántala dos minutos", "corre la película dos minutos", "adelanta como dos minutos"},
		"retrocede diez segundos":               {"devuélvase diez segundos"},
		"ve al minuto cuarenta":                 {"adelántele hasta el minuto cuarenta", "vete al minuto cuarenta", "ponla en el minuto cuarenta"},
		"pon el volumen a treinta":              {"ponle el volumen a treinta", "ponlo en treinta", "déjalo en treinta"},
		"baja el volumen al televisor a veinte": {"bájele el volumen al televisor a veinte"},
		"pon subtitulos en espanol":             {"póngale subtítulos en español"},
		"busca matrix":                          {"tienes matrix", "búscame matrix"},
		"pon musica":                            {"quiero escuchar música", "ponme música"},
		// titles and settings that must stay as they are
		"pon el volumen a 20":                            {"pon el volumen a 20"},
		"pon bafle al 35 por ciento":                     {"pon bafle al 35 por ciento", "ponme bafle al 35 por ciento"},
		"reproduce el rey leon":                          {"reproduce el rey león", "quiero ver el rey león"},
		"pon la momia":                                   {"pon la momia", "ponme la momia"},
		"reproduce volver al futuro":                     {"quiero ver volver al futuro"},
		"reproduce la guerra de las galaxias":            {"quiero ver la guerra de las galaxias"},
		"pon una pelicula de will smith":                 {"pon una película de will smith"},
		"reproduce chernobyl temporada uno episodio dos": {"quiero ver chernobyl temporada uno episodio dos"},
	} {
		for _, s := range said {
			if got := natural(plain(s)); got != want {
				t.Errorf("%q: %q, want %q", s, got, want)
			}
		}
	}
}

// A conversation with the skill while KoroKodi is closed.
func TestConversation(t *testing.T) {
	f := &fake{closed: true}
	s := &Skill{Do: Orders{f, false, map[string]string{"netflix": "korokodi"}}.FromAlexa, Film: "Netflix", On: f.KodiUp}
	ask := func(kind, intent, slot, pending string) (string, string) {
		var q skillRequest
		raw := `{"request":{"type":"` + kind + `","intent":{"name":"` + intent + `","slots":{"orden":{"value":"` + slot + `"},"frase":{"value":"` + slot + `"}}}},"session":{"attributes":{"pending":"` + pending + `"}}}`
		if err := json.Unmarshal([]byte(raw), &q); err != nil {
			t.Fatal(err)
		}
		return s.answer(q)
	}
	const question = "Netflix está apagado. ¿Lo enciendo?"
	for _, c := range [][3]string{{"Reproduce", "matrix", "reproduce matrix"}, {"Libre", "matrix", "reproduce matrix"}, {"Libre", "ponme matrix", "ponme matrix"}, {"Pausa", "", "pausa"}, {"Sorpresa", "", "pon una película"}} {
		f.did = nil
		text, pending := ask("IntentRequest", c[0], c[1], "")
		if text != question || pending != c[2] {
			t.Errorf("%v: %q, %q", c, text, pending)
		}
		for _, d := range f.did {
			if strings.HasPrefix(d, "kodi") || strings.HasPrefix(d, "open") {
				t.Error("something happened before the yes:", f.did)
			}
		}
	}
	if text, _ := ask("IntentRequest", "AMAZON.YesIntent", "", "reproduce matrix"); text != "ok" || f.did[len(f.did)-1] != "kodi reproduce matrix true" {
		t.Error("yes:", text, f.did)
	}
	n := len(f.did)
	if text, pending := ask("IntentRequest", "AMAZON.NoIntent", "", "reproduce matrix"); text != "Bueno" || pending != "" || len(f.did) != n {
		t.Error("no:", text, f.did)
	}
	if text, pending := ask("LaunchRequest", "", "", ""); text != question || pending != "abre kodi" {
		t.Error("launch:", text, pending)
	}
	if text, _ := ask("IntentRequest", "AMAZON.YesIntent", "", "abre kodi"); text != "Abriendo Netflix. ¿Qué quieres ver?" {
		t.Error("yes to opening:", text)
	}
	if text, _ := ask("IntentRequest", "Apaga", "el computador", ""); strings.Contains(text, "Netflix") {
		t.Error("the PC does not need Netflix:", text)
	}
	f.closed = false
	if text, _ := ask("IntentRequest", "Reproduce", "matrix", ""); text != "ok" {
		t.Error("open:", text)
	}
}

func TestModel(t *testing.T) {
	seen := map[string]string{}
	total := 0
	for _, i := range model("mi netflix")["interactionModel"].(map[string]any)["languageModel"].(map[string]any)["intents"].([]any) {
		in := i.(map[string]any)
		for _, s := range in["samples"].([]string) {
			total++
			if other := seen[s]; other != "" {
				t.Errorf("%q is both %s and %s", s, other, in["name"])
			}
			seen[s] = in["name"].(string)
			if strings.ContainsAny(s, "?¿,") {
				t.Errorf("Amazon refuses %q", s)
			}
		}
	}
	t.Log(total, "sentences")
	// what a fixed intent stands for must be what its own sentences mean
	for _, f := range fixed {
		want := natural(plain(f.order))
		for _, s := range strings.Split(f.forms, ",") {
			if got := natural(plain(s)); got != want {
				t.Errorf("%s: %q means %q, not %q", f.intent, s, got, want)
			}
		}
	}
}

func TestClosedAtHome(t *testing.T) {
	const echo, me = "192.168.1.9", "192.168.1.2"
	b, f := bridge()
	b.Devices = []Device{{Name: "Sorpresa", On: "pon una película"}, {Name: "Kodi", On: "abre kodi", Off: "cierra kodi"}}
	b.Film = f.KodiUp
	b.init()
	f.closed = true
	if w := ask(b, "PUT", "/api/x/lights/1/state", `{"on":true}`, echo, me); !strings.Contains(w.Body.String(), "error") || len(f.did) != 0 {
		t.Error("closed:", w.Body, f.did)
	}
	if w := ask(b, "PUT", "/api/x/lights/2/state", `{"on":true}`, echo, me); strings.Contains(w.Body.String(), "error") {
		t.Error("it could not even be opened:", w.Body)
	}
	b.busy.Wait()
	if f.did[len(f.did)-1] != "open kodi" {
		t.Error(f.did)
	}
}

// The whole way, not only the reading of the sentence.
func TestSpoken(t *testing.T) {
	for said, want := range map[string]string{
		"qué película es esta": "kodi que estamos viendo false", "qué me recomiendas": "kodi pon una pelicula true", "que me pongas matrix por favor": "kodi pon matrix true",
		"más duro": "volume  -1 10", "bájele un tris al volumen": "volume  -1 -10", "ponlo en treinta": "volume  30 0", "bájele el volumen al parlante a veinte": "volume parlante 20 0",
		"me puedes bloquear el pc": "power lock", "manda a dormir el computador": "power sleep", "apágame la pantalla del computador": "power screen", "sal de kodi": "close kodi", "quiero escuchar música": "open musica",
	} {
		f := &fake{playing: true}
		Orders{f, true, nil}.Do(said)
		if len(f.did) == 0 || f.did[len(f.did)-1] != want {
			t.Errorf("%s: %q, want %q", said, f.did, want)
		}
	}
}

// A half-seen film goes on where it was, and Alexa offers the beginning.
func TestHalfSeen(t *testing.T) {
	did := []string{}
	s := &Skill{Film: "Netflix", On: func() bool { return true }, Do: func(order string, _ bool) (string, bool, bool) {
		did = append(did, order)
		if strings.HasPrefix(order, "reproduce") {
			return "Sigo con El gigante de hierro", true, false
		}
		return "Listo", true, false
	}}
	var q skillRequest
	q.Request.Type, q.Request.Intent.Name = "IntentRequest", "Reproduce"
	json.Unmarshal([]byte(`{"request":{"type":"IntentRequest","intent":{"name":"Reproduce","slots":{"orden":{"value":"el gigante de hierro"}}}}}`), &q)
	text, pending := s.answer(q)
	if text != "Sigo con El gigante de hierro. ¿La pongo desde el principio?" || natural(plain(pending)) != "ve al minuto 0" {
		t.Fatal(text, pending)
	}
	q.Session.Attributes.Pending, q.Request.Intent.Name = pending, "AMAZON.YesIntent"
	if text, _ = s.answer(q); text != "Listo" || did[len(did)-1] != restart {
		t.Error(text, did)
	}
}
