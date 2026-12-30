package main

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Skill is the other side of a private Alexa skill. It is reachable from the internet, so it
// only listens to requests Amazon signed, made just now, for this very skill.
type Skill struct {
	ID    string
	Do    func(order string, open bool) (answer string, known, off bool)
	Film  string                       // what the user calls KoroKodi
	On    func() bool                  // whether it is open
	Roots *x509.CertPool               // nil: the system's
	Get   func(string) ([]byte, error) // fetches Amazon's certificate
	Now   func() time.Time

	Journal *Journal

	mu    sync.Mutex
	certs map[string]*x509.Certificate
}

// Verbs: one intent for each, because Alexa does not say which words came before the free part.
// The forms are commands, "que ..." and infinitives; natural.go understands what follows them.
var verbs = []struct{ intent, order, say, that, to string }{
	{"Reproduce", "reproduce", "reproduce,reprodúceme,dale play a,sigue con,veamos", "reproduzca,reproduzcas,siga con", "reproducir,ver,seguir viendo,mirar"},
	{"Pon", "pon", "pon,ponme,ponnos,ponle,me pones,coloca,échame", "ponga,pongas,coloque", "poner,colocar"},
	{"Abre", "abre", "abre,ábreme,inicia,prende,enciende,entra a", "abra,abras,inicie,prenda,encienda,entre a", "abrir,prender,encender,entrar a"},
	{"Cierra", "cierra", "cierra,ciérrame,sal de", "cierre,cierres,salga de", "cerrar,salir de"},
	{"Sube", "sube", "sube,súbele", "suba,subas,le suba", "subir,subirle"},
	{"Baja", "baja", "baja,bájale", "baje,bajes,le baje", "bajar,bajarle"},
	{"Busca", "busca", "busca,búscame,encuentra", "busque,busques", "buscar"},
	{"Quita", "quita", "quita,quítale,quítame,sácale", "quite,quites,le quite", "quitar,quitarle"},
	{"Adelanta", "adelanta", "adelanta,adelántala,adelántale,avanza,salta", "adelante,adelantes,la adelante,avance,salte", "adelantar,adelantarla,avanzar,saltar"},
	{"Retrocede", "retrocede", "retrocede,devuelve,devuélvela,regresa,atrasa", "retroceda,devuelva,la devuelva,regrese,atrase", "retroceder,devolver,devolverla,regresar"},
	{"Silencia", "silencia", "silencia", "silencie", "silenciar"},
	{"Bloquea", "bloquea", "bloquea", "bloquee,bloquees", "bloquear"},
	{"Apaga", "apaga", "apaga,apágame", "apague,apagues", "apagar"},
	{"Vuelve", "ve", "ve al,vuelve al", "vaya al,vuelva al", "ir al,volver al"},
	{"Recomienda", "recomiendame", "recomiéndame,recomiéndanos,sugiéreme", "me recomiende,nos recomiende", "recomendarme"},
}

