package main

import (
	"regexp"
	"strings"
)

// People ask for the same thing in many ways. natural turns a plain sentence into the short order
// that the rest of the program, and KoroKodi, know: first what surrounds the request goes, then the
// verb takes one form, and then whole expressions are looked up.

// What goes around a request and says nothing.
var (
	before = regexp.MustCompile(`^(?:sera que|haz que|haga que|(?:seria|serias|es|eres) tan amable (?:de|y)|por favor|porfa|porfis|please|oye|oiga|mira|mire|ey|hey|bueno|listo|entonces|ahora|ya|a ver|venga|dale pues|ve|que|si|y|me|nos|` +
		`(?:me |nos )?(?:puedes|puede|podrias|podria|podes|quieres|quiere)(?: por favor)?|` +
		`(?:me |nos )?(?:haces|hace|harias|haria|haz|haga|hazme|hagame) (?:el |un )?favor(?: de| y)?|` +
		`(?:yo )?(?:quiero|quisiera|queremos|necesito|necesitamos|me gustaria|nos gustaria|deseo) que|(?:que )?(?:te|le) pido que|dile que|digale que|` +
		`(?:quiero|quisiera|necesito|vamos a|voy a|es hora de|toca|hay que) (poner|abrir|cerrar|apagar|bloquear|reiniciar|subir|bajar|buscar|quitar|pausar|adelantar|devolver|suspender))(?: |$)`)
	after = regexp.MustCompile(` (?:por favor|porfa|porfis|please|gracias|si|ya|ahora|ahora mismo|de una|de una vez|pues|entonces|ahi|rapido|si puedes|si puede|cuando puedas|ome|parce|mor|amor|para mi|para nosotros|para verla|para verlo|para ver)$`)
)

// verb forms, one line for each meaning; the first word is the one that stays.
var families = map[string]string{}

func init() {
	for _, l := range []string{
		"pon ponga pongas ponme ponnos pongame ponganos poner ponerme pones pone coloca coloque coloques colocame coloqueme colocar metele echa eche echame",
		"reproduce reproduzca reproduzcas reproduceme reproduzcame reproducir reproduces toca toque tocame",
		"abre abra abras abreme abrame abrir abres inicia inicie inicies iniciar lanza lance ejecuta ejecute arranca arranque arrancar",
		"enciende encienda enciendas enciendeme encender enciendes prende prenda prendas prendeme prendame prender prendes",
		"cierra cierre cierres cierrame cierreme cerrar cierras",
		"apaga apague apagues apagame apagueme apagar apagas",
		"sube suba subas subele subale subir subes aumenta aumente aumentale aumentar",
		"baja baje bajes bajale bajele bajar bajas disminuye disminuya reduce reduzca",
		"silencia silencie silencies silenciar mutea mutee enmudece calla calle",
		"bloquea bloquee bloquees bloquear",
		"reinicia reinicie reinicies reiniciar",
		"suspende suspenda suspendas suspender duerme duerma dormir hiberna hiberne",
		"quita quite quites quitale quitele quitame quiteme quitar saca saque sacale sacar desactiva desactive elimina",
		"busca busque busques buscame busqueme buscar encuentra encuentre",
		"adelanta adelante adelantes adelantala adelantalo adelantale adelantele adelantar avanza avance avanzale avanzar",
		"retrocede retroceda retrocedas retroceder devuelve devuelva devuelvas devuelvela devuelvelo devuelvete devolver atrasa atrase atrasala rebobina rebobine regresala regresalo",
		"pausa pause pauses pausala pausalo pausele pausar congela congele congelala",
		"para pare pares parala paralo parar deten detenga detengas detenla detenlo detener frena frene frenala",
		"sigue siga sigas seguir continua continue continues continuala continuar reanuda reanude reanudala reanudar",
		"muestra muestre muestrame muestreme mostrar ensena ensename enseneme",
		"cambia cambie cambies cambiale cambiar",
		"minimiza minimice minimizar",
		"vuelve vuelva vuelvas regresa regrese regreses",
		"pasa pase pases pasar pasame pasate",
		"repite repita repitas repetir repiteme",
		"empieza empiece empieces comienza comience comiences",
		"activa active actives activar",
		"salta salte saltes saltar saltate saltese",
	} {
		w := strings.Fields(l)
		for _, f := range w {
			families[f] = w[0]
		}
	}
}

