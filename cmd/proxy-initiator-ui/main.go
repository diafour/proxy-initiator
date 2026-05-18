package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"fyne.io/systray"

	"proxy-initiator/pkg/config"
	"proxy-initiator/pkg/runner"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "c", "", "path to YAML config file")
	flag.StringVar(&configPath, "config", "", "path to YAML config file")
	flag.Parse()

	if configPath == "" {
		fmt.Fprintf(os.Stderr, "error: -c / --config is required\nUsage: %s -c config.yaml\n", os.Args[0])
		os.Exit(1)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("config %s error: %v", configPath, err)
	}

	r := runner.New()
	r.Start(cfg.Listeners)

	app := &trayApp{r: r, configPath: configPath}
	systray.Run(app.onReady, app.onExit)
}

type trayApp struct {
	r          *runner.Runner
	configPath string

	mu          sync.Mutex
	statusItems []*systray.MenuItem
}

func (a *trayApp) onReady() {
	systray.SetIcon(makeIcon())
	systray.SetTooltip("proxy-initiator")

	for _, s := range a.r.Statuses() {
		item := systray.AddMenuItem(formatStatus(s), s.Listen)
		item.Disable()
		a.statusItems = append(a.statusItems, item)
	}

	systray.AddSeparator()
	mReload := systray.AddMenuItem("Перечитать конфиг", "")
	mQuit := systray.AddMenuItem("Выход", "")

	go a.loop(mReload, mQuit)
}

func (a *trayApp) onExit() {
	a.r.Stop()
}

func (a *trayApp) loop(mReload, mQuit *systray.MenuItem) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.syncMenu(a.r.Statuses())
		case <-mReload.ClickedCh:
			a.reload()
		case <-mQuit.ClickedCh:
			systray.Quit()
			return
		}
	}
}

func (a *trayApp) reload() {
	cfg, err := config.Load(a.configPath)
	if err != nil {
		log.Printf("reload failed: %v", err)
		return
	}
	a.r.Reload(cfg.Listeners)
	a.syncMenu(a.r.Statuses())
	log.Println("config reloaded")
}

// syncMenu reconciles the tray status items with current statuses.
// New items beyond the original count are appended at the end of the menu
// (systray limitation: items cannot be inserted or removed after creation).
func (a *trayApp) syncMenu(statuses []runner.Status) {
	a.mu.Lock()
	defer a.mu.Unlock()

	for i, s := range statuses {
		if i < len(a.statusItems) {
			a.statusItems[i].SetTitle(formatStatus(s))
			a.statusItems[i].SetTooltip(s.Listen)
			a.statusItems[i].Show()
		} else {
			item := systray.AddMenuItem(formatStatus(s), s.Listen)
			item.Disable()
			a.statusItems = append(a.statusItems, item)
		}
	}
	for i := len(statuses); i < len(a.statusItems); i++ {
		a.statusItems[i].Hide()
	}
}

func formatStatus(s runner.Status) string {
	state := "inactive"
	if s.Running {
		state = "running"
	}
	return fmt.Sprintf("%s: %s", s.Name, state)
}
