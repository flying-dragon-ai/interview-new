// interview-server：原生 Go + 静态编译 SQLite 的单二进制后端。
// 零外部中间件、零 ORM；前端静态资源与 SQL 迁移全部 embed。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"interview/backend/internal/config"
	"interview/backend/internal/db"
	"interview/backend/internal/hot"
	"interview/backend/internal/httpapi"
	"interview/backend/internal/llm"
	"interview/backend/internal/llmroute"
	"interview/backend/internal/realtime"
	"interview/backend/internal/store"
	"interview/backend/internal/webui"
	"interview/backend/internal/writer"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cfg := config.NewStore("")
	getenv := func(key string) string { return cfg.Load().Get(key) }

	dsn := strings.TrimSpace(getenv("DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(getenv("POSTGRES_URL"))
	}
	if dsn == "" {
		log.Error("DATABASE_URL 未配置（PostgreSQL 连接串）")
		os.Exit(1)
	}
	readPool := 0
	if v := strings.TrimSpace(getenv("READ_POOL_SIZE")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			readPool = n
		}
	}
	database, err := db.Open(dsn, db.Options{ReadPoolSize: readPool})
	if err != nil {
		log.Error("数据库初始化失败", "error", err)
		os.Exit(1)
	}

	w := writer.New(database, log)
	w.Start()
	st := store.New(database, w)
	quota := hot.NewQuota(database, w)
	if err := quota.Load(context.Background()); err != nil {
		log.Error("额度快照恢复失败", "error", err)
		os.Exit(1)
	}

	llmClient := llm.NewClient(getenv)
	server := &httpapi.Server{
		Config:   cfg,
		DB:       database,
		Store:    st,
		Writer:   w,
		Limiter:  hot.NewLimiter(),
		Quota:    quota,
		LLM:      llmClient,
		Route:    llmroute.NewService(llmClient),
		Realtime: realtime.NewProxy(getenv),
		WebUI:    webui.Handler(),
	}

	addr := strings.TrimSpace(getenv("LISTEN_ADDR"))
	if addr == "" {
		addr = ":3000"
	}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		// ReadTimeout 覆盖整个请求体读取：没有它，慢速上传可以无限占住连接。
		// 32MB 请求体上限（httpx.ReadBodyJSON）在 60s 内传完绰绰有余。
		ReadTimeout: 60 * time.Second,
		// IdleTimeout 回收 keep-alive 空闲连接，避免连接表被长尾客户端占满。
		IdleTimeout: 120 * time.Second,
		// 不设 WriteTimeout：SSE 流式与 WebSocket 长连接需要。
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Info("interview-server 启动", "addr", addr, "db", database.DSN())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("HTTP 服务异常", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	log.Info("收到停机信号，开始优雅退出")

	// 1. 停止接收新请求，等在途请求完成（SSE/WS 由客户端断开或超时收尾）。
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Warn("HTTP 停机超时", "error", err)
	}
	// 2. Drain 组提交队列：已接收的扣费/日志事件全部落盘后才退出。
	drainCtx, cancelDrain := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelDrain()
	if err := w.Shutdown(drainCtx); err != nil {
		log.Error("组提交排空失败（可能丢数据）", "error", err)
	}
	committed, batches, _ := w.Stats()
	log.Info("组提交已排空", "committed", committed, "batches", batches)
	// 3. 关闭连接池。
	if err := database.Close(); err != nil {
		log.Warn("数据库关闭异常", "error", err)
	}
	log.Info("interview-server 已退出")
}
