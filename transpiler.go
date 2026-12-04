package main

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const helperErreur = `def traduire_erreur(e):
    if isinstance(e, ZeroDivisionError):
        return "division par zéro"
    if isinstance(e, FileNotFoundError):
        return "fichier introuvable : " + str(e.filename)
    if isinstance(e, ValueError):
        return "valeur invalide : " + str(e)
    if isinstance(e, IndexError):
        return "position hors de la liste"
    if isinstance(e, KeyError):
        return "clé introuvable : " + str(e)
    if isinstance(e, TypeError):
        return "type invalide : " + str(e)
    return str(e)`

const debugPreTpl = `import sys as _dma_sys, time as _dma_tm, builtins as _dma_bi, atexit as _dma_ax, json as _dma_js, os as _dma_os
_dma_map = __MAP__
_dma_ev = []
_dma_t0 = _dma_tm.perf_counter()
def _dma_line():
    f = _dma_sys._getframe(1)
    while f is not None:
        n = f.f_lineno
        if f.f_code.co_filename == _dma_line.__code__.co_filename and 0 < n <= len(_dma_map) and _dma_map[n - 1] > 0:
            return _dma_map[n - 1]
        f = f.f_back
    return 0
_dma_input = _dma_bi.input
def _dma_in(*a):
    s = _dma_tm.perf_counter()
    try:
        return _dma_input(*a)
    finally:
        _dma_ev.append(["saisie", _dma_line(), _dma_tm.perf_counter() - s])
_dma_bi.input = _dma_in
_dma_sleep = _dma_tm.sleep
def _dma_sl(x):
    s = _dma_tm.perf_counter()
    try:
        _dma_sleep(x)
    finally:
        _dma_ev.append(["attente", _dma_line(), _dma_tm.perf_counter() - s])
_dma_tm.sleep = _dma_sl
def _dma_hook(tp, v, tb):
    x = tb
    l = 0
    while x is not None:
        n = x.tb_lineno
        if x.tb_frame.f_code.co_filename == _dma_line.__code__.co_filename and 0 < n <= len(_dma_map) and _dma_map[n - 1] > 0:
            l = _dma_map[n - 1]
        x = x.tb_next
    _dma_ev.append(["interruption" if tp is KeyboardInterrupt else "erreur", l, tp.__name__])
    _dma_sys.__excepthook__(tp, v, tb)
_dma_sys.excepthook = _dma_hook
def _dma_fin():
    p = _dma_os.environ.get("DIAMANT_TRACE")
    if p:
        try:
            with open(p, "w", encoding="utf-8") as f:
                _dma_js.dump({"evenements": _dma_ev, "actif": _dma_tm.perf_counter() - _dma_t0}, f)
        except Exception:
            pass
_dma_ax.register(_dma_fin)`

var (
	reImport = regexp.MustCompile(`^(import|from)\s+\S`)
	reIntLit = regexp.MustCompile(`^\d+$`)
	reNumLit = regexp.MustCompile(`^\d+(\.\d+)?$`)
	reMinus  = regexp.MustCompile(`^(.+) - (\d+)$`)
	rePlus   = regexp.MustCompile(`^(.+) \+ (\d+)$`)
)

var keywords = []string{
	"afficher", "demander", "mettre", "ajouter", "retirer", "multiplier", "diviser",
	"si", "sinon", "tant", "repeter", "pour", "arreter", "continuer", "passer", "quitter",
	"definir", "retourner", "appeler", "attendre", "essayer", "erreur", "lire", "ecrire",
	"fin", "python",
}

