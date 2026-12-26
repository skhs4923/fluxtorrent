package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"fluxtorrent/internal/api"
	"fluxtorrent/internal/config"
	"fluxtorrent/internal/manager"
)

func main() {
	home, _ := os.UserHomeDir()
	defaultBase := filepath.Join(home, ".fluxtorrent")

	addr := flag.String("addr", ":8080", "HTTP listen address")
	baseDir := flag.String("data-dir", defaultBase, "Base directory for downloads and state")
	cfgPath := flag.String("config", "", "Path to config.json (defaults to <data-dir>/config.json)")
	webDir := flag.String("web-dir", "", "Path to built Web PWA dist directory")
	portOverride := flag.Int("torrent-port", 0, "Override BitTorrent listen port")
	flag.Parse()

	configFile := *cfgPath
	if configFile == "" {
		configFile = filepath.Join(*baseDir, "config.json")
	}

	store, err := config.LoadStore(configFile, *baseDir)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *portOverride > 0 {
		_ = store.Update(func(c *config.Config) {
			c.ListenPort = *portOverride
		})
	}

	staticDir := *webDir
	if staticDir == "" {
		for _, candidate := range []string{"../web/dist", "./web/dist", "./dist"} {
			if st, err := os.Stat(candidate); err == nil && st.IsDir() {
				staticDir, _ = filepath.Abs(candidate)
				break
			}
		}
	}

	mgr, err := manager.New(store)
	if err != nil {
		log.Fatalf("start torrent engine: %v", err)
	}

	srv := api.NewServer(mgr, store, staticDir)
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("FluxTorrent engine v%s listening on http://localhost%s (data: %s, web: %s)",
			manager.EngineVersion, *addr, store.Get().DataDir, staticDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("Shutting down FluxTorrent...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	mgr.Close()
}
