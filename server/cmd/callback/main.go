// Command callback runs the Callback server: the API, the Gmail collector's endpoints, the web app, company
// look-ups and daily backups. Settings come from the environment:
//
//	CALLBACK_ORIGIN      the address you open the app at (default http://localhost:8080); passkeys are tied to it
//	CALLBACK_ADDR        where to listen (default :8080)
//	CALLBACK_DATA        folder for the database, logos and backups (default ./data)
//	CALLBACK_SETUP_CODE  asked once, to make the first passkey; printed at start if not set
//	CALLBACK_ENRICH      0 turns off logo and company look-ups
//	CALLBACK_BACKUPS     how many daily backups to keep (default 14, 0 = none)
//	CALLBACK_SCAN_SINCE  how far back Gmail is read (YYYY-MM-DD) until a date is saved in Settings
//
// `callback key` prints a new key for the Gmail collector and exits; `callback demo` fills an empty data folder with
// made-up applications; `callback health` asks the running server if it is up (for container health checks).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/JusJos/callback/internal/api"
	"github.com/JusJos/callback/internal/demo"
	"github.com/JusJos/callback/internal/enrich"
	"github.com/JusJos/callback/internal/store"
	"github.com/JusJos/callback/internal/web"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if len(os.Args) == 2 {
		f, ok := map[string]func() error{"key": newKey, "demo": seedDemo, "health": health}[os.Args[1]]
		if !ok {
			fmt.Fprintln(os.Stderr, "usage: callback [key | demo | health]")
			os.Exit(2)
		}
		if err := f(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(log); err != nil {
		log.Error("stopped", "err", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func run(log *slog.Logger) error {
	origin := strings.TrimRight(env("CALLBACK_ORIGIN", "http://localhost:8080"), "/")
	data := env("CALLBACK_DATA", "data")
	if v := env("CALLBACK_SCAN_SINCE", ""); v != "" {
		if err := store.SetDefaultScanSince(v); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(data, "callback.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	code := env("CALLBACK_SETUP_CODE", "")
	if pk, err := st.Passkeys(ctx); err != nil {
		return err
	} else if len(pk) == 0 && code == "" {
		code, _ = store.NewSecret()
		code = code[:12]
		log.Info("no passkey yet: open the app and use this set-up code", "code", code)
	}

	logos := filepath.Join(data, "logos")
	srv, err := api.New(api.Config{Origin: origin, SetupCode: code, LogoDir: logos, Web: web.FS()}, st, log)
	if err != nil {
		return err
	}

	// Better rules read every kept mail again; a copy of the database is kept first.
	if st.NeedsReread(ctx) {
		go func() {
			dir := filepath.Join(data, "backups")
			if err := os.MkdirAll(dir, 0o700); err == nil {
				name := filepath.Join(dir, "before-reread-"+time.Now().UTC().Format("20060102-150405")+".db")
				if err := st.Backup(ctx, name); err != nil {
					log.Error("backup before reread", "err", err)
					return
				}
			}
			start := time.Now()
			n, err := st.Reread(ctx)
			log.Info("read mails again with the new rules", "mails", n, "took", time.Since(start).Round(time.Millisecond), "err", err)
		}()
	}

	if env("CALLBACK_ENRICH", "1") != "0" {
		go enrich.New(st, logos, log).Run(ctx, 10*time.Minute)
	}
	keep, _ := strconv.Atoi(env("CALLBACK_BACKUPS", "14"))
	if keep > 0 {
		go backups(ctx, st, filepath.Join(data, "backups"), keep, log)
	}

	hs := &http.Server{Addr: env("CALLBACK_ADDR", ":8080"), Handler: srv,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 90 * time.Second, WriteTimeout: 90 * time.Second,
		IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hs.Shutdown(c)
	}()
	log.Info("listening", "addr", hs.Addr, "origin", origin)
	if err := hs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func newKey() error {
	st, err := store.Open(filepath.Join(env("CALLBACK_DATA", "data"), "callback.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	_, key, err := st.NewKey(context.Background(), "Gmail (made on the server)")
	if err != nil {
		return err
	}
	fmt.Println(key)
	return nil
}

// health asks the server on this machine for /health: exit 0 if it answers 200.
func health() error {
	host, port, err := net.SplitHostPort(env("CALLBACK_ADDR", ":8080"))
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Get("http://" + net.JoinHostPort(host, port) + "/health")
	if err != nil {
		return err
	}
	r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("health: %s", r.Status)
	}
	return nil
}

// seedDemo fills an empty data folder with made-up applications.
func seedDemo() error {
	data := env("CALLBACK_DATA", "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(data, "callback.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if err := demo.Seed(context.Background(), st, filepath.Join(data, "logos"), time.Now()); err != nil {
		return err
	}
	fmt.Println("Demo data added. Start the server with CALLBACK_ENRICH=0 so it doesn't look up the made-up companies.")
	return nil
}

// backups copies the database once a day and keeps the newest few.
func backups(ctx context.Context, st *store.Store, dir string, keep int, log *slog.Logger) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Error("backup", "err", err)
		return
	}
	for {
		name := filepath.Join(dir, fmt.Sprintf("callback-%s.db", time.Now().In(store.Zone).Format("2006-01-02")))
		if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
			if err := st.Backup(ctx, name); err != nil {
				log.Error("backup", "err", err)
			} else {
				log.Info("backup", "file", filepath.Base(name))
			}
		}
		old, _ := filepath.Glob(filepath.Join(dir, "callback-*.db"))
		sort.Strings(old)
		for len(old) > keep {
			os.Remove(old[0])
			old = old[1:]
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
