package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"ting/server/internal/claw"
)

func main() {
	cfg, err := claw.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := claw.Start(ctx, cfg, log); err != nil {
		log.Error("长连接退出", "err", cfg.Redact(err.Error()))
		os.Exit(1)
	}
	log.Info("已退出")
}