var pronouns = strings.Fields("la lo le las los les se me te nos sela selo mela melo nosla noslo tela telo")

// verb gives the one form of a verb, also with pronouns stuck to it: "adelantela" is adelanta.
func verb(word string) string {
	if v := families[word]; v != "" {
		return v
	}
	for _, p := range pronouns {
		if root, ok := strings.CutSuffix(word, p); ok && families[root] != "" {
			return families[root]
		}
	}
	return ""
}

const (
	thing = `(?:la |el |esta |este |esa |ese )?(?:peli|pelicula|serie|video|capitulo|episodio|cosa|programa)`
	short = `(?: (?:un (?:momento|momentico|momentito|segundo|segundito|ratico|ratito|poco)|tantico|ahi|eso|esto))*`
)

// whole expressions, tried in this order
var expressions = []struct {
	is    *regexp.Regexp
	means string
}{
	// going on and stopping
	{re(`(?:pausa` + short + `|(?:pon|deja)(?:la|lo)? ?(?:` + thing + ` )?(?:en )?pausa|dale pausa|dejemos (?:eso|esto|la|` + thing + `) en pausa|pausa ` + thing + short + `|(?:para|espera|esperate|espere|aguanta|aguarda)(?: (?:un (?:momento|momentico|momentito|segundo|segundito|ratico|ratito)|tantico))+|espera|esperate|un momento|un momentico|stop|(?:para|deten) (?:ahi|eso|esto)|(?:pausa|espera)(?: un [a-z]+)? (?:que|porque|mientras) .*|(?:me )?(?:regala|regalas|regalame|regaleme) (?:una )?pausa|ya vengo|ya vuelvo|voy al bano)`), "pausa"},
	{re(`sigue(?: (?:reproduciendo|con (?:eso|esto)|(?:con )?` + thing + `|donde (?:iba|ibamos|estaba|quedo)|por donde (?:iba|ibamos)))?|(?:dale|pon|ponle|dele|le de|de) play|dale|dele|hagale(?: (?:pues|con (?:eso|esto|` + thing + `)))?|despausa(?:la)?|quita (?:la |el )?pausa|retoma(?:la|lo)?(?: ` + thing + `)?|ya (?:volvi|volvimos|llegue)|(?:sigamos|seguimos|continuemos)(?: viendo(?:la|lo)?| con (?:eso|esto|` + thing + `))?|vuelve a poner(?:la|lo)`), "sigue"},
	{re(`(?:quita|para|cierra|apaga) ` + thing + `(?: tan .+)?|(?:quita|para) (?:la )?reproduccion|deja de reproducir|(?:ya )?no (?:quiero|queremos) ver(?:la|lo)?(?: mas)?(?: esto| eso| ` + thing + `)?|ya no mas|(?:para|quita)(?:la|lo)? del todo|(?:quita|para|cierra) (?:eso|esto|esa vaina|esta vaina)`), "para la pelicula"},
	{re(`(?:se )?(?:cierra|apaga|cierre|apague)(?:te|lo|la)?(?: (?:todo|la aplicacion|la app|el programa))?|(?:quiero|queremos) salir|ya (?:termine|terminamos)`), "cierra kodi"},
	// episodes
	{re(`(?:(?:pon|pasa|salta|sigue|ve|vamos|reproduce)(?:le)? )?(?:(?:a|al|con|con el|a la) )?(?:el |la |otro |otro mas |un )?(?:siguiente|proximo|proxima|que sigue|otro)(?: (?:capitulo|episodio|cap))|(?:pon |pasa |pasa al |sigue con )?el (?:que sigue|siguiente|proximo)|(?:pon |pasa al |pasa a )?(?:capitulo|episodio) siguiente|otro (?:capitulo|episodio)(?: mas)?|pasa al (?:siguiente|proximo|que sigue)|pasa (?:de|el|al otro) (?:capitulo|episodio)`), "siguiente capitulo"},
	{re(`(?:(?:pon|pasa|ve|reproduce|retrocede|vuelve|regresa)(?:te)? )?(?:(?:a|al) )?(?:el )?(?:capitulo |episodio )?(?:anterior|de antes|pasado)(?: (?:capitulo|episodio))?|(?:retrocede|vuelve|regresa)(?:te)? (?:un|al) (?:capitulo|episodio)`), "capitulo anterior"},
	// moving inside
	{re(`(?:salta|saltate|pasa|adelanta|quita)(?: a)? (?:la |el )?(?:intro|introduccion|opening|presentacion|entrada|cabezote)`), "adelanta 90 segundos"},
	{re(`salta (?:esta|esa|la) parte|(?:adelanta|pasa)(?: ` + thing + `)?(?: (?:un (?:poco|poquito|tris|pedacito|pedazo|toque)|tantico))?`), "adelanta 30 segundos"},
	{re(`(?:retrocede|regresa|vuelve)(?: ` + thing + `)?(?: (?:para|hacia|pa) atras| atras)?(?: (?:un (?:poco|poquito|tris|pedacito|pedazo|toque)|tantico))?(?: (?:para|hacia|pa) atras)?|(?:pon|echa|dale|corre|hecha)(?:la|lo|le)? (?:(?:un (?:poco|poquito|tris)|tantico) )?(?:para |hacia |pa )?atras(?: (?:un (?:poco|poquito|tris)|tantico))?|(?:para|pa) atras`), "retrocede 30 segundos"},
	{re(`(?:que|como) (?:dijo|dijeron|fue lo que dijo)(?: (?:ahi|el|ella|ellos))?|no (?:oi|entendi|escuche|alcance a (?:oir|escuchar|entender|ver))(?: (?:lo que|que) (?:dijo|dijeron))?|repite(?: eso| esa parte| lo ultimo)?`), "retrocede 15 segundos"},
	{re(`(?:(?:pon|abre|empieza|comienza|vuelve|reproduce|arranca|reinicia|inicia|inicie|inicio)(?: ?la| ?lo)? )?(?:` + thing + ` )?(?:otra vez |de nuevo )?(?:desde|de|en) (?:el )?(?:principio|inicio|comienzo|cero|minuto (?:0|cero))|vuelve a (?:empezar|comenzar|iniciar)(?:la|lo)?(?: ` + thing + `)?`), "ve al minuto 0"},
	{re(`(?:(?:pon|abre|empieza|ponla|vuelve|reproduce|comienza|arranca|reinicia)(?:la|lo)? ?)(?:` + thing + ` )?(?:de nuevo |otra vez )?(?:desde el (?:principio|comienzo|inicio)|al (?:principio|comienzo))|desde el (?:principio|comienzo|inicio)|(?:empieza|comienza)(?:la|lo)? (?:de nuevo|otra vez)|reinicia ` + thing), "ve al minuto 0"},
	// subtitles
	{re(`(?:pon|activa|enciende|abre|quiero|con|muestra|ponle)(?:le)?(?: con)? (?:los |unos |las )?(?:subtitulos|letras|letricas)|subtitulos|(?:que )?tenga subtitulos|que (?:salgan|aparezcan) (?:los |las )?(?:subtitulos|letras)`), "pon los subtitulos"},
	{re(`(?:quita|apaga|cierra|sin|no quiero|no pongas|oculta|esconde)(?:le)? (?:los |las |esos |esas )?(?:subtitulos|letras|letricas)|(?:pon|ponla|ponlo) sin (?:subtitulos|letras)`), "quita los subtitulos"},
	// volume
	{re(`mas (?:duro|durito|alto|fuerte|volumen)|(?:pon(?:le|la|lo)?|sube)(?:le)? (?:mas )?(?:duro|durito|alto|fuerte|volumen)|sube(?: un (?:poco|poquito|tris))? (?:al|el) volumen|sube(?: (?:un poco|un poquito|tantico|mas))?|(?:esta|se oye|se escucha|suena) (?:muy|demasiado|como) (?:bajo|bajito|pasito|suave)|no (?:se )?(?:oye|escucha|oigo|escucho)(?: (?:bien|nada|casi))?`), "sube el volumen"},
	{re(`mas (?:pasito|bajo|bajito|suave|despacio)|(?:pon(?:le|la|lo)?|baja)(?:le)? (?:mas )?(?:pasito|bajito|suave)|baja(?: un (?:poco|poquito|tris))? (?:al|el) volumen|baja(?: (?:un poco|un poquito|tantico|mas))?|(?:esta|se oye|se escucha|suena) (?:muy|demasiado|como) (?:duro|alto|fuerte)|menos volumen|pasito|bajito`), "baja el volumen"},
	{re(`(?:pon(?:lo|la|le)? )?(?:en )?(?:silencio|mudo|mute)|silencio total|quita(?:le)? (?:el )?(?:volumen|sonido|ruido)|que no suene`), "silencio"},
	{re(`(?:pon|devuelve|activa|enciende|retrocede)(?:le)? (?:el )?sonido|que (?:vuelva a sonar|suene)|quita (?:el )?(?:silencio|mudo|mute)`), "quita el silencio"},
	// questions
	{re(`(?:cuanto|que tanto|cuanto tiempo) (?:le )?(?:falta|queda|hace falta)(?: .*)?|(?:a que hora|cuando) (?:termina|acaba|se acaba)(?: .*)?|falta mucho(?: .*)?|cuanto (?:dura|va|lleva)(?: .*)?|en que minuto (?:va|vamos|esta)(?: .*)?|por donde va(?: .*)?|ya casi (?:termina|acaba|se acaba)`), "cuanto falta"},
	{re(`(?:que|cual)(?: ` + thing + `)? (?:es (?:esta|este|esto|esa|ese|eso)|estamos viendo|estoy viendo|esta puesta|esta sonando|estan dando)(?: ` + thing + `)?|como se llama(?: (?:esta|este|esto|esa|eso|` + thing + `))?|que es (?:esto|eso)`), "que estamos viendo"},
	// nothing in mind
	{re(`(?:pon|reproduce|recomienda|recomiendame|recomiendeme|recomiende|sugiere|sugiereme|elige|escoge|escogeme)(?: (?:algo|lo que (?:sea|quieras|quiera)|cualquier (?:cosa|pelicula|peli)|(?:una|alguna) (?:peli|pelicula)(?: (?:buena|bien buena|bacana|chevere|chimba|cualquiera|al azar))?|algo (?:bueno|bacano|chevere|chimba|para ver|entretenido)))?|(?:que|cual) (?:me |nos )?(?:recomiendas|recomienda|aconsejas|aconseja|sugieres|vemos|veo|puedo ver|podemos ver)(?: hoy| esta noche)?|no se que ver|(?:pon |quiero |mejor )?otra(?: (?:peli|pelicula|cosa))?|cambia(?:me|la)?(?: (?:de|la))? (?:peli|pelicula)|no me gusta(?: .*)?|sorprende(?:me|nos)(?: .*)?|sorprend(?:a|ame|anos)|(?:quiero|queremos|quisiera|vamos a) ver (?:algo|una pelicula|una peli|cualquier cosa)(?: bueno| buena)?|estoy aburrido|estoy aburrida|estamos aburridos`), "pon una pelicula"},
	// the computer
	{re(`(?:suspende|apaga y suspende|manda a|pon a|pon en|mandalo a|vete a|ve a) ?(?:dormir|suspende|suspension|suspender)?(?: a)? ?(?:el |la |mi |al )?(?:computador|computadora|compu|pc|equipo)(?: (?:a dormir|en suspension|a suspender))?`), "suspende el computador"},
	{re(`bloquea|bloqueate|(?:ponle|pon) (?:clave|seguro|candado)(?: (?:al|a la) (?:computador|compu|pc|pantalla))?`), "bloquea el computador"},
	{re(`(?:minimiza|esconde|oculta|baja|quita)(?: (?:todo|todas las ventanas|las ventanas|todas))|(?:muestra|ve al|pon|limpia) (?:el )?escritorio`), "muestra el escritorio"},
}

