package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

func tokenString(tk Token) string {
	switch tk.Kind {
	case TWord:
		return "MOT(" + tk.Text + ")"
	case TNum:
		return "NOMBRE(" + tk.Text + ")"
	case TStr:
		return "TEXTE(" + strconv.Quote(tk.Text) + ")"
	case TBrace:
		return "INSTR{" + tk.Text + "}"
	case TOp:
		return "OP(" + tk.Text + ")"
	case TOpen:
		return "OUVRE(" + tk.Text + ")"
	case TClose:
		return "FERME(" + tk.Text + ")"
	case TComma:
		return "VIRGULE"
	}
	return "?"
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func printDebugReport(path string, prog *Program, opts Options) {
	base := filepath.Base(path)
	bar := strings.Repeat("═", 64)
	from, to := 1, prog.Total
	if opts.From > 0 {
		from = opts.From
	}
	if opts.To > 0 && opts.To < to {
		to = opts.To
	}
	codeLines := strings.Split(strings.TrimRight(prog.Code, "\n"), "\n")

	fmt.Println(bar)
	fmt.Printf(" DIAMANT DEBUG · %s · lignes %d à %d sur %d\n", base, from, to, prog.Total)
	fmt.Println(bar)

	fmt.Println()
	fmt.Println("[1/5] Source")
	for n := from; n <= to && n <= len(prog.Src); n++ {
		fmt.Printf("  %4d │ %s\n", n, strings.TrimRight(prog.Src[n-1], "\r"))
	}

	fmt.Println()
	fmt.Println("[2/5] Analyse lexicale (jetons)")
	for _, e := range prog.Trace {
		if len(e.Tokens) == 0 {
			fmt.Printf("  ligne %d : (bloc python brut)\n", e.Line)
			continue
		}
		parts := make([]string, len(e.Tokens))
		for i, tk := range e.Tokens {
			parts[i] = tokenString(tk)
		}
		fmt.Printf("  ligne %d : %s\n", e.Line, strings.Join(parts, " "))
	}

	fmt.Println()
	fmt.Println("[3/5] Traduction instruction par instruction")
	for _, e := range prog.Trace {
		fmt.Printf("  ligne %d : %s\n", e.Line, e.Src)
		if e.PyEnd == e.PyStart {
			fmt.Println("      → (aucune ligne Python)")
			continue
		}
		for i := e.PyStart; i < e.PyEnd; i++ {
			idx := prog.PreLines + i
			if idx < len(codeLines) {
				fmt.Printf("      → py %3d │ %s\n", idx+1, clip(codeLines[idx], 110))
			}
		}
	}

	fmt.Println()
	fmt.Println("[4/5] Code Python final")
	if prog.DebugLines > 0 {
		fmt.Printf("  (lignes 1 à %d : instrumentation du debug, masquées)\n", prog.DebugLines)
	}
	for i := prog.DebugLines; i < len(codeLines); i++ {
		tag := ""
		if i < prog.PreLines {
			tag = "   ← aide Diamant"
		} else if i < len(prog.LineMap) && prog.LineMap[i] > 0 {
			tag = fmt.Sprintf("   ← ligne %d", prog.LineMap[i])
		}
		fmt.Printf("  %3d │ %s%s\n", i+1, clip(codeLines[i], 110), tag)
	}

	if len(prog.Warnings) > 0 {
		fmt.Println()
		fmt.Println("Avertissements")
		for _, w := range prog.Warnings {
			fmt.Println("  !", w)
		}
	}

	fmt.Println()
	fmt.Printf("Résumé : %d instruction(s), %d ligne(s) Python utiles (dont %d d'aide), transpilation en %s\n",
		len(prog.Trace), len(codeLines)-prog.DebugLines, prog.PreLines-prog.DebugLines, prog.Elapsed)
	fmt.Println()
}
