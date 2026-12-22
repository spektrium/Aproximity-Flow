package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"aproximity.dev/flow/internal/platform/buildinfo"
)

type palette struct {
	enabled bool
	ascii   bool
}

func detectPalette(out io.Writer) palette {
	return palette{enabled: colorEnabled(out), ascii: asciiOnly()}
}

func colorEnabled(out io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("AFLOW_RUNNER_NO_COLOR") != "" {
		return false
	}
	if strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	file, ok := out.(*os.File)
	if !ok {
		return false
	}
	return fileIsTerminal(file)
}

func asciiOnly() bool {
	if os.Getenv("AFLOW_RUNNER_ASCII") != "" {
		return true
	}
	term := os.Getenv("TERM")
	if term == "" || strings.EqualFold(term, "dumb") {
		return true
	}
	lang := strings.ToLower(os.Getenv("LC_ALL") + " " + os.Getenv("LC_CTYPE") + " " + os.Getenv("LANG"))
	return !strings.Contains(lang, "utf-8") && !strings.Contains(lang, "utf8")
}

func stdoutTerminal() bool {
	return fileIsTerminal(os.Stdout)
}

func stderrTerminal() bool {
	return fileIsTerminal(os.Stderr)
}

func (p palette) paint(code, text string) string {
	if !p.enabled || text == "" {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

func (p palette) success(text string) string { return p.paint("32", text) }
func (p palette) warn(text string) string    { return p.paint("33", text) }
func (p palette) fail(text string) string    { return p.paint("31", text) }
func (p palette) info(text string) string    { return p.paint("36", text) }
func (p palette) dim(text string) string     { return p.paint("2", text) }

func banner(version string) string {
	if version == "" {
		version = buildinfo.Version
	}
	return fmt.Sprintf(`     /\     APROXIMITY
    /  \    F L O W
   / /\ \   Runner
  /_/  \_\  v%s
`, version)
}

func writeBanner(out io.Writer) {
	if !fileIsTerminalWriter(out) {
		return
	}
	fmt.Fprint(out, banner(buildinfo.Version))
}

func fileIsTerminalWriter(out io.Writer) bool {
	file, ok := out.(*os.File)
	return ok && fileIsTerminal(file)
}

func statusWord(p palette, status string) string {
	switch status {
	case "PASS":
		return p.success(status)
	case "WARN":
		return p.warn(status)
	case "FAIL":
		return p.fail(status)
	case "SKIP":
		return p.dim(status)
	default:
		return status
	}
}