var refuse = re(`(?:cancela(?:lo)?|no|mejor no|dejalo asi|deja asi|no (?:lo )?(?:apagues|reinicies|vayas a apagar(?:lo)?)|cancela (?:el )?(?:apagado|reinicio))(?: (?:el )?(?:computador|compu|pc|equipo))?`)

// a request to see something by its name
var (
	seeRe   = regexp.MustCompile(`^(?:(?:quiero|quisiera|queremos|quisieramos|deseo|me gustaria|nos gustaria|vamos a|voy a|tengo ganas de|tenemos ganas de|me provoca|nos provoca|se me antoja|(?:me |nos )?antoj[aeo]mos?(?: de)?|(?:me )?antoje(?: de)?|(?:quiero|queremos|vamos a) seguir|podemos|puedo|dejame|dejanos|para) (?:ver|mirar|verme|vernos|viendo|repetir|repetirme)|veamos|vemos|miremos|ver|mirar|dale play a|dale a|dele play a|ponle play a|reproduce y|busca y (?:pon|reproduce)|arranca con|empieza(?: con)?|empecemos(?: con)?|comienza(?: con)?|sigue con|sigamos con|sigue|sigue viendo|vuelve a poner|repite) (.+)$`)
	nameRe  = regexp.MustCompile(`^(?:(?:la|el|una|un|esa|ese|esta|este|algun|alguna) )?(?:(?:peli|pelicula|serie|video|caricatura|anime|documental) )?(?:(?:esa|ese|esta|este) )?(?:(?:que se llama|que se titula|llamada|llamado|titulada|que le dicen|donde sale|del|de la|de los|de las|de el|de) )?`)
	mineRe  = regexp.MustCompile(` (?:(?:por )?donde (?:iba|ibamos|me quede|nos quedamos|la deje|lo deje|quedamos|estaba)|que (?:estaba|estabamos|venia|veniamos) viendo|otra vez)$`)
	inRe    = regexp.MustCompile(` (?:en|desde|por) (?:mi |el |la )?(?:netflix|kodi|koro kodi|korokodi|tele|televisor|television|pantalla|computador|compu|pc)$`)
	moodRe  = regexp.MustCompile(`^(?:algo|(?:(?:una|alguna|otra) )?(?:peli|pelicula)|una|alguna|otra) (?:de |para |que (?:de|sea de|sea|me haga|nos haga) |bien |muy )?(.+)$`)
	enterRe = regexp.MustCompile(`^(?:entra|entre|entrar|vamos|ve|metete)(?: a| al| en) (.+)$`)
	wantRe  = regexp.MustCompile(`^(?:quiero|queremos|quisiera|necesito|dame|deme|danos) ((?:una|un|algo|la|el|otra) .+)$`)
	leaveRe = regexp.MustCompile(`^(?:(?:sal|salte|salga|salgas|salir|salgamos|salgase) (?:de|del)|quita) (.+)$`)
)

