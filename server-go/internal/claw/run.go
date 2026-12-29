package claw

import (
	"context"
	"log/slog"
	"sync"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
)

// Start 建立飞书长连接并阻塞到 ctx 取消。校验令牌和加密密钥必须留空，长连接模式不使用它们。
// 若配置了本机对话接口，会同时在 127.0.0.1 上提供 HTTP，供 ting-server 转发网页对话。
func Start(ctx context.Context, cfg Config, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	if cfg.AllowedCount() == 0 {
		log.Warn("未配置允许的 open_id，所有消息都会忽略")
	}
	log.Info("claw 启动", cfg.LogArgs()...)

	model, err := NewModel(cfg)
	if err != nil {
		return err
	}
	mux := newMuxReplier(newFeishuReply(cfg))
	bot := New(ctx, cfg, log, model, mux)
	bot.startScheduler()
	bot.resumePendingDigestRewrites()

	var httpWG sync.WaitGroup
	var httpErr error
	if cfg.HTTPAddr != "" {
		httpWG.Add(1)
		go func() {
			defer httpWG.Done()
			if err := serveHTTP(ctx, cfg, bot, mux, log); err != nil {
				httpErr = err
				log.Error("本机对话接口退出", "err", cfg.Redact(err.Error()))
			}
		}()
	}

	err = runSocket(ctx, cfg, bot)
	bot.Wait()
	httpWG.Wait()
	if err != nil && ctx.Err() != nil {
		err = nil
	}
	if err == nil {
		err = httpErr
	}
	return err
}

func runSocket(ctx context.Context, cfg Config, bot *Bot) error {
	// 长连接不校验这两个字符串，官方要求都传空。
	handler := dispatcher.NewEventDispatcher("", "").
		OnP2MessageReceiveV1(bot.OnMessage).
		OnP2MessageReadV1(func(context.Context, *larkim.P2MessageReadV1) error { return nil })
	client := larkws.NewClient(cfg.FeishuAppID, cfg.FeishuAppSecret,
		larkws.WithEventHandler(handler),
		larkws.WithDomain(cfg.Domain),
		larkws.WithLogLevel(larkLevel(cfg.LogLevel)),
		larkws.WithAutoReconnect(true),
	)
	return client.Start(ctx)
}

func larkLevel(level slog.Level) larkcore.LogLevel {
	switch {
	case level <= slog.LevelDebug:
		return larkcore.LogLevelDebug
	case level <= slog.LevelInfo:
		return larkcore.LogLevelInfo
	case level <= slog.LevelWarn:
		return larkcore.LogLevelWarn
	default:
		return larkcore.LogLevelError
	}
}
