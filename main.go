package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const version = "0.2.0"

func usage() {
	fmt.Fprintln(os.Stderr, "Diamant "+version)
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Utilisation :")
	fmt.Fprintln(os.Stderr, "  diamant fichier.dma [arguments]")
	fmt.Fprintln(os.Stderr, "  diamant debug fichier.dma [--ligne-N | --ligne-A-B] [arguments]")
	fmt.Fprintln(os.Stderr, "  diamant build fichier.dma [-o sortie.py]")
	fmt.Fprintln(os.Stderr, "  diamant check fichier.dma")
	fmt.Fprintln(os.Stderr, "  diamant version")
}

func printError(path string, err error) {
	fmt.Fprintf(os.Stderr, "Erreur dans %s, %v\n", filepath.Base(path), err)
	var de *DmaError
	if errors.As(err, &de) {
		if strings.TrimSpace(de.Src) != "" {
			fmt.Fprintf(os.Stderr, "  %4d │ %s\n", de.Line, strings.TrimSpace(de.Src))
		}
		if de.Hint != "" {
			fmt.Fprintln(os.Stderr, "  Aide :", de.Hint)
		}
	}
}

func load(path string, opts Options) (*Program, int) {
	if !strings.HasSuffix(strings.ToLower(path), ".dma") {
		fmt.Fprintln(os.Stderr, "Erreur : le fichier doit avoir l'extension .dma")
		return nil, 2
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Erreur : %v\n", err)
		return nil, 2
	}
	src := strings.TrimPrefix(string(data), "\ufeff")
	prog, err := Transpile(src, opts)
	if err != nil {
		printError(path, err)
		return nil, 1
	}
	return prog, 0
}

func cmdRun(path string, scriptArgs []string) int {
	prog, code := load(path, Options{})
	if prog == nil {
		return code
	}
	return runPython(prog, filepath.Base(path), scriptArgs, false)
}

func parseRange(a string) (int, int, error) {
	bad := fmt.Errorf("option invalide %q : utilise --ligne-5 ou --ligne-4-8", a)
	parts := strings.Split(strings.TrimPrefix(a, "--ligne-"), "-")
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			return 0, 0, bad
		}
		nums[i] = n
	}
	switch len(nums) {
	case 1:
		return 1, nums[0], nil
	case 2:
		if nums[1] < nums[0] {
			return 0, 0, bad
		}
		return nums[0], nums[1], nil
	}
	return 0, 0, bad
}

func cmdDebug(args []string) int {
	path := ""
	opts := Options{Debug: true}
	var scriptArgs []string
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--ligne-"):
			from, to, err := parseRange(a)
			if err != nil {
				fmt.Fprintln(os.Stderr, "Erreur :", err)
				return 2
			}
			opts.From, opts.To = from, to
		case path == "":
			path = a
		default:
			scriptArgs = append(scriptArgs, a)
		}
	}
	if path == "" {
		usage()
		return 2
	}
	prog, code := load(path, opts)
	if prog == nil {
		return code
	}
	printDebugReport(path, prog, opts)
	return runPython(prog, filepath.Base(path), scriptArgs, true)
}

func cmdBuild(args []string) int {
	if len(args) < 1 {
		usage()
		return 2
	}
	path := args[0]
	out := strings.TrimSuffix(path, filepath.Ext(path)) + ".py"
	for i := 1; i < len(args); i++ {
		if args[i] == "-o" && i+1 < len(args) {
			out = args[i+1]
			i++
		}
	}
	prog, code := load(path, Options{})
	if prog == nil {
		return code
	}
	if err := os.WriteFile(out, []byte(prog.Code), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "Erreur : %v\n", err)
		return 1
	}
	fmt.Println("Généré :", out)
	return 0
}

func cmdCheck(path string) int {
	prog, code := load(path, Options{})
	if prog == nil {
		return code
	}
	fmt.Println("OK :", filepath.Base(path))
	return 0
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Println("diamant " + version)
	case "help", "--help", "-h":
		usage()
	case "debug":
		os.Exit(cmdDebug(args[1:]))
	case "build":
		os.Exit(cmdBuild(args[1:]))
	case "check":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		os.Exit(cmdCheck(args[1]))
	case "run":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		os.Exit(cmdRun(args[1], args[2:]))
	default:
		if strings.HasSuffix(strings.ToLower(args[0]), ".dma") {
			os.Exit(cmdRun(args[0], args[1:]))
		}
		usage()
		os.Exit(2)
	}
}
