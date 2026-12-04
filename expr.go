package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	pOperand = iota
	pOp
	pOpen
	pClose
	pComma
	pUnary
)

type piece struct {
	text string
	kind int
}

type phrase struct {
	words []string
	py    string
}

var phrases []phrase

func init() {
	specs := [][2]string{
		{"est plus grand ou egal a", ">="},
		{"est plus petit ou egal a", "<="},
		{"est plus grand que", ">"},
		{"est plus petit que", "<"},
		{"est superieur a", ">"},
		{"est inferieur a", "<"},
		{"est egal a", "=="},
		{"est different de", "!="},
		{"est au moins", ">="},
		{"est au plus", "<="},
		{"est dans", "in"},
		{"divise entierement par", "//"},
		{"reste de la division par", "%"},
		{"divise par", "/"},
		{"modulo", "%"},
		{"puissance", "**"},
		{"plus", "+"},
		{"moins", "-"},
		{"fois", "*"},
		{"et", "and"},
		{"ou", "or"},
		{"non", "not"},
		{"vrai", "True"},
		{"faux", "False"},
		{"rien", "None"},
	}
	for _, s := range specs {
		phrases = append(phrases, phrase{strings.Fields(s[0]), s[1]})
	}
	sort.SliceStable(phrases, func(i, j int) bool {
		return len(phrases[i].words) > len(phrases[j].words)
	})
}

func matchPhrase(toks []Token, i int) (phrase, int) {
	for _, p := range phrases {
		if i+len(p.words) > len(toks) {
			continue
		}
		ok := true
		for k, w := range p.words {
			tk := toks[i+k]
			if tk.Kind != TWord || norm(tk.Text) != w {
				ok = false
				break
			}
		}
		if ok {
			return p, len(p.words)
		}
	}
	return phrase{}, 0
}

var pyReserved = map[string]bool{}

func init() {
	list := "False None True and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield " +
		"print input len str int float range round abs min max sum sorted list dict set tuple bool type id open exec eval " +
		"math random time datetime traduire_erreur"
	for _, w := range strings.Fields(list) {
		pyReserved[w] = true
	}
}

