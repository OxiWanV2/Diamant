package main

import (
	"fmt"
	"regexp"
	"strings"
)

type precode struct {
	min, max int
	imp      string
	compound bool
	fn       func(a []string) string
}

var simpleArg = regexp.MustCompile(`^([A-Za-z_][A-Za-z_0-9]*(\[[^\]]*\])?|f?"([^"\\]|\\.)*")$`)

func strArg(a string) string {
	if simpleArg.MatchString(a) {
		return a
	}
	return "str(" + a + ")"
}

var precodes = map[string]precode{
	"DATE": {0, 0, "datetime", false, func(a []string) string {
		return `datetime.date.today().strftime("%d/%m/%Y")`
	}},
	"HEURE": {0, 0, "datetime", false, func(a []string) string {
		return `datetime.datetime.now().strftime("%H:%M:%S")`
	}},
	"MAINTENANT": {0, 0, "datetime", false, func(a []string) string {
		return `datetime.datetime.now().strftime("%d/%m/%Y %H:%M:%S")`
	}},
	"ANNEE": {0, 0, "datetime", false, func(a []string) string {
		return "datetime.date.today().year"
	}},
	"TEMPS": {0, 0, "time", false, func(a []string) string {
		return "time.time()"
	}},
	"PI": {0, 0, "math", false, func(a []string) string {
		return "math.pi"
	}},
	"ALEATOIRE": {2, 2, "random", false, func(a []string) string {
		return fmt.Sprintf("random.randint(%s, %s)", a[0], a[1])
	}},
	"CHOIX": {1, 1, "random", false, func(a []string) string {
		return fmt.Sprintf("random.choice(%s)", a[0])
	}},
	"RACINE": {1, 1, "math", false, func(a []string) string {
		return fmt.Sprintf("math.sqrt(%s)", a[0])
	}},
	"PLAFOND": {1, 1, "math", false, func(a []string) string {
		return fmt.Sprintf("math.ceil(%s)", a[0])
	}},
	"SOL": {1, 1, "math", false, func(a []string) string {
		return fmt.Sprintf("math.floor(%s)", a[0])
	}},
	"PUISSANCE": {2, 2, "", true, func(a []string) string {
		return fmt.Sprintf("%s ** %s", a[0], a[1])
	}},
	"LONGUEUR": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("len(%s)", a[0])
	}},
	"MAJUSCULE": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("%s.upper()", strArg(a[0]))
	}},
	"MINUSCULE": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("%s.lower()", strArg(a[0]))
	}},
	"ARRONDI": {1, 2, "", false, func(a []string) string {
		if len(a) == 1 {
			return fmt.Sprintf("round(%s)", a[0])
		}
		return fmt.Sprintf("round(%s, %s)", a[0], a[1])
	}},
	"ABS": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("abs(%s)", a[0])
	}},
	"MIN": {1, -1, "", false, func(a []string) string {
		return "min(" + strings.Join(a, ", ") + ")"
	}},
	"MAX": {1, -1, "", false, func(a []string) string {
		return "max(" + strings.Join(a, ", ") + ")"
	}},
	"SOMME": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("sum(%s)", a[0])
	}},
	"TRIER": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("sorted(%s)", a[0])
	}},
	"TEXTE": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("str(%s)", a[0])
	}},
	"ENTIER": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("int(%s)", a[0])
	}},
	"DECIMAL": {1, 1, "", false, func(a []string) string {
		return fmt.Sprintf("float(%s)", a[0])
	}},
	"SEPARER": {2, 2, "", false, func(a []string) string {
		return fmt.Sprintf("%s.split(%s)", strArg(a[0]), a[1])
	}},
	"REMPLACER": {3, 3, "", false, func(a []string) string {
		return fmt.Sprintf("%s.replace(%s, %s)", strArg(a[0]), a[1], a[2])
	}},
}
