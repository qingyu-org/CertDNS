package app

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const startupLogo = `  ██████╗███████╗██████╗ ████████╗██████╗ ███╗   ██╗███████╗
  ██╔════╝██╔════╝██╔══██╗╚══██╔══╝██╔══██╗████╗  ██║██╔════╝
  ██║     █████╗  ██████╔╝   ██║   ██║  ██║██╔██╗ ██║███████╗
  ██║     ██╔══╝  ██╔══██╗   ██║   ██║  ██║██║╚██╗██║╚════██║
  ╚██████╗███████╗██║  ██║   ██║   ██████╔╝██║ ╚████║███████║
   ╚═════╝╚══════╝╚═╝  ╚═╝   ╚═╝   ╚═════╝ ╚═╝  ╚═══╝╚══════╝`

// PrintStartupBanner writes a concise startup summary after the HTTP server
// starts listening. Errors keep using slog so they remain easy to collect.
func PrintStartupBanner(address, dataDir string) {
	color := stdoutIsTerminal()
	style := func(code, text string) string {
		if !color {
			return text
		}
		return "\x1b[" + code + "m" + text + "\x1b[0m"
	}

	displayAddr := strings.TrimSpace(address)
	if strings.HasPrefix(displayAddr, ":") {
		displayAddr = "127.0.0.1" + displayAddr
	}
	url := displayAddr
	if url != "" && !strings.Contains(url, "://") {
		url = "http://" + url
	}

	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, style("38;5;208", startupLogo))
	fmt.Fprintln(os.Stdout)
	fmt.Fprintf(os.Stdout, "  %s %s  %s\n", style("1", AppName), style("38;5;208", "v"+AppVersion), style("2", "· 清羽证书 · 域名解析与证书自动化"))
	fmt.Fprintln(os.Stdout)
	row := func(label, value string) {
		fmt.Fprintf(os.Stdout, "  %s  %s\n", style("2", fmt.Sprintf("%-7s", label)), value)
	}
	row("Access", url)
	row("Data", dataDir)
	row("Started", time.Now().Format("2006-01-02 15:04:05 MST"))
	fmt.Fprintln(os.Stdout)
	fmt.Fprintf(os.Stdout, "  %s\n\n", style("32", "Ready · press Ctrl+C to stop"))
}

func stdoutIsTerminal() bool {
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