var vague = regexp.MustCompile(`^(?:una|un|algun|alguna) `)

var moods = map[string]string{
	"reir": "comedia", "reirme": "comedia", "reirnos": "comedia", "risa": "comedia", "comedia": "comedia", "chistosa": "comedia", "chistoso": "comedia", "divertida": "comedia", "divertido": "comedia", "graciosa": "comedia", "gracioso": "comedia",
	"miedo": "terror", "terror": "terror", "susto": "terror", "sustos": "terror", "horror": "terror", "asustarme": "terror", "asustarnos": "terror", "llorar": "drama", "drama": "drama", "dramatica": "drama", "triste": "drama",
	"amor": "romance", "romance": "romance", "romantica": "romance", "romantico": "romance", "accion": "accion", "tiros": "accion", "bala": "accion", "peleas": "accion", "explosiones": "accion", "aventura": "aventura", "aventuras": "aventura",
	"ninos": "ninos", "los ninos": "ninos", "el nino": "ninos", "la nina": "ninos", "familia": "familia", "la familia": "familia", "ver en familia": "familia", "infantil": "ninos", "dibujos": "animacion", "dibujos animados": "animacion", "animada": "animacion", "animado": "animacion", "animacion": "animacion", "munequitos": "animacion",
	"ciencia ficcion": "ciencia ficcion", "espacio": "ciencia ficcion", "robots": "ciencia ficcion", "fantasia": "fantasia", "magia": "fantasia", "suspenso": "suspenso", "intriga": "suspenso", "crimen": "crimen", "crimenes": "crimen", "guerra": "guerra", "historia": "historia", "historica": "historia", "misterio": "misterio",
}