func pyName(s string) string {
	s = strings.ReplaceAll(s, "-", "_tiret_")
	if pyReserved[s] {
		return s + "_"
	}
	return s
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min3(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func (t *Transpiler) suggest(key string) string {
	names := make([]string, 0, len(t.defined))
	for n := range t.defined {
		names = append(names, n)
	}
	sort.Strings(names)
	best := ""
	bestD := 3
	for _, n := range names {
		if d := levenshtein(key, n); d < bestD {
			bestD = d
			best = n
		}
	}
	if best != "" {
		return fmt.Sprintf("tu voulais peut-être écrire \"%s\" ? sinon déclare-la avant avec : mettre <valeur> dans %s", best, key)
	}
	return fmt.Sprintf("déclare-la avant avec : mettre <valeur> dans %s", key)
}

func (t *Transpiler) validName(s string) string {
	if isUpperName(s) {
		t.fail(fmt.Sprintf("\"%s\" est un nom réservé : les MAJUSCULES sont réservées aux instructions pré-codées", s))
	}
	key := stripAccents(s)
	if strings.HasPrefix(key, "_dma_") {
		t.fail(fmt.Sprintf("\"%s\" est un nom réservé par Diamant", s))
	}
	return key
}

func (t *Transpiler) ident(s string) string {
	key := t.validName(s)
	if !t.dynamic && !t.defined[key] {
		t.failHint(fmt.Sprintf("variable inconnue \"%s\"", s), t.suggest(key))
	}
	return pyName(key)
}

func (t *Transpiler) defIdent(s string) string {
	key := t.validName(s)
	t.defined[key] = true
	return pyName(key)
}

func splitComma(toks []Token) [][]Token {
	if len(toks) == 0 {
		return nil
	}
	var groups [][]Token
	depth := 0
	start := 0
	for i, tk := range toks {
		switch tk.Kind {
		case TOpen:
			depth++
		case TClose:
			depth--
		case TComma:
			if depth == 0 {
				groups = append(groups, toks[start:i])
				start = i + 1
			}
		}
	}
	groups = append(groups, toks[start:])
	return groups
}

func findKw(toks []Token, word string, last bool) int {
	depth := 0
	found := -1
	for i, tk := range toks {
		switch tk.Kind {
		case TOpen:
			depth++
		case TClose:
			depth--
		case TWord:
			if depth == 0 && norm(tk.Text) == word {
				if !last {
					return i
				}
				found = i
			}
		}
	}
	return found
}

func findA(toks []Token, minIdx int) int {
	depth := 0
	accented := -1
	last := -1
	for i, tk := range toks {
		switch tk.Kind {
		case TOpen:
			depth++
		case TClose:
			depth--
		case TWord:
			if depth != 0 || i < minIdx || i >= len(toks)-1 {
				continue
			}
			low := strings.ToLower(tk.Text)
			if low == "à" {
				if accented < 0 {
					accented = i
				}
			} else if low == "a" {
				last = i
			}
		}
	}
	if accented >= 0 {
		return accented
	}
	return last
}

func joinPieces(ps []piece) string {
	var b strings.Builder
	for i, p := range ps {
		if i > 0 {
			prev := ps[i-1]
			space := true
			switch {
			case p.kind == pClose || p.kind == pComma:
				space = false
			case prev.kind == pOpen || prev.kind == pUnary:
				space = false
			case p.kind == pOpen && (prev.kind == pOperand || prev.kind == pClose):
				space = false
			}
			if space {
				b.WriteString(" ")
			}
		}
		b.WriteString(p.text)
	}
	return b.String()
}

func (t *Transpiler) exprEx(toks []Token) (string, bool) {
	if len(toks) == 0 {
		t.fail("expression manquante")
	}
	var ps []piece
	hasOp := false
	for i := 0; i < len(toks); i++ {
		tk := toks[i]
		switch tk.Kind {
		case TNum:
			ps = append(ps, piece{tk.Text, pOperand})
		case TStr:
			ps = append(ps, piece{t.str(tk.Text), pOperand})
		case TBrace:
			e, compound := t.brace(tk.Text)
			if compound {
				hasOp = true
				if len(toks) > 1 {
					e = "(" + e + ")"
				}
			}
			ps = append(ps, piece{e, pOperand})
		case TWord:
			if p, n := matchPhrase(toks, i); n > 0 {
				k := pOp
				if p.py == "True" || p.py == "False" || p.py == "None" {
					k = pOperand
				} else {
					hasOp = true
				}
				ps = append(ps, piece{p.py, k})
				i += n - 1
				continue
			}
			ps = append(ps, piece{t.ident(tk.Text), pOperand})
		case TOp:
			txt := tk.Text
			if txt == "=" {
				txt = "=="
			}
			k := pOp
			if txt == "-" || txt == "+" {
				if len(ps) == 0 {
					k = pUnary
				} else {
					pk := ps[len(ps)-1].kind
					if pk == pOp || pk == pOpen || pk == pComma || pk == pUnary {
						k = pUnary
					}
				}
			}
			hasOp = true
			ps = append(ps, piece{txt, k})
		case TOpen:
			ps = append(ps, piece{tk.Text, pOpen})
		case TClose:
			ps = append(ps, piece{tk.Text, pClose})
		case TComma:
			ps = append(ps, piece{tk.Text, pComma})
		}
	}
	return joinPieces(ps), hasOp
}

func (t *Transpiler) expr(toks []Token) string {
	s, _ := t.exprEx(toks)
	return s
}

func (t *Transpiler) checkTarget(toks []Token) {
	if len(toks) == 0 || toks[0].Kind != TWord {
		t.fail("nom de variable attendu")
	}
	if _, n := matchPhrase(toks, 0); n > 0 {
		t.fail(fmt.Sprintf("\"%s\" ne peut pas être un nom de variable", toks[0].Text))
	}
}

func (t *Transpiler) target(toks []Token) string {
	t.checkTarget(toks)
	return t.expr(toks)
}

func (t *Transpiler) assignTarget(toks []Token) string {
	t.checkTarget(toks)
	if len(toks) == 1 {
		return t.defIdent(toks[0].Text)
	}
	return t.expr(toks)
}

func (t *Transpiler) brace(inner string) (string, bool) {
	toks := t.tokenize(strings.TrimSpace(inner))
	if len(toks) == 0 {
		t.fail("accolades vides")
	}
	if toks[0].Kind == TWord && isUpperName(toks[0].Text) {
		return t.precoded(toks[0].Text, splitComma(toks[1:]))
	}
	return t.exprEx(toks)
}

func (t *Transpiler) precoded(name string, args [][]Token) (string, bool) {
	p, ok := precodes[name]
	if !ok {
		t.fail(fmt.Sprintf("instruction inconnue {%s} : les noms en MAJUSCULES sont réservés aux instructions pré-codées", name))
	}
	if len(args) < p.min || (p.max >= 0 && len(args) > p.max) {
		t.fail(fmt.Sprintf("{%s} : nombre d'arguments invalide", name))
	}
	strs := make([]string, len(args))
	for i, a := range args {
		strs[i] = t.expr(a)
	}
	if p.imp != "" {
		t.imports[p.imp] = true
	}
	return p.fn(strs), p.compound
}

type strPart struct {
	lit  bool
	text string
}

func (t *Transpiler) str(raw string) string {
	r := []rune(raw)
	var parts []strPart
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			parts = append(parts, strPart{true, lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch c {
		case '\\':
			if i+1 < len(r) {
				i++
				switch r[i] {
				case 'n':
					lit.WriteRune('\n')
				case 't':
					lit.WriteRune('\t')
				case 'r':
					lit.WriteRune('\r')
				default:
					lit.WriteRune(r[i])
				}
			} else {
				lit.WriteRune('\\')
			}
		case '{':
			j := t.scanBrace(r, i)
			flush()
			e, _ := t.brace(string(r[i+1 : j]))
			parts = append(parts, strPart{false, e})
			i = j
		default:
			lit.WriteRune(c)
		}
	}
	flush()

	if len(parts) == 0 {
		return `""`
	}
	if len(parts) == 1 && parts[0].lit {
		return strconv.Quote(parts[0].text)
	}

	var b strings.Builder
	b.WriteString(`f"`)
	ok := true
	for _, p := range parts {
		if p.lit {
			q := strconv.Quote(p.text)
			q = q[1 : len(q)-1]
			q = strings.ReplaceAll(q, "{", "{{")
			q = strings.ReplaceAll(q, "}", "}}")
			b.WriteString(q)
			continue
		}
		e := p.text
		if strings.Contains(e, "\\") {
			ok = false
			break
		}
		if strings.Contains(e, `"`) {
			if strings.Contains(e, "'") {
				ok = false
				break
			}
			e = strings.ReplaceAll(e, `"`, "'")
		}
		b.WriteString("{" + e + "}")
	}
	if ok {
		b.WriteString(`"`)
		return b.String()
	}

	var cat []string
	for _, p := range parts {
		if p.lit {
			cat = append(cat, strconv.Quote(p.text))
		} else {
			cat = append(cat, "str("+p.text+")")
		}
	}
	return strings.Join(cat, " + ")
}
