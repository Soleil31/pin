// Package main is the entry point of the slim thesis bot.
// It wires: config → pg pool → repository → gemini + pinterest clients →
// service → Telegram handler + HTTP callback handler → watchdog goroutine.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-telegram/bot"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"

	"thesis/internal/config"
	"thesis/internal/handler"
	"thesis/internal/repository"
	"thesis/internal/service"
	"thesis/pkg/gemini"
	pinterestclient "thesis/pkg/pinterest/client"
)

func main() {
	_ = godotenv.Load()

	logger := logrus.New()
	logger.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

	cfg, err := config.Load()
	if err != nil {
		logger.Fatal(err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.PGDSN)
	if err != nil {
		logger.Fatalf("pgx pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Fatalf("pg ping: %v", err)
	}
	logger.Info("connected to postgres")

	repo := repository.New(pool, logger)

	gem := gemini.New(
		cfg.GeminiAPIKey,
		gemini.WithProxyURL(cfg.GeminiProxyURL),
		gemini.WithTimeout(2*time.Minute),
	)

	pin := pinterestclient.New()

	tg, err := bot.New(cfg.BotToken)
	if err != nil {
		logger.Fatalf("telegram bot: %v", err)
	}

	svc := service.New(service.Config{
		PinterestClientID:     cfg.PinterestClientID,
		PinterestClientSecret: cfg.PinterestClientSecret,
		PinterestRedirectURL:  cfg.PinterestRedirectURL,
		PinterestScope:        cfg.PinterestScope,
		BotUsername:           cfg.BotUsername,
		NanobananaURL:         cfg.NanobananaURL,
		NanobananaToken:       cfg.NanobananaToken,
		KieCallbackURL:        cfg.KieCallbackURL,
	}, logger, repo, gem, pin, tg)

	h := handler.New(svc, logger)
	h.Register(tg)

	httpH := handler.NewHTTP(svc, logger)
	httpSrv := &http.Server{
		Addr:              fmt.Sprintf("%s:%s", cfg.HTTPHost, cfg.HTTPPort),
		Handler:           httpH.Mux(),
		ReadHeaderTimeout: 15 * time.Second,
	}

	// Run HTTP server, Telegram long-polling, and the watchdog loop in parallel.
	go func() {
		logger.Infof("http listening on %s", httpSrv.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Errorf("http server: %v", err)
		}
	}()

	go svc.RunWatchdogLoop(ctx)

	go func() {
		logger.Info("telegram long-polling started")
		tg.Start(ctx)
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = httpSrv.Shutdown(shutdownCtx)

	os.Exit(0)
}
