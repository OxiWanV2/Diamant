package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const maxInline = 24000

var traceMarkers = []string{
	"Traceback (most recent call last):",
	`  File "`,
	"    ",
}

func mightBeTrace(p string) bool {
	for _, m := range traceMarkers {
		if strings.HasPrefix(m, p) || strings.HasPrefix(p, m) {
			return true
		}
	}
	return false
}

func translateErr(line string) string {
	switch {
	case strings.HasPrefix(line, "ZeroDivisionError"):
		return "Erreur : division par zéro"
	case strings.HasPrefix(line, "KeyboardInterrupt"):
		return "Programme interrompu (Ctrl+C)"
	case strings.HasPrefix(line, "EOFError"):
		return "Erreur : la saisie s'est terminée trop tôt"
	case strings.HasPrefix(line, "IndexError"):
		return "Erreur : position hors de la liste"
	case strings.HasPrefix(line, "FileNotFoundError"):
		if idx := strings.Index(line, "directory: "); idx >= 0 {
			return "Erreur : fichier introuvable : " + line[idx+len("directory: "):]
		}
		return "Erreur : fichier introuvable"
	}
	return line
}

func findPython() (string, []string, error) {
	if custom := os.Getenv("DIAMANT_PYTHON"); custom != "" {
		if p, err := exec.LookPath(custom); err == nil {
			return p, nil, nil
		}
	}
	if runtime.GOOS == "windows" {
		if p, err := exec.LookPath("py"); err == nil {
			return p, []string{"-3"}, nil
		}
		for _, c := range []string{"python", "python3"} {
			if p, err := exec.LookPath(c); err == nil {
				return p, nil, nil
			}
		}
	} else {
		for _, c := range []string{"python3", "python"} {
			if p, err := exec.LookPath(c); err == nil {
				return p, nil, nil
			}
		}
	}
	return "", nil, errors.New("Python introuvable dans le PATH (ou définis DIAMANT_PYTHON)")
}

type traceData struct {
	Events [][]interface{} `json:"evenements"`
	Active float64         `json:"actif"`
}

func lineLabel(n int) string {
	if n <= 0 {
		return "?"
	}
	return strconv.Itoa(n)
}

func roundMs(d time.Duration) time.Duration {
	return d.Round(time.Millisecond)
}

func printTraceReport(path string, total time.Duration, code int) {
	fmt.Println()
	fmt.Println("  ──────── fin de la sortie ────────")
	fmt.Printf("  code de sortie : %d\n", code)

	var td traceData
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || json.Unmarshal(data, &td) != nil {
		fmt.Printf("  durée totale  : %s\n", roundMs(total))
		fmt.Println("  (pas de rapport d'attente : le programme a été arrêté brutalement)")
		return
	}

	fmt.Println()
	fmt.Println("  ──────── pauses et interruptions ────────")
	var waits time.Duration
	found := false
	for _, ev := range td.Events {
		if len(ev) < 3 {
			continue
		}
		kind, _ := ev[0].(string)
		ln, _ := ev[1].(float64)
		switch kind {
		case "saisie", "attente":
			secs, _ := ev[2].(float64)
			d := time.Duration(secs * float64(time.Second))
			waits += d
			label := "saisie utilisateur"
			if kind == "attente" {
				label = "pause (attendre)"
			}
			fmt.Printf("  ligne %s · %s : %s\n", lineLabel(int(ln)), label, roundMs(d))
			found = true
		case "interruption":
			fmt.Printf("  ligne %s · interruption par l'utilisateur (Ctrl+C)\n", lineLabel(int(ln)))
			found = true
		case "erreur":
			name, _ := ev[2].(string)
			fmt.Printf("  ligne %s · erreur Python %s\n", lineLabel(int(ln)), name)
			found = true
		}
	}
	if !found {
		fmt.Println("  aucune pause ni interruption")
	}

	active := time.Duration(td.Active * float64(time.Second))
	compute := active - waits
	if compute < 0 {
		compute = 0
	}
	startup := total - active
	if startup < 0 {
		startup = 0
	}
	fmt.Println()
	fmt.Println("  ──────── durées ────────")
	fmt.Printf("  démarrage de Python       : %s\n", roundMs(startup))
	fmt.Printf("  attentes (saisies/pauses) : %s\n", roundMs(waits))
	fmt.Printf("  calcul du programme       : %s\n", roundMs(compute))
	fmt.Printf("  total mesuré              : %s\n", roundMs(total))
}

