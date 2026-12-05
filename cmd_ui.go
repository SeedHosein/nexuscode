package main

// UI surface commands (four-UI model): tui + fullscreen tui are built-in
// defaults; web and gui are installed/uninstalled via installui/uninstallui
// and launched via `nexuscode web` / `nexuscode gui`.

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/SeedHosein/nexuscode/internal/app"
	"github.com/SeedHosein/nexuscode/internal/server"
	"github.com/SeedHosein/nexuscode/internal/ui"
)

func uiManager(a *app.App) *ui.Manager {
	bin, _ := os.Executable()
	return ui.NewManager(a.Root, bin, app.Version)
}

func cmdInstallUI(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	kinds, err := ui.KindList(args)
	if err != nil {
		return fail(err)
	}
	m := uiManager(a)
	for _, k := range kinds {
		in, err := m.Install(k)
		if err != nil {
			return fail(err)
		}
		fmt.Printf("installed %s UI v%s (assets: %s)\n", k, in.Version, in.Entry)
		if in.Launcher != "" {
			fmt.Printf("  desktop launcher: %s\n", in.Launcher)
		}
		switch k {
		case ui.Web:
			fmt.Println("  launch: nexuscode web   — serves the API + dashboard and opens your browser")
		case ui.GUI:
			fmt.Println("  launch: nexuscode gui   — opens the dashboard in a native app window (Chromium-family) with a server behind it")
		}
	}
	fmt.Println("(tui and fullscreen tui are built-in defaults: nexuscode tui [--fullscreen])")
	return 0
}

func cmdUninstallUI(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	kinds, err := ui.KindList(args)
	if err != nil {
		return fail(err)
	}
	m := uiManager(a)
	for _, k := range kinds {
		if err := m.Uninstall(k); err != nil {
			return fail(err)
		}
		fmt.Printf("uninstalled %s UI — assets, launcher and state marker removed (no trace left)\n", k)
	}
	return 0
}

func cmdUIStatus(args []string) int {
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	fmt.Print(uiManager(a).Status())
	return 0
}

// pickFreePort asks the kernel for an ephemeral port.
func pickFreePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func cmdWeb(args []string) int {
	fs := flag.NewFlagSet("web", flag.ContinueOnError)
	port := fs.Int("port", 0, "listen port (default: a free ephemeral port)")
	host := fs.String("hostname", "127.0.0.1", "bind hostname")
	cors := fs.Bool("cors", false, "enable CORS headers")
	open := fs.Bool("open", true, "open the default browser after startup")
	noOpen := fs.Bool("no-browser", false, "alias of --open=false")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	if *noOpen {
		*open = false
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	m := uiManager(a)
	if _, ok := m.State(ui.Web); !ok {
		return fail(fmt.Errorf("the web UI is not installed here — run: nexuscode installui web"))
	}
	if *port == 0 {
		*port, _ = pickFreePort()
	}
	srv := server.New(a, *port, *host, *cors, false)
	url := "http://" + srv.Addr() + "/"
	fmt.Printf("nexuscode web UI on %s (Ctrl+C to stop)\n", url)
	if *open {
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = ui.OpenURL(url)
		}()
	}
	if err := srv.ListenAndServe(); err != nil {
		return fail(err)
	}
	return 0
}

func cmdGUI(args []string) int {
	fs := flag.NewFlagSet("gui", flag.ContinueOnError)
	port := fs.Int("port", 0, "listen port (default: a free ephemeral port)")
	host := fs.String("hostname", "127.0.0.1", "bind hostname")
	noBrowser := fs.Bool("no-browser", false, "serve headless without launching the app window")
	if err := fs.Parse(args); err != nil {
		return fail(err)
	}
	a, err := loadApp()
	if err != nil {
		return fail(err)
	}
	m := uiManager(a)
	if _, ok := m.State(ui.GUI); !ok {
		return fail(fmt.Errorf("the GUI is not installed here — run: nexuscode installui gui"))
	}
	if *port == 0 {
		*port, _ = pickFreePort()
	}
	srv := server.New(a, *port, *host, false, false)
	url := "http://" + srv.Addr() + "/"
	fmt.Printf("nexuscode GUI backend on %s\n", url)

	browser := ui.FindAppBrowser()
	if *noBrowser || browser == "" {
		if browser == "" && !*noBrowser {
			fmt.Println("no Chromium-family browser found — opening the default browser instead (GUI needs Chrome/Edge/Chromium for the native window)")
			go func() {
				time.Sleep(400 * time.Millisecond)
				_ = ui.OpenURL(url)
			}()
		}
		if err := srv.ListenAndServe(); err != nil {
			return fail(err)
		}
		return 0
	}
	profile := a.Hidden + "/ui/gui-profile"
	_ = os.MkdirAll(profile, 0o755)
	cmd, err := ui.LaunchAppWindow(browser, url, profile)
	if err != nil {
		return fail(err)
	}
	fmt.Printf("app window: %s (isolated profile %s)\n", strings.TrimSuffix(browser, " "), profile)
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			fmt.Fprintln(os.Stderr, "server:", err)
			os.Exit(1)
		}
	}()
	// closing the app window stops the backend
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() { <-sig; os.Exit(0) }()
	_ = cmd.Run()
	fmt.Println("app window closed; backend stopped")
	return 0
}