var fixed = []struct{ intent, order, forms string }{
	{"Pausa", "pausa", "pausa,pause,páusala,ponla en pausa,la ponga en pausa,ponga pausa,pon pausa,pausa la película,pause la película,pausa la serie,espera un momento,espere un momento,ya vengo,ya vuelvo"},
	{"Sigue", "sigue", "sigue,siga,continúa,continúe,sigue con la película,siga con la película,siga la película,quita la pausa,quite la pausa,dale play,le dé play,sigamos viendo,ya volví,ya volvimos,reanuda,reanude"},
	{"Detener", "para la película", "detén la película,detenga la película,para la película,pare la película,quita la película,quite la película,ya no quiero ver más,deja de reproducir,quita eso,quite eso"},
	{"Siguiente", "siguiente capítulo", "siguiente capítulo,siguiente episodio,el siguiente,el que sigue,próximo capítulo,otro capítulo,pon el siguiente capítulo,ponga el siguiente capítulo,pon otro capítulo,ponga otro capítulo,pasa al siguiente,pase al siguiente"},
	{"Anterior", "capítulo anterior", "capítulo anterior,episodio anterior,el anterior,pon el capítulo anterior,ponga el capítulo anterior,vuelve al capítulo anterior,vuelva al capítulo anterior"},
	{"Intro", "salta la intro", "salta la intro,salte la intro,sáltate la intro,quita la intro,quite la intro,salta la introducción,salta el opening"},
	{"Repite", "repite eso", "qué dijo,qué dijeron,no entendí,no oí,repite eso,repita eso"},
	{"Comienzo", "ponla desde el principio", "desde el principio,ponla desde el principio,la ponga desde el principio,desde el inicio,ponla desde el inicio,la ponga desde el inicio,desde el comienzo,ponla desde el comienzo,la ponga desde el comienzo,desde cero,ponla desde cero,la ponga desde cero,ponla desde el minuto cero,la ponga desde el minuto cero,empieza de nuevo,empiece de nuevo,vuelve a empezar,vuelva a empezar,reinicia la película,reinicie la película"},
	{"Cerrar", "cierra kodi", "se cierre,se apague,cierre,apague,ciérrate,apágate,cierra,apaga,cierre todo,cierra todo,cierre la aplicación,cierra la aplicación,quiero salir,ya terminé,ya terminamos"},
	{"MasDuro", "sube el volumen", "más duro,más alto,súbele,no se oye,no se escucha,está muy bajito,está muy pasito,más volumen"},
	{"MasPasito", "baja el volumen", "más pasito,más bajito,bájale,está muy duro,está muy fuerte,está muy alto,menos volumen"},
	{"SinSubtitulos", "quita los subtítulos", "sin subtítulos,no quiero subtítulos"},
	{"ConSubtitulos", "pon los subtítulos", "con subtítulos,quiero subtítulos,activa los subtítulos,active los subtítulos"},
	{"Falta", "cuánto falta", "cuánto falta,cuánto le falta,cuánto le falta a la película,cuánto queda,a qué hora termina,falta mucho"},
	{"Viendo", "qué estamos viendo", "qué estamos viendo,qué estoy viendo,cómo se llama la película,cómo se llama esta película,qué película es esta,qué es esto"},
	{"Sorpresa", "pon una película", "sorpréndeme,sorpréndenos,me sorprenda,pon algo,ponga algo,pon cualquier cosa,ponga cualquier cosa,recomienda algo,qué me recomiendas,qué nos recomiendas,no sé qué ver,qué podemos ver,qué vemos hoy,quiero ver algo bueno"},
}

// model is what the Alexa developer console asks for under "JSON Editor".
func model(name string) map[string]any {
	taken := map[string]bool{}
	samples := func(starts, forms, rest string) (out []string) {
		for _, start := range strings.Split(starts, ",") {
			for _, f := range strings.Split(forms, ",") {
				if s := start + f + rest; f != "" && !taken[s] { // one sentence cannot mean two things
					taken[s] = true
					out = append(out, s)
				}
			}
		}
		return
	}
	var intents []any
	for _, n := range []string{"AMAZON.CancelIntent", "AMAZON.HelpIntent", "AMAZON.StopIntent", "AMAZON.NavigateHomeIntent", "AMAZON.YesIntent", "AMAZON.NoIntent"} {
		intents = append(intents, map[string]any{"name": n, "samples": []string{}})
	}
	for _, f := range fixed {
		intents = append(intents, map[string]any{"name": f.intent, "samples": samples(",que ,que por favor ", f.forms, ""), "slots": []any{}})
	}
	for _, v := range verbs {
		all := samples(",por favor ", v.say, " {orden}")
		all = append(all, samples("que ,que me ,que por favor ,que por favor me ,quiero que ,quiero que me ,necesito que ", v.that, " {orden}")...)
		all = append(all, samples(",quiero ,queremos ,quisiera ,que quiero ,que queremos ,que si puede ,si puede ,si me puede ,puedes ,me puedes ,podrías ,vamos a ", v.to, " {orden}")...)
		intents = append(intents, map[string]any{"name": v.intent, "samples": all, "slots": []any{map[string]any{"name": "orden", "type": "AMAZON.SearchQuery"}}})
	}
	// A name on its own. The examples are famous films, not the library: Alexa also accepts what is not among them.
	var titles []any
	for _, s := range strings.Split("matrix,titanic,shrek,el rey león,el padrino,toy story,volver al futuro,la guerra de las galaxias,harry potter y la piedra filosofal,rápidos y furiosos,breaking bad,juego de tronos,los simpson,la casa de papel,stranger things", ",") {
		titles = append(titles, map[string]any{"name": map[string]any{"value": s}})
	}
	intents = append(intents, map[string]any{"name": "Libre", "samples": samples(",que ,la película ,película ,la peli ,la serie ,la de ,una que se llama ", "{frase}", ""), "slots": []any{map[string]any{"name": "frase", "type": "TITULO"}}})
	return map[string]any{"interactionModel": map[string]any{"languageModel": map[string]any{"invocationName": name, "intents": intents, "types": []any{map[string]any{"name": "TITULO", "values": titles}}}}}
}

