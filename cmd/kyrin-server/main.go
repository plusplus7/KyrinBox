// Command kyrin-server hosts the ciphertext relay and management console.
package main

import (
	"context"
	"errors"
	"fmt"
	"kyrinbox/internal/auth"
	"kyrinbox/internal/hosting"
	"kyrinbox/internal/qqmark"
	"kyrinbox/internal/relay"
	"kyrinbox/internal/store"
	"kyrinbox/web"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func application(s *store.Store, c hosting.Config, get func(string) string) (http.Handler, error) {
	providers := map[string]auth.Provider{}
	for _, name := range []string{"GOOGLE", "GITHUB", "QQ"} {
		id, secret := get("KYRIN_"+name+"_CLIENT_ID"), get("KYRIN_"+name+"_CLIENT_SECRET")
		if id == "" && secret == "" {
			continue
		}
		if id == "" || secret == "" {
			return nil, errors.New("incomplete OAuth provider configuration")
		}
		if name == "GOOGLE" {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			p, e := auth.Google(ctx, id, secret, c.Origin+"/api/v1/auth/google/callback")
			cancel()
			if e != nil {
				return nil, errors.New("Google provider discovery failed")
			}
			providers["google"] = p
		} else if name == "GITHUB" {
			providers["github"] = auth.GitHub(id, secret, c.Origin+"/api/v1/auth/github/callback")
		} else {
			p, e := auth.QQ(id, secret, c.Origin+"/api/v1/auth/qq/callback")
			if e != nil {
				return nil, errors.New("invalid QQ provider configuration")
			}
			providers["qq"] = p
		}
	}
	s.SetLimits(c.AccountBytes, c.GlobalBytes, c.MaxDevices)
	s.SetActiveSharesPerSource(c.ActiveSharesPerSource)
	s.SetTextLimit(c.TextBytes)
	mux := http.NewServeMux()
	var mark http.Handler
	if _, qq := providers["qq"]; qq {
		if path := get("KYRIN_QQ_LOGIN_IMAGE"); path != "" {
			var err error
			mark, err = qqmark.Load(path)
			if err != nil {
				log.Print("QQ login image unavailable; using the text link")
			}
		}
	}
	if mark != nil {
		mux.Handle(qqmark.Path, mark)
	}
	api := relay.HandlerWithConfig(s, relay.Config{
		Origin: c.Origin, Providers: providers, QQMarkAvailable: mark != nil,
	})
	mux.Handle("/api/", api)
	mux.Handle("/", web.Handler())
	return hosting.Limit(mux, c.Limits, time.Now), nil
}
func run(args []string, get func(string) string) error {
	if len(args) == 1 && args[0] == "version" {
		fmt.Println("kyrin-server protocol-v1")
		return nil
	}
	dbpath := get("KYRIN_DATABASE")
	if dbpath == "" {
		dbpath = "kyrin.sqlite"
	}
	if len(args) > 0 {
		switch args[0] {
		case "backup":
			if len(args) != 2 {
				return errors.New("usage: kyrin-server backup NEW_PATH")
			}
			return store.BackupDatabase(dbpath, args[1])
		case "restore":
			if len(args) != 3 {
				return errors.New("usage: kyrin-server restore BACKUP NEW_DATABASE")
			}
			return store.Restore(args[1], args[2])
		default:
			return errors.New("unknown server command")
		}
	}
	c, e := hosting.Load(get)
	if e != nil {
		return e
	}
	s, e := store.Open(c.Database)
	if e != nil {
		return e
	}
	defer s.Close()
	handler, e := application(s, c, get)
	if e != nil {
		return e
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Addr: c.Listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	go hosting.RunCleanup(ctx, 5*time.Minute, s.Cleanup, func() { log.Print("share cleanup failed") })
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	e = server.ListenAndServe()
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
func main() {
	if e := run(os.Args[1:], os.Getenv); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
