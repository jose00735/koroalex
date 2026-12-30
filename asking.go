package main

import (
	"regexp"
	"sort"
	"strings"
	"time"
)

// asking lets everything through except what KoroKodi would have to do while it is closed:
// films are ordered with it already on. Then off says so, and Alexa can ask whether to open it.
type asking struct {
	System
	open bool // the answer was yes: open it, and then do what was asked
	off  bool
}

func (a *asking) Kodi(text string, open bool) (string, bool) {
	if a.open || a.KodiUp() {
		return a.System.Kodi(text, a.open)
	}
	a.off = true
	return "", true
}

func (a *asking) Media(action string) bool {
	did := a.System.Media(action)
	if !did && !a.KodiUp() { // nothing to pause anywhere, so it was about a film
		if a.open {
			_, _ = a.Open("kodi")
			return true
		}
		a.off = true
	}
	return did
}

var kodiWord = regexp.MustCompile(`(?i)\b(?:koro)?kodi\b`)

// Film is the name the user gave KoroKodi.
func (o Orders) Film() string {
	var names []string
	for name, app := range o.Alias {
		if app == "korokodi" && !strings.Contains(plain(name), "kodi") {
			names = append(names, strings.ToUpper(name[:1])+name[1:])
		}
	}
	if len(names) == 0 {
		return "Kodi"
	}
	sort.Strings(names)
	return names[0]
}

// FromAlexa carries out an order; off means that it needs KoroKodi, which is closed, and nothing was done.
func (o Orders) FromAlexa(text string, open bool) (answer string, known, off bool) {
	a := &asking{System: o.Sys, open: open}
	o.Sys = a
	answer, known = o.Do(text)
	if a.off {
		return o.Film() + " está apagado", true, true
	}
	return kodiWord.ReplaceAllLiteralString(answer, o.Film()), known, false
}

const startup = 60 * time.Second // how long KoroKodi may take to answer after it was opened
