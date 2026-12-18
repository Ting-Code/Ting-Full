package claw

import (
	"context"
	"log/slog"

	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
)

// Start 建立飞书长连接并阻塞到 ctx 取消。校验令牌和加密密钥必须留空，长连接模式不使用它们。
func Start(ctx context.Context, cfg Config, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	if cfg.OwnerOpenID == "" {
		log.Warn("未配置 FEISHU_OWNER_OPEN_ID，所有消息都会忽略")
	}
	log.Info("claw 启动", cfg.LogArgs()...)

	model, err := NewModel(cfg)
	if err != nil {
		return err
	}
	bot := New(ctx, cfg, log, model, newFeishuReply(cfg))
	err = runSocket(ctx, cfg, bot)
	bot.Wait()
	if err != nil && ctx.Err() != nil {
		return nil
	}
	return err
}

func runSocket(ctx context.Context, cfg Config, bot *Bot) error {
	// 长连接不校验这两个字符串，官方要求都传空。
	handler := dispatcher.NewEventDispatcher("", "").OnP2MessageReceiveV1(bot.OnMessage)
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