// the skill's own name, said again inside: "cierra mi netflix"
var mineToo = regexp.MustCompile(`\bmi (netflix|kodi|korokodi)\b`)

// natural expects plain text. What it does not know it leaves as it was.
func natural(t string) string {
	t = mineToo.ReplaceAllString(t, "$1")
	t = strings.Join(strings.Fields(strings.NewReplacer(" por favor ", " ", " porfa ", " ").Replace(" "+t+" ")), " ")
	t = because.ReplaceAllString(t, "$1")
	for was := ""; was != t; {
		was = t
		t = strings.TrimSpace(after.ReplaceAllString(t, ""))
		if refuse.MatchString(t) {
			return "cancela"
		}
		if a := lookup(t); a != "" {
			return a
		}
		if seeRe.MatchString(t) {
			break
		}
		if m := before.FindStringSubmatch(t); m != nil && len(t) > len(m[0]) {
			if t = strings.TrimSpace(m[1] + " " + t[len(m[0]):]); m[1] != "" {
				break
			}
		}
	}
	if a := lookup(t); a != "" {
		return a
	}
	if m := wantRe.FindStringSubmatch(t); m != nil {
		t = "pon " + m[1]
	}
	if m := enterRe.FindStringSubmatch(t); m != nil && !seeRe.MatchString(t) {
		return "abre " + inside(m[1])
	}
	if m := leaveRe.FindStringSubmatch(t); m != nil && !strings.HasPrefix(t, "quita") {
		return "cierra " + inside(m[1])
	}
	if m := clitic.FindStringSubmatch(t); m != nil && families[m[1]] != "" && families[m[1]] != m[1] { // "que la ponga"
		t = strings.TrimSpace(m[1] + " " + m[2])
	}
	first, rest, _ := strings.Cut(t, " ")
	if v := verb(first); v != "" {
		if rest == "" {
			t = v
		} else {
			t = v + " " + rest
		}
		first = v
	}
	if a := lookup(t); a != "" {
		return a
	}
	for _, r := range rewrites {
		if r.is.MatchString(t) {
			if n := r.is.ReplaceAllString(t, r.means); r.means == "$1" || strings.HasPrefix(r.means, "pon $") {
				return natural(n)
			} else {
				return n
			}
		}
	}
	place := inRe.ReplaceAllString(t, "")
	if m := seeRe.FindStringSubmatch(place); m != nil {
		return "reproduce " + title(m[1])
	}
	if first == "pon" || first == "reproduce" {
		if _, what, ok := strings.Cut(place, " "); ok && !device.MatchString(what) {
			return first + " " + title(what)
		}
	}
	if m := leaveRe.FindStringSubmatch(t); m != nil && (first != "quita" || strings.Contains(m[1], "kodi")) {
		return "cierra " + inside(m[1])
	}
	return t
}