func suggestKeyword(word string) string {
	w := norm(word)
	best := ""
	bestD := 3
	for _, k := range keywords {
		if d := levenshtein(w, k); d < bestD {
			bestD = d
			best = k
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf("tu voulais peut-être écrire \"%s\" ?", best)
}

func plusOne(end string) string {
	if reIntLit.MatchString(end) {
		n, _ := strconv.Atoi(end)
		return strconv.Itoa(n + 1)
	}
	if strings.ContainsAny(end, "<>=!") || strings.Contains(end, " and ") || strings.Contains(end, " or ") || strings.Contains(end, "not ") {
		return "(" + end + ") + 1"
	}
	if m := reMinus.FindStringSubmatch(end); m != nil {
		k, _ := strconv.Atoi(m[2])
		if k == 1 {
			return m[1]
		}
		return m[1] + " - " + strconv.Itoa(k-1)
	}
	if m := rePlus.FindStringSubmatch(end); m != nil {
		k, _ := strconv.Atoi(m[2])
		return m[1] + " + " + strconv.Itoa(k+1)
	}
	return end + " + 1"
}

func rangeBounds(start, end string) string {
	upper := plusOne(end)
	if start == "0" {
		return upper
	}
	return start + ", " + upper
}

type frame struct {
	kind    string
	line    int
	count   int
	hasElse bool
}

type Transpiler struct {
	out         []string
	lineMap     []int
	stack       []frame
	imports     map[string]bool
	userImports []string
	defined     map[string]bool
	dynamic     bool
	opts        Options
	srcLines    []string
	trace       []TraceEntry
	warnings    []string
	total       int
	gap         int
	needErreur  bool
	line        int
}

func Transpile(src string, opts Options) (prog *Program, err error) {
	start := time.Now()
	t := &Transpiler{
		imports: map[string]bool{},
		defined: map[string]bool{},
		opts:    opts,
	}
	defer func() {
		if r := recover(); r != nil {
			if de, ok := r.(*DmaError); ok {
				prog = nil
				err = de
				return
			}
			panic(r)
		}
	}()
	t.run(src)
	prog = t.finish()
	prog.Elapsed = time.Since(start)
	return prog, nil
}

func (t *Transpiler) failHint(msg, hint string) {
	s := ""
	if t.line >= 1 && t.line <= len(t.srcLines) {
		s = strings.TrimRight(t.srcLines[t.line-1], "\r")
	}
	panic(&DmaError{Line: t.line, Msg: msg, Hint: hint, Src: s})
}

func (t *Transpiler) fail(msg string) {
	t.failHint(msg, "")
}

func (t *Transpiler) partial() bool {
	return t.opts.From > 0 || t.opts.To > 0
}

func (t *Transpiler) inRange(n int) bool {
	if t.opts.From > 0 && n < t.opts.From {
		return false
	}
	if t.opts.To > 0 && n > t.opts.To {
		return false
	}
	return true
}

func (t *Transpiler) warn(msg string) {
	t.warnings = append(t.warnings, fmt.Sprintf("ligne %d : %s", t.line, msg))
}

func (t *Transpiler) orphan(msg string) {
	if t.partial() {
		t.warn(msg + " (ignoré)")
		return
	}
	t.fail(msg)
}

func (t *Transpiler) top() *frame {
	return &t.stack[len(t.stack)-1]
}

func (t *Transpiler) push(kind string) {
	t.stack = append(t.stack, frame{kind: kind, line: t.line})
}

func (t *Transpiler) rawEmit(depth int, text string) {
	t.out = append(t.out, strings.Repeat("    ", depth)+text)
	t.lineMap = append(t.lineMap, t.line)
}

func (t *Transpiler) applyGap() {
	if t.gap == 0 {
		return
	}
	if len(t.out) > 0 && !strings.HasSuffix(t.out[len(t.out)-1], ":") {
		existing := 0
		for i := len(t.out) - 1; i >= 0 && strings.TrimSpace(t.out[i]) == ""; i-- {
			existing++
		}
		for k := existing; k < t.gap; k++ {
			t.out = append(t.out, "")
			t.lineMap = append(t.lineMap, t.line)
		}
	}
	t.gap = 0
}

func (t *Transpiler) emit(text string) {
	t.applyGap()
	t.rawEmit(len(t.stack), text)
	if len(t.stack) > 0 {
		t.stack[len(t.stack)-1].count++
	}
}

func (t *Transpiler) inLoop() bool {
	for i := len(t.stack) - 1; i >= 0; i-- {
		if t.stack[i].kind == "boucle" {
			return true
		}
		if t.stack[i].kind == "fonction" {
			return false
		}
	}
	return false
}

func (t *Transpiler) inFunction() bool {
	for i := len(t.stack) - 1; i >= 0; i-- {
		if t.stack[i].kind == "fonction" {
			return true
		}
	}
	return false
}

func (t *Transpiler) fileVar() string {
	name := "fichier"
	for t.defined[name] {
		name += "_"
	}
	return name
}

func normalizeBlank(out []string, lm []int) ([]string, []int) {
	var no []string
	var nl []int
	inDef := false
	lastTop := ""
	i := 0
	for i < len(out) {
		l := out[i]
		if strings.TrimSpace(l) != "" {
			if !strings.HasPrefix(l, " ") {
				inDef = strings.HasPrefix(l, "def ")
				lastTop = l
			}
			no = append(no, l)
			nl = append(nl, lm[i])
			i++
			continue
		}
		j := i
		for j < len(out) && strings.TrimSpace(out[j]) == "" {
			j++
		}
		if j >= len(out) || len(no) == 0 {
			i = j
			continue
		}
		next := out[j]
		want := 1
		if !strings.HasPrefix(next, " ") {
			isImport := strings.HasPrefix(next, "import ") || strings.HasPrefix(next, "from ")
			afterImport := strings.HasPrefix(lastTop, "import ") || strings.HasPrefix(lastTop, "from ")
			if strings.HasPrefix(next, "def ") || inDef || (afterImport && !isImport) {
				want = 2
			}
		}
		for k := 0; k < want; k++ {
			no = append(no, "")
			nl = append(nl, lm[i])
		}
		i = j
	}
	return no, nl
}

func (t *Transpiler) run(src string) {
	t.srcLines = strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	lines := t.srcLines
	t.total = len(lines)
	for t.total > 0 && strings.TrimSpace(lines[t.total-1]) == "" {
		t.total--
	}
	t.line = 1
	if t.partial() {
		t.dynamic = true
		if t.opts.From > t.total {
			t.fail(fmt.Sprintf("la ligne de début (%d) dépasse la fin du fichier (%d lignes)", t.opts.From, t.total))
		}
	}
	for i := 0; i < len(lines); i++ {
		t.line = i + 1
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" {
			if t.gap < 1 {
				t.gap = 1
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		inRange := t.inRange(t.line)
		if norm(trimmed) == "python" {
			i = t.rawBlock(lines, i, inRange)
			continue
		}
		if !inRange {
			continue
		}
		toks := t.tokenize(trimmed)
		if len(toks) == 0 {
			continue
		}
		startPy := len(t.out)
		t.statement(toks)
		t.trace = append(t.trace, TraceEntry{
			Line:    t.line,
			Src:     trimmed,
			Tokens:  toks,
			PyStart: startPy,
			PyEnd:   len(t.out),
		})
	}
	for len(t.stack) > 0 {
		t.line = t.top().line
		if !t.partial() {
			t.fail("bloc ouvert sans 'fin'")
		}
		t.warn("bloc non refermé : fermeture automatique")
		t.closeBlock()
	}
}

func (t *Transpiler) rawBlock(lines []string, start int, emitIt bool) int {
	end := -1
	for j := start + 1; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == "fin" {
			end = j
			break
		}
	}
	if end < 0 {
		t.fail("bloc 'python' sans 'fin'")
	}
	if !emitIt {
		return end
	}
	t.dynamic = true
	startPy := len(t.out)
	body := lines[start+1 : end]
	expanded := make([]string, len(body))
	minIndent := -1
	for k, l := range body {
		l = strings.TrimRight(strings.ReplaceAll(l, "\t", "    "), " \r")
		expanded[k] = l
		if strings.TrimSpace(l) == "" {
			continue
		}
		ind := len(l) - len(strings.TrimLeft(l, " "))
		if minIndent < 0 || ind < minIndent {
			minIndent = ind
		}
	}
	started := false
	for k, l := range expanded {
		t.line = start + 2 + k
		if strings.TrimSpace(l) == "" {
			if started {
				t.rawEmit(len(t.stack), "")
			}
			continue
		}
		code := l[minIndent:]
		if reImport.MatchString(code) && !strings.Contains(code, "(") {
			t.userImports = append(t.userImports, strings.TrimSpace(code))
			continue
		}
		started = true
		t.emit(code)
	}
	t.trace = append(t.trace, TraceEntry{
		Line:    start + 1,
		Src:     "python … fin",
		PyStart: startPy,
		PyEnd:   len(t.out),
	})
	t.line = end + 1
	return end
}

func (t *Transpiler) statement(toks []Token) {
	first := toks[0]
	if first.Kind != TWord {
		t.fail("phrase non reconnue : une instruction doit commencer par un mot-clé")
	}
	rest := toks[1:]
	switch norm(first.Text) {
	case "afficher":
		t.stAfficher(rest)
	case "demander":
		t.stDemander(rest)
	case "mettre":
		t.stMettre(rest)
	case "ajouter":
		t.stAjouter(rest)
	case "retirer":
		t.stRetirer(rest)
	case "multiplier":
		t.stOperation(rest, "par", "*=")
	case "diviser":
		t.stOperation(rest, "par", "/=")
	case "si":
		t.stSi(rest)
	case "sinon":
		t.stSinon(rest)
	case "tant":
		t.stTant(rest)
	case "repeter":
		t.stRepeter(rest)
	case "pour":
		t.stPour(rest)
	case "arreter":
		t.stMot(rest, "break", true)
	case "continuer":
		t.stMot(rest, "continue", true)
	case "passer":
		t.stMot(rest, "pass", false)
	case "quitter":
		t.stMot(rest, "raise SystemExit", false)
	case "definir":
		t.stDefinir(rest)
	case "retourner":
		t.stRetourner(rest)
	case "appeler":
		t.stAppeler(rest)
	case "attendre":
		t.stAttendre(rest)
	case "essayer":
		t.stEssayer(rest)
	case "erreur":
		t.stErreur(rest)
	case "lire":
		t.stLire(rest)
	case "ecrire":
		t.stEcrire(rest)
	case "fin":
		t.stFin(rest)
	default:
		t.failHint(fmt.Sprintf("instruction inconnue \"%s\"", first.Text), suggestKeyword(first.Text))
	}
}

func (t *Transpiler) stAfficher(a []Token) {
	if len(a) == 0 {
		t.fail("afficher : rien à afficher")
	}
	groups := splitComma(a)
	if len(groups) == 1 && len(groups[0]) == 1 && groups[0][0].Kind == TStr && groups[0][0].Text == "" {
		t.emit("print()")
		return
	}
	var parts []string
	for _, g := range groups {
		parts = append(parts, t.expr(g))
	}
	t.emit("print(" + strings.Join(parts, ", ") + ")")
}

func (t *Transpiler) stDemander(a []Token) {
	kind := "texte"
	if len(a) > 0 && a[0].Kind == TWord {
		switch norm(a[0].Text) {
		case "entier", "nombre":
			kind = "entier"
			a = a[1:]
		case "decimal", "reel":
			kind = "decimal"
			a = a[1:]
		case "texte":
			a = a[1:]
		}
	}
	k := findKw(a, "dans", true)
	if k < 1 || k >= len(a)-1 {
		t.fail("syntaxe : demander [entier|decimal|texte] \"question\" dans variable")
	}
	q := t.expr(a[:k])
	v := t.assignTarget(a[k+1:])
	switch kind {
	case "entier":
		t.emit(v + " = input(" + q + ")")
		t.rawEmit(len(t.stack), "while not "+v+".isdigit():")
		t.rawEmit(len(t.stack)+1, v+" = input("+q+")")
		t.rawEmit(len(t.stack), v+" = int("+v+")")
	case "decimal":
		t.emit(v + " = float(input(" + q + "))")
	default:
		t.emit(v + " = input(" + q + ")")
	}
}

func (t *Transpiler) stMettre(a []Token) {
	k := findKw(a, "dans", true)
	if k < 1 || k >= len(a)-1 {
		t.fail("syntaxe : mettre valeur dans variable")
	}
	val := t.expr(a[:k])
	v := t.assignTarget(a[k+1:])
	if strings.HasPrefix(val, v+" + ") && reNumLit.MatchString(val[len(v)+3:]) {
		t.emit(v + " += " + val[len(v)+3:])
		return
	}
	t.emit(v + " = " + val)
}

func isListWords(a []Token) bool {
	return len(a) >= 3 && a[0].Kind == TWord && a[1].Kind == TWord &&
		norm(a[0].Text) == "la" && norm(a[1].Text) == "liste"
}

func (t *Transpiler) excVar() string {
	name := "err"
	for t.defined[name] {
		name += "_"
	}
	return name
}

func (t *Transpiler) stErreur(a []Token) {
	if len(t.stack) == 0 || t.top().kind != "essayer" {
		t.orphan("'erreur' sans 'essayer' correspondant")
		return
	}
	t.gap = 0
	f := t.top()
	if f.hasElse {
		t.fail("un seul bloc 'erreur' par 'essayer'")
	}
	target := ""
	if len(a) > 0 {
		if len(a) == 2 && norm(a[0].Text) == "dans" && a[1].Kind == TWord {
			target = t.defIdent(a[1].Text)
		} else {
			t.fail("syntaxe : erreur  |  erreur dans variable")
		}
	}
	if f.count == 0 {
		t.rawEmit(len(t.stack), "pass")
	}
	if target == "" {
		t.rawEmit(len(t.stack)-1, "except Exception:")
		t.rawEmit(len(t.stack), "pass")
	} else {
		exc := t.excVar()
		t.needErreur = true
		t.rawEmit(len(t.stack)-1, "except Exception as "+exc+":")
		t.rawEmit(len(t.stack), target+" = traduire_erreur("+exc+")")
	}
	f.hasElse = true
	f.count = 1
}

func (t *Transpiler) stAjouter(a []Token) {
	k := findA(a, 1)
	if k < 1 || k >= len(a)-1 {
		t.fail("syntaxe : ajouter valeur à variable  |  ajouter valeur à la liste variable")
	}
	val := t.expr(a[:k])
	rest := a[k+1:]
	if isListWords(rest) {
		t.emit(t.target(rest[2:]) + ".append(" + val + ")")
		return
	}
	t.emit(t.target(rest) + " += " + val)
}

func (t *Transpiler) stRetirer(a []Token) {
	k := findKw(a, "de", false)
	if k < 1 || k >= len(a)-1 {
		t.fail("syntaxe : retirer valeur de variable  |  retirer valeur de la liste variable")
	}
	val := t.expr(a[:k])
	rest := a[k+1:]
	if isListWords(rest) {
		t.emit(t.target(rest[2:]) + ".remove(" + val + ")")
		return
	}
	t.emit(t.target(rest) + " -= " + val)
}

func (t *Transpiler) stOperation(a []Token, kw string, op string) {
	k := findKw(a, kw, false)
	if k < 1 || k >= len(a)-1 {
		t.fail("syntaxe : variable " + kw + " valeur")
	}
	v := t.target(a[:k])
	val := t.expr(a[k+1:])
	t.emit(v + " " + op + " " + val)
}

func (t *Transpiler) cond(a []Token, tail string) string {
	if len(a) > 0 && a[len(a)-1].Kind == TWord && norm(a[len(a)-1].Text) == tail {
		a = a[:len(a)-1]
	}
	if len(a) == 0 {
		t.fail("condition manquante")
	}
	return t.expr(a)
}

func (t *Transpiler) stSi(a []Token) {
	c := t.cond(a, "alors")
	t.emit("if " + c + ":")
	t.push("si")
}

func (t *Transpiler) stSinon(a []Token) {
	if len(t.stack) == 0 || t.top().kind != "si" {
		t.orphan("'sinon' sans 'si' correspondant")
		return
	}
	t.gap = 0
	f := t.top()
	if f.hasElse {
		t.fail("'sinon' après un 'sinon' final")
	}
	if f.count == 0 {
		t.rawEmit(len(t.stack), "pass")
	}
	if len(a) > 0 && norm(a[0].Text) == "si" {
		c := t.cond(a[1:], "alors")
		t.rawEmit(len(t.stack)-1, "elif "+c+":")
	} else {
		if len(a) > 0 {
			t.fail("texte inattendu après 'sinon'")
		}
		t.rawEmit(len(t.stack)-1, "else:")
		f.hasElse = true
	}
	f.count = 0
}

func (t *Transpiler) stTant(a []Token) {
	if len(a) < 2 || norm(a[0].Text) != "que" {
		t.fail("syntaxe : tant que condition")
	}
	c := t.cond(a[1:], "faire")
	t.emit("while " + c + ":")
	t.push("boucle")
}

func (t *Transpiler) stRepeter(a []Token) {
	if len(a) < 2 || a[len(a)-1].Kind != TWord || norm(a[len(a)-1].Text) != "fois" {
		t.fail("syntaxe : répéter nombre fois")
	}
	n := t.expr(a[:len(a)-1])
	t.emit("for _ in range(" + n + "):")
	t.push("boucle")
}

func (t *Transpiler) stPour(a []Token) {
	if len(a) == 0 {
		t.fail("syntaxe : pour chaque variable dans liste  |  pour variable de début à fin")
	}
	if norm(a[0].Text) == "chaque" {
		rest := a[1:]
		if len(rest) < 3 || rest[0].Kind != TWord || norm(rest[1].Text) != "dans" {
			t.fail("syntaxe : pour chaque variable dans liste")
		}
		src := t.expr(rest[2:])
		v := t.assignTarget(rest[:1])
		t.emit("for " + v + " in " + src + ":")
		t.push("boucle")
		return
	}
	if len(a) < 5 || a[0].Kind != TWord || norm(a[1].Text) != "de" {
		t.fail("syntaxe : pour variable de début à fin")
	}
	k := findA(a, 3)
	if k < 3 || k >= len(a)-1 {
		t.fail("syntaxe : pour variable de début à fin")
	}
	start := t.expr(a[2:k])
	end := t.expr(a[k+1:])
	v := t.assignTarget(a[:1])
	t.emit("for " + v + " in range(" + rangeBounds(start, end) + "):")
	t.push("boucle")
}

func (t *Transpiler) stMot(a []Token, code string, needLoop bool) {
	if len(a) > 0 {
		t.fail("texte inattendu après l'instruction")
	}
	if needLoop && !t.inLoop() {
		t.orphan("cette instruction doit être utilisée dans une boucle")
		return
	}
	t.emit(code)
}

func (t *Transpiler) stDefinir(a []Token) {
	if len(a) == 0 || a[0].Kind != TWord {
		t.fail("syntaxe : définir nom [avec param1, param2]")
	}
	name := t.defIdent(a[0].Text)
	var params []string
	if len(a) > 1 {
		if norm(a[1].Text) != "avec" || len(a) == 2 {
			t.fail("syntaxe : définir nom [avec param1, param2]")
		}
		for _, g := range splitComma(a[2:]) {
			if len(g) != 1 || g[0].Kind != TWord {
				t.fail("paramètre invalide")
			}
			params = append(params, t.defIdent(g[0].Text))
		}
	}
	if len(t.stack) == 0 {
		t.gap = 2
	}
	t.emit("def " + name + "(" + strings.Join(params, ", ") + "):")
	t.push("fonction")
}

func (t *Transpiler) stRetourner(a []Token) {
	if !t.inFunction() {
		t.orphan("'retourner' en dehors d'une fonction")
		return
	}
	if len(a) == 0 {
		t.emit("return")
		return
	}
	t.emit("return " + t.expr(a))
}

func (t *Transpiler) stAppeler(a []Token) {
	if len(a) == 0 || a[0].Kind != TWord {
		t.fail("syntaxe : appeler nom [avec arg1, arg2] [dans variable]")
	}
	name := t.ident(a[0].Text)
	rest := a[1:]
	var destToks []Token
	k := findKw(rest, "dans", true)
	if k >= 0 && k == len(rest)-2 {
		destToks = rest[k+1:]
		rest = rest[:k]
	}
	var args []string
	if len(rest) > 0 {
		if norm(rest[0].Text) != "avec" || len(rest) == 1 {
			t.fail("syntaxe : appeler nom [avec arg1, arg2] [dans variable]")
		}
		for _, g := range splitComma(rest[1:]) {
			args = append(args, t.expr(g))
		}
	}
	call := name + "(" + strings.Join(args, ", ") + ")"
	if destToks != nil {
		dest := t.assignTarget(destToks)
		t.emit(dest + " = " + call)
		return
	}
	t.emit(call)
}

func (t *Transpiler) stAttendre(a []Token) {
	if len(a) == 0 {
		t.fail("syntaxe : attendre secondes")
	}
	t.imports["time"] = true
	t.emit("time.sleep(" + t.expr(a) + ")")
}

func (t *Transpiler) stEssayer(a []Token) {
	if len(a) > 0 {
		t.fail("texte inattendu après 'essayer'")
	}
	t.emit("try:")
	t.push("essayer")
}

func (t *Transpiler) stLire(a []Token) {
	if len(a) < 4 || norm(a[0].Text) != "fichier" {
		t.fail("syntaxe : lire fichier \"chemin\" dans variable")
	}
	k := findKw(a, "dans", true)
	if k < 2 || k >= len(a)-1 {
		t.fail("syntaxe : lire fichier \"chemin\" dans variable")
	}
	path := t.expr(a[1:k])
	v := t.assignTarget(a[k+1:])
	f := t.fileVar()
	t.emit("with open(" + path + ", encoding=\"utf-8\") as " + f + ":")
	t.rawEmit(len(t.stack)+1, v+" = "+f+".read()")
}

func (t *Transpiler) stEcrire(a []Token) {
	k := findKw(a, "dans", true)
	if k < 1 || k+2 >= len(a) || norm(a[k+1].Text) != "fichier" {
		t.fail("syntaxe : ecrire valeur dans fichier \"chemin\"")
	}
	val := t.expr(a[:k])
	if !(k == 1 && a[0].Kind == TStr) {
		val = "str(" + val + ")"
	}
	path := t.expr(a[k+2:])
	f := t.fileVar()
	t.emit("with open(" + path + ", \"w\", encoding=\"utf-8\") as " + f + ":")
	t.rawEmit(len(t.stack)+1, f+".write("+val+")")
}

func (t *Transpiler) closeBlock() {
	f := t.top()
	kind := f.kind
	if kind == "essayer" && !f.hasElse {
		if !t.partial() {
			t.fail("'essayer' sans bloc 'erreur'")
		}
		t.warn("'essayer' sans 'erreur' : bloc 'erreur' vide ajouté")
		if f.count == 0 {
			t.rawEmit(len(t.stack), "pass")
		}
		t.rawEmit(len(t.stack)-1, "except Exception:")
		t.rawEmit(len(t.stack), "pass")
		t.stack = t.stack[:len(t.stack)-1]
		return
	}
	if f.count == 0 {
		t.rawEmit(len(t.stack), "pass")
	}
	t.stack = t.stack[:len(t.stack)-1]
	if kind == "fonction" && len(t.stack) == 0 {
		t.gap = 2
	}
}

func (t *Transpiler) stFin(a []Token) {
	if len(a) > 0 {
		t.fail("texte inattendu après 'fin'")
	}
	if len(t.stack) == 0 {
		t.orphan("'fin' sans bloc ouvert")
		return
	}
	t.gap = 0
	t.closeBlock()
}

func (t *Transpiler) finish() *Program {
	imps := map[string]bool{}
	mods := []struct{ key, line string }{
		{"datetime", "import datetime"},
		{"math", "import math"},
		{"random", "import random"},
		{"time", "import time"},
	}
	for _, m := range mods {
		if t.imports[m.key] {
			imps[m.line] = true
		}
	}
	for _, u := range t.userImports {
		imps[u] = true
	}

	var plain, from []string
	for l := range imps {
		if strings.HasPrefix(l, "from ") {
			from = append(from, l)
		} else {
			plain = append(plain, l)
		}
	}
	sort.Strings(plain)
	sort.Strings(from)

	var pre []string
	pre = append(pre, plain...)
	pre = append(pre, from...)
	if len(pre) > 0 {
		pre = append(pre, "", "")
	}
	if t.needErreur {
		pre = append(pre, strings.Split(helperErreur, "\n")...)
		pre = append(pre, "", "")
	}

	all := append(append([]string{}, pre...), t.out...)
	lm := make([]int, len(pre), len(all))
	lm = append(lm, t.lineMap...)
	all, lm = normalizeBlank(all, lm)

	preLines := 0
	for preLines < len(lm) && lm[preLines] == 0 {
		preLines++
	}

	dbgLines := 0
	finalCode := all
	finalMap := lm
	if t.opts.Debug {
		tpl := strings.Split(debugPreTpl, "\n")
		dbgLines = len(tpl)
		finalMap = append(make([]int, dbgLines), lm...)
		nums := make([]string, len(finalMap))
		for i, n := range finalMap {
			nums[i] = strconv.Itoa(n)
		}
		tpl[1] = strings.Replace(tpl[1], "__MAP__", "["+strings.Join(nums, ",")+"]", 1)
		finalCode = append(tpl, all...)
	}

	return &Program{
		Code:       strings.Join(finalCode, "\n") + "\n",
		LineMap:    finalMap,
		PreLines:   dbgLines + preLines,
		DebugLines: dbgLines,
		Trace:      t.trace,
		Warnings:   t.warnings,
		Src:        t.srcLines,
		Total:      t.total,
	}
}
