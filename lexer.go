package main

import (
	"fmt"
	"strings"
	"unicode"
)

var accentReplacer = strings.NewReplacer(
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"à", "a", "â", "a", "ä", "a",
	"ù", "u", "û", "u", "ü", "u",
	"î", "i", "ï", "i",
	"ô", "o", "ö", "o",
	"ç", "c",
	"É", "E", "È", "E", "Ê", "E", "Ë", "E",
	"À", "A", "Â", "A", "Ä", "A",
	"Ù", "U", "Û", "U", "Ü", "U",
	"Î", "I", "Ï", "I",
	"Ô", "O", "Ö", "O",
	"Ç", "C",
)

func stripAccents(s string) string {
	return accentReplacer.Replace(s)
}

func norm(s string) string {
	return strings.ToLower(stripAccents(s))
}

func isUpperName(s string) bool {
	hasUpper := false
	for _, c := range s {
		if unicode.IsLower(c) {
			return false
		}
		if unicode.IsUpper(c) {
			hasUpper = true
		}
	}
	return hasUpper
}

func (t *Transpiler) scanString(r []rune, start int) int {
	depth := 0
	inner := false
	for i := start + 1; i < len(r); i++ {
		c := r[i]
		if c == '\\' {
			i++
			continue
		}
		if depth > 0 {
			if c == '"' {
				inner = !inner
				continue
			}
			if inner {
				continue
			}
			if c == '{' {
				depth++
			} else if c == '}' {
				depth--
			}
			continue
		}
		if c == '{' {
			depth++
			continue
		}
		if c == '"' {
			return i
		}
	}
	t.fail("texte non fermé (guillemet manquant)")
	return 0
}

func (t *Transpiler) scanBrace(r []rune, start int) int {
	depth := 0
	inStr := false
	for i := start; i < len(r); i++ {
		c := r[i]
		if inStr {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	t.fail("accolade non fermée")
	return 0
}

func (t *Transpiler) tokenize(s string) []Token {
	r := []rune(s)
	var toks []Token
	i := 0
	for i < len(r) {
		c := r[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '"':
			j := t.scanString(r, i)
			toks = append(toks, Token{TStr, string(r[i+1 : j])})
			i = j + 1
		case c == '{':
			j := t.scanBrace(r, i)
			toks = append(toks, Token{TBrace, string(r[i+1 : j])})
			i = j + 1
		case unicode.IsDigit(c):
			j := i
			for j < len(r) && unicode.IsDigit(r[j]) {
				j++
			}
			if j+1 < len(r) && r[j] == '.' && unicode.IsDigit(r[j+1]) {
				j++
				for j < len(r) && unicode.IsDigit(r[j]) {
					j++
				}
			}
			toks = append(toks, Token{TNum, string(r[i:j])})
			i = j
		case unicode.IsLetter(c) || c == '_':
			j := i + 1
			for j < len(r) {
				if unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_' {
					j++
					continue
				}
				if r[j] == '-' && j+1 < len(r) && (unicode.IsLetter(r[j+1]) || r[j+1] == '_') {
					j++
					continue
				}
				break
			}
			toks = append(toks, Token{TWord, string(r[i:j])})
			i = j
		default:
			if i+1 < len(r) {
				two := string(r[i : i+2])
				if two == "**" || two == "//" || two == "==" || two == "!=" || two == "<=" || two == ">=" {
					toks = append(toks, Token{TOp, two})
					i += 2
					continue
				}
			}
			switch c {
			case '+', '-', '*', '/', '%', '<', '>', '=':
				toks = append(toks, Token{TOp, string(c)})
			case '(', '[':
				toks = append(toks, Token{TOpen, string(c)})
			case ')', ']':
				toks = append(toks, Token{TClose, string(c)})
			case ',':
				toks = append(toks, Token{TComma, ","})
			default:
				t.fail(fmt.Sprintf("caractère inattendu \"%c\"", c))
			}
			i++
		}
	}
	return toks
}