// sentences with something of their own inside
var rewrites = []struct {
	is    *regexp.Regexp
	means string
}{
	{re(`(?:adelanta|retrocede|ve|vete|vaya|vayase|pon|salta|pasa|lleva|llevala|vuelve)(?: .*)? minuto (.+)`), "ve al minuto $1"},
	{re(`(?:pon|deja|dejalo|dejala|sube|baja)(?: el sonido)? (?:a|al|en|hasta) (?:el |la )?(mitad|maximo|tope|` + amounts + `)(?: por ciento)?`), "pon el volumen a $1"},
	{re(`(sube|baja) (?:a|al) (?:la )?(tele|televisor|bafle|parlante|computador)`), "$1 el volumen de $2"},
	{re(`(sube|baja|pon) (?:al|a el) volumen(.*)`), "$1 el volumen$2"},
	{re(`(apaga|enciende|bloquea) (?:la pantalla|el monitor) (?:del|de mi|de la|de el|al) .+`), "$1 la pantalla"},
	{re(`(?:tienes|tienen|tenemos|hay|esta|estara) (.+)`), "busca $1"},
	{re(`(?:quiero|queremos|quisiera|vamos a|para) (?:escuchar|oir) (.+)`), "pon $1"},
	{re(`(?:enciende|abre) (?:el |la )?(?:kodi|koro kodi|korokodi) y (.+)`), "$1"},
	{re(`(?:estoy|estamos|ando) buscando (.+)`), "pon $1"},
	{re(`(?:corre|adelanta)(?: ` + thing + `)?(?: como| unos)? ((?:\d+|[a-z]+) (?:minutos?|segundos?))`), "adelanta $1"},
	{re(`retrocede(?: ` + thing + `)?(?: como| unos) ((?:\d+|[a-z]+) (?:minutos?|segundos?))`), "retrocede $1"},
	{re(`(?:lleva|llevame|llevanos) (al? .+)`), "ve $1"},
}

