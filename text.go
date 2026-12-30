package main

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", "%", " por ciento ")
	noise   = regexp.MustCompile(`[^a-z0-9 ]+`)
	units   = map[string]int{}
	tens    = map[string]int{"treinta": 30, "cuarenta": 40, "cincuenta": 50, "sesenta": 60, "setenta": 70, "ochenta": 80, "noventa": 90}
)

func init() {
	for n, w := range strings.Fields("cero un dos tres cuatro cinco seis siete ocho nueve diez once doce trece catorce quince dieciseis diecisiete dieciocho diecinueve veinte veintiun veintidos veintitres veinticuatro veinticinco veintiseis veintisiete veintiocho veintinueve") {
		units[w] = n
	}
	units["uno"], units["veintiuno"] = 1, 21
}

// plain drops capitals, accents and punctuation.
func plain(s string) string {
	return strings.Join(strings.Fields(noise.ReplaceAllString(accents.Replace(strings.ToLower(s)), " ")), " ")
}

// number reads "35", "treinta y cinco" or "cien".
func number(s string) (int, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	if s == "cien" || s == "maximo" || s == "tope" {
		return 100, true
	}
	if s == "la mitad" || s == "mitad" {
		return 50, true
	}
	if n, ok := units[s]; ok {
		return n, true
	}
	ten, one, _ := strings.Cut(s, " y ")
	n, ok := tens[ten]
	if u := units[one]; one != "" {
		return n + u, ok && u > 0 && u < 10
	}
	return n, ok
}

var filler = map[string]bool{"el": true, "la": true, "los": true, "las": true, "de": true, "del": true, "mi": true, "un": true, "una": true, "programa": true, "aplicacion": true, "app": true}

func words(s string) (out []string) {
	for _, w := range strings.Fields(plain(s)) {
		if !filler[w] {
			out = append(out, w)
		}
	}
	return
}

// score says how well a spoken name fits a real one, 0 to 1.
func score(said, name string) float64 {
	a, b := words(said), words(name)
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	ja, jb := strings.Join(a, ""), strings.Join(b, "")
	if ja == jb {
		return 1
	}
	in := 0
	for _, w := range a {
		for _, v := range b {
			if w == v {
				in++
				break
			}
		}
	}
	if in == len(a) {
		return .8 + .15*float64(len(a))/float64(len(b))
	}
	return .95 * (1 - float64(distance(ja, jb))/float64(max(len(ja), len(jb))))
}

func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := diagonal
			if a[i-1] != b[j-1] {
				cost++
			}
			diagonal = row[j]
			row[j] = min(cost, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(b)]
}