func sentence(intent, slot, free string) string {
	if intent == "Libre" && free != "" {
		if isOrder(free) {
			return free
		}
		return "reproduce " + free
	}
	for _, v := range verbs {
		if v.intent == intent && slot != "" {
			return v.order + " " + slot
		}
	}
	for _, f := range fixed {
		if f.intent == intent {
			return f.order
		}
	}
	return ""
}

func certURL(s string) (string, error) {
	u, err := url.Parse(s)
	if err != nil {
		return "", err
	}
	u.Path, u.RawPath, u.Fragment = path.Clean(u.Path), "", ""
	if !strings.EqualFold(u.Scheme, "https") || !strings.EqualFold(u.Hostname(), "s3.amazonaws.com") || u.Port() != "" && u.Port() != "443" || !strings.HasPrefix(u.Path, "/echo.api/") || u.User != nil || u.RawQuery != "" {
		return "", errors.New("certificate from the wrong place")
	}
	return u.String(), nil
}

func (s *Skill) certificate(from string) (*x509.Certificate, error) {
	from, err := certURL(from)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	leaf := s.certs[from]
	if leaf != nil && s.Now().Before(leaf.NotAfter) {
		return leaf, nil
	}
	b, err := s.Get(from)
	if err != nil {
		return nil, err
	}
	leaf = nil
	others := x509.NewCertPool()
	for p, rest := pem.Decode(b); p != nil; p, rest = pem.Decode(rest) {
		c, err := x509.ParseCertificate(p.Bytes)
		if err != nil {
			return nil, err
		}
		if leaf == nil {
			leaf = c
		} else {
			others.AddCert(c)
		}
	}
	if leaf == nil {
		return nil, errors.New("no certificate")
	}
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: "echo-api.amazon.com", Roots: s.Roots, Intermediates: others, CurrentTime: s.Now()}); err != nil {
		return nil, err
	}
	s.certs = map[string]*x509.Certificate{from: leaf} // one is enough: Amazon changes it rarely
	return leaf, nil
}

func (s *Skill) verify(h http.Header, body []byte) error {
	sig, err := base64.StdEncoding.DecodeString(h.Get("Signature-256"))
	if err != nil || len(sig) == 0 {
		return errors.New("no signature")
	}
	c, err := s.certificate(h.Get("SignatureCertChainUrl"))
	if err != nil {
		return err
	}
	key, ok := c.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("not an RSA key")
	}
	sum := sha256.Sum256(body)
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig)
}

func fetch(u string) ([]byte, error) {
	c := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirected") }}
	r, err := c.Get(u)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("certificate: %s", r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, 1<<17))
}

type skillRequest struct {
	Session struct {
		Attributes struct {
			Pending string `json:"pending"`
		} `json:"attributes"`
	} `json:"session"`
	Context struct {
		System struct {
			Application struct {
				ID string `json:"applicationId"`
			} `json:"application"`
		} `json:"System"`
	} `json:"context"`
	Request struct {
		Type      string    `json:"type"`
		Timestamp time.Time `json:"timestamp"`
		Intent    struct {
			Name  string `json:"name"`
			Slots map[string]struct {
				Value string `json:"value"`
			} `json:"slots"`
		} `json:"intent"`
	} `json:"request"`
}

