package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/evan-1777/wolves_blog/internal/auth"
	"github.com/evan-1777/wolves_blog/internal/config"
	"github.com/evan-1777/wolves_blog/internal/media"
	"github.com/evan-1777/wolves_blog/internal/portal"
	"github.com/evan-1777/wolves_blog/internal/posts"
	"github.com/evan-1777/wolves_blog/internal/search"
	"github.com/evan-1777/wolves_blog/internal/store"
	"github.com/evan-1777/wolves_blog/internal/web"
	webassets "github.com/evan-1777/wolves_blog/web"
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatal(err)
	}

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	authSvc := auth.New(st, auth.Options{
		SiteURL:        cfg.SiteURL,
		CookieSecure:   cfg.CookieSecure,
		TrustedProxies: cfg.TrustedProxies,
	})
	if err := authSvc.EnsureInitialOwner(context.Background(), cfg.AdminUser, cfg.AdminPass); err != nil {
		log.Fatal(err)
	}

	mediaSvc := media.New(st, authSvc.Now)
	postsSvc := posts.New(st, authSvc, posts.DefaultUnlockTTL)
	portalSvc := portal.New(st, authSvc.Now)
	searchSvc := search.New(st)
	if err := searchSvc.EnsureBackfilled(context.Background()); err != nil {
		log.Fatal(err)
	}
	postsSvc.SetSearchSyncHook(searchSvc.SyncDocTx)
	portalSvc.SetSearchSyncHook(searchSvc.SyncDocTx)
	mediaSvc.SetExtraPublicChecker(portalSvc.IsExtraPublic)

	handler, err := web.NewHandler(cfg, st, authSvc, mediaSvc, postsSvc, portalSvc, searchSvc, webassets.Assets)
	if err != nil {
		log.Fatal(err)
	}

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("wolves_blog listening on %s", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatal(err)
		}
	case <-sigCtx.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("graceful shutdown failed: %v", err)
			os.Exit(1)
		}
	}
}