func runPython(prog *Program, name string, scriptArgs []string, dbg bool) int {
	py, pre, err := findPython()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		return 127
	}

	flags := []string{"-B", "-X", "utf8"}
	args := append([]string{}, pre...)
	args = append(args, flags...)

	tmp := ""
	mode := ""
	if len(prog.Code) <= maxInline {
		args = append(args, "-c", prog.Code)
		mode = fmt.Sprintf("python -c (%d octets)", len(prog.Code))
	} else {
		f, ferr := os.CreateTemp("", "diamant-*.py")
		if ferr != nil {
			fmt.Fprintln(os.Stderr, "Erreur :", ferr)
			return 1
		}
		if _, werr := f.WriteString(prog.Code); werr != nil {
			f.Close()
			os.Remove(f.Name())
			fmt.Fprintln(os.Stderr, "Erreur :", werr)
			return 1
		}
		f.Close()
		tmp = f.Name()
		defer os.Remove(tmp)
		args = append(args, tmp)
		mode = fmt.Sprintf("fichier temporaire %s (%d octets)", tmp, len(prog.Code))
	}
	args = append(args, scriptArgs...)

	traceFile := ""
	if dbg {
		tf, terr := os.CreateTemp("", "diamant-trace-*.json")
		if terr == nil {
			tf.Close()
			traceFile = tf.Name()
			defer os.Remove(traceFile)
		}
	}

	pattern := `File "(<string>`
	if tmp != "" {
		pattern += "|" + regexp.QuoteMeta(tmp)
	}
	pattern += `)", line (\d+)`
	re := regexp.MustCompile(pattern)

	env := append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	if traceFile != "" {
		env = append(env, "DIAMANT_TRACE="+traceFile)
	}

	cmd := exec.Command(py, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Env = env
	stderr, err := cmd.StderrPipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		return 1
	}

	signal.Notify(make(chan os.Signal, 1), os.Interrupt)

	if dbg {
		fmt.Println("[5/5] Exécution")
		fmt.Printf("  interpréteur : %s\n", py)
		fmt.Printf("  options      : %s\n", strings.Join(append(append([]string{}, pre...), flags...), " "))
		fmt.Printf("  mode         : %s\n", mode)
		fmt.Println("  ──────── sortie du programme ────────")
	}

	begin := time.Now()
	if serr := cmd.Start(); serr != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", serr)
		return 1
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		reader := bufio.NewReader(stderr)
		buf := make([]byte, 4096)
		pending := ""
		skipping := false

		handle := func(line string) {
			if re.MatchString(line) {
				line = re.ReplaceAllStringFunc(line, func(s string) string {
					sub := re.FindStringSubmatch(s)
					n, _ := strconv.Atoi(sub[2])
					if n >= 1 && n <= len(prog.LineMap) && prog.LineMap[n-1] > 0 {
						return fmt.Sprintf(`Fichier "%s", ligne %d`, name, prog.LineMap[n-1])
					}
					return s
				})
				line = strings.Replace(line, "in <module>", "dans <programme>", 1)
				skipping = true
				fmt.Fprintln(os.Stderr, line)
				return
			}
			if skipping && strings.HasPrefix(line, "    ") {
				return
			}
			skipping = false
			if line == "Traceback (most recent call last):" {
				line = "Erreur d'exécution (appel le plus récent en dernier) :"
			} else {
				line = translateErr(line)
			}
			fmt.Fprintln(os.Stderr, line)
		}

		for {
			n, rerr := reader.Read(buf)
			if n > 0 {
				pending += string(buf[:n])
				for {
					idx := strings.IndexByte(pending, '\n')
					if idx < 0 {
						break
					}
					line := strings.TrimSuffix(pending[:idx], "\r")
					pending = pending[idx+1:]
					handle(line)
				}
				if pending != "" && !mightBeTrace(pending) {
					fmt.Fprint(os.Stderr, pending)
					pending = ""
				}
			}
			if rerr != nil {
				break
			}
		}
		if pending != "" {
			fmt.Fprint(os.Stderr, pending)
		}
	}()

	<-done
	waitErr := cmd.Wait()
	total := time.Since(begin)

	code := 0
	if waitErr != nil {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			code = ee.ExitCode()
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
				code = 128 + int(ws.Signal())
			}
		} else {
			fmt.Fprintln(os.Stderr, "Erreur :", waitErr)
			code = 1
		}
	}

	if dbg {
		if traceFile != "" {
			printTraceReport(traceFile, total, code)
		} else {
			fmt.Println()
			fmt.Println("  ──────── fin de la sortie ────────")
			fmt.Printf("  code de sortie : %d\n", code)
			fmt.Printf("  total mesuré   : %s\n", roundMs(total))
		}
	}
	return code
}