const amounts = `\d+|cien|cero|diez|quince|veinte|veinti[a-z]+|(?:treinta|cuarenta|cincuenta|sesenta|setenta|ochenta|noventa)(?: y [a-z]+)?`

// "cierra netflix que ya me voy a dormir"
var because = regexp.MustCompile(`^((?:[a-z]+ )?(?:cierr|apag|paus|baj|sub|quit|bloque|suspend|reinici|par)[a-z]* .+?) (?:que (?:ya|me|nos|voy|vamos|tengo|tenemos|estoy|estamos|no|es)|porque|para que) .*$`)

var clitic = regexp.MustCompile(`^(?:la|lo|le|se|se la|se lo) ([a-z]+) ?(.*)$`)

// "pon" also sets things: those sentences are not titles
var device = regexp.MustCompile(`\b(?:volumen|por ciento|subtitulos?|audio|idioma|musica|silencio|minuto|parlante|bafle|\d+$)|^(?:el |la )?(?:siguiente|proxim[ao]|anterior|temporada|capitulo|episodio)|^(?:a|al|en|lo|la) \w+$`)

func inside(s string) string {
	return strings.TrimPrefix(strings.TrimPrefix(s, "la aplicacion de "), "el programa ")
}

func lookup(t string) string {
	for _, e := range expressions {
		if e.is.MatchString(t) {
			return e.means
		}
	}
	return ""
}

// title leaves the name of a film, or the kind of film that was asked for.
func title(s string) string {
	s = after.ReplaceAllString(s, "")
	if m := moodRe.FindStringSubmatch(s); m != nil {
		if g := mood(m[1]); g != "" {
			return "algo de " + g
		}
	}
	if t := strings.TrimPrefix(s, "una de "); t != s {
		return t
	}
	s = mineRe.ReplaceAllString(s, "")
	if n := nameRe.FindString(s); strings.Contains(n, "que ") || strings.Contains(n, "llamad") || strings.Contains(n, "titulad") || strings.Contains(n, "donde") || strings.Contains(n, " de") && !vague.MatchString(n) || strings.HasPrefix(n, "esa ") {
		if len(s) > len(n) {
			return s[len(n):]
		}
	}
	return s
}

// isOrder tells an order from the bare name of a film.
func isOrder(s string) bool {
	was := plain(s)
	t := natural(was)
	first, rest, _ := strings.Cut(t, " ")
	return t == "cancela" || lookup(was) != "" || families[first] != "" && rest != ""
}

// mood finds the kind of film in a description, if there is nothing else in it.
func mood(s string) (found string) {
	if g := moods[s]; g != "" {
		return g
	}
	for _, w := range strings.Fields(s) {
		if g := moods[w]; g != "" && found == "" {
			found = g
		} else if g == "" && !padding[w] {
			return ""
		}
	}
	return
}

var padding = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a de del la el los las un una y con para que mas bien muy bastante mucha mucho harta harto nina nino ninas bebe peque pequenos todos hoy esta noche ver buena bueno chevere bacana") {
		padding[w] = true
	}
}