func (s *Skill) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == "/alexa" { // somebody checks the address with a browser
		if r.Header.Get("Tailscale-User-Login") == "" { // with it, they came by Tailscale's own network, not the internet
			s.Journal.Note(func(c *Contact) {
				if c.Reached.IsZero() {
					c.Reached = s.Now()
				}
			})
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, "Funciona: esta dirección llega. Ya puedes cerrar esta página.\n")
		return
	}
	if r.Method != http.MethodPost || r.URL.Path != "/alexa" {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<17))
	var q skillRequest
	if err == nil {
		err = s.verify(r.Header, body)
	}
	if err == nil {
		err = json.NewDecoder(bytes.NewReader(body)).Decode(&q)
	}
	if err == nil && s.Now().Sub(q.Request.Timestamp).Abs() > 150*time.Second {
		err = errors.New("old request")
	}
	if err == nil && (s.ID == "" || q.Context.System.Application.ID != s.ID) {
		err = errors.New("another skill")
	}
	if err != nil {
		log.Printf("skill: refused: %v", err)
		s.Journal.Note(func(c *Contact) { c.Refused = err.Error() })
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.Journal.Note(func(c *Contact) { c.Skill, c.Refused = s.Now(), "" })
	text, pending := s.answer(q)
	end := text == "" || !strings.HasSuffix(text, "?") // a question waits for its answer
	response := map[string]any{"shouldEndSession": end}
	if text != "" {
		response["outputSpeech"] = map[string]any{"type": "PlainText", "text": text}
	}
	if !end && pending != restart { // a film is already playing: ask once, and let silence be
		response["reprompt"] = map[string]any{"outputSpeech": map[string]any{"type": "PlainText", "text": text[strings.LastIndex(text, "¿"):]}}
	}
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	json.NewEncoder(w).Encode(map[string]any{"version": "1.0", "sessionAttributes": map[string]any{"pending": pending}, "response": response})
}

var grave = regexp.MustCompile(`^(apaga|reinicia|suspende) (?:el |la |mi )?(?:computador|computadora|compu|pc|ordenador|equipo)$`)

const restart = "ponla desde el principio"

// answer returns what Alexa says and, after "shall I open it?", the order that waits for a yes.
func (s *Skill) answer(q skillRequest) (text, pending string) {
	in, waiting := q.Request.Intent, q.Session.Attributes.Pending
	switch {
	case q.Request.Type == "LaunchRequest":
		if !s.On() {
			return s.question(), "abre kodi"
		}
		return "¿Qué quieres ver?", ""
	case in.Name == "AMAZON.YesIntent" && waiting != "":
		a := s.do(waiting, true)
		if waiting == "abre kodi" && strings.HasPrefix(a, "Abriendo") {
			return a + ". ¿Qué quieres ver?", ""
		}
		return a, ""
	case in.Name == "AMAZON.NoIntent":
		return "Bueno", ""
	case q.Request.Type != "IntentRequest", in.Name == "AMAZON.StopIntent", in.Name == "AMAZON.CancelIntent", in.Name == "AMAZON.NavigateHomeIntent":
		return "", ""
	case in.Name == "AMAZON.HelpIntent":
		return "Puedes decir: reproduce Matrix, pon una película de terror, o pausa. ¿Qué hago?", ""
	}
	order := sentence(in.Name, in.Slots["orden"].Value, in.Slots["frase"].Value)
	if order == "" {
		return "No entendí. ¿Qué hago?", ""
	}
	if m := grave.FindStringSubmatch(natural(plain(order))); m != nil { // a misheard word must not turn the PC off
		return "¿Seguro que " + map[string]string{"apaga": "apago", "reinicia": "reinicio", "suspende": "suspendo"}[m[1]] + " el computador?", order
	}
	if a := s.do(order, false); strings.HasPrefix(a, "No encuentro ") || strings.HasPrefix(a, "No entend") {
		return a + ". ¿Qué hago?", "" // the conversation stays open for another try
	} else if strings.HasPrefix(a, "Sigo con ") {
		return a + ". ¿La pongo desde el principio?", restart
	} else if a != "" {
		return a, ""
	}
	return s.question(), order
}

func (s *Skill) question() string { return s.Film + " está apagado. ¿Lo enciendo?" }

// do returns "" if KoroKodi has to be opened first.
func (s *Skill) do(order string, open bool) string {
	got := make(chan string, 1)
	go func() {
		a, known, off := s.Do(order, open)
		s.Journal.Add("skill", order, a, known)
		log.Printf("skill: %s: %s", order, a)
		if off {
			a = ""
		} else if a == "" {
			a = "Listo"
		}
		got <- a
	}()
	select {
	case a := <-got:
		return a
	case <-time.After(6 * time.Second): // Alexa waits about eight
		return "Voy"
	}
}
