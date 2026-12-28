// Command stats-processor turns a player identity into an anti-cheat verdict.
// Given a username and platform it resolves the player through the standalone
// Ubi-Go container, maps the returned statscard into the detector's payload
// and scores it. Ubi-Go is an external dependency reached over HTTP; this
// binary never embeds or starts it.
package main

import (
	"fmt"
	"os"

	"github.com/gin-gonic/gin"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/anticheat"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/apikeys"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/cache"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/config"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/logging"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/ratelimit"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/router"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/statsprocessor"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/ubi"
)

var version = "dev"

func main() {
	keyStore := apikeys.NewStore(apikeys.DefaultPath)

	// Key management needs neither .env nor the other services.
	if len(os.Args) > 1 && os.Args[1] == "api-key" {
		os.Exit(apikeys.RunCLI(os.Args[2:], keyStore, os.Stdout, os.Stderr))
	}

	env, _ := config.Load()
	cfg := config.AppConfig(env)

	logging.SetGlobalLevel(logging.ParseLevel(cfg.LogLevel()))
	log := logging.New("stats-processor")

	if !cfg.IsDebug() {
		gin.SetMode(gin.ReleaseMode)
	}

	client := anticheat.NewClient(cfg, log)
	engine := anticheat.New(cfg, client, log)
	proc := statsprocessor.New(engine)
	ubiClient := ubi.NewClient(cfg)

	// Successful /analyze responses are cached in the shared redis. A failure to
	// connect is not fatal: the service runs without a cache and scores fresh.
	var redisCache *cache.Cache
	if rc, err := cache.NewCache(env, log.Std()); err != nil {
		log.Warning("analyze cache disabled: %v", err)
	} else {
		redisCache = rc
		log.Info("analyze cache enabled (ttl=%ds)", cfg.AnalyzeCacheTTL())
	}

	var keys router.KeyValidator = keyStore
	limiter := ratelimit.New(cfg.RateLimitPerKey(), cfg.RateLimitGlobal())
	if cfg.IsDebug() {
		log.Warning("DEVELOPMENT_MODE is true, API key authentication and rate limiting are disabled")
		keys = nil
		limiter = nil
	}

	handler := router.NewProcessorAPI(proc, ubiClient, client, redisCache, cfg.AnalyzeCacheTTL(), keys, limiter, cfg.MaxBatchSize(), cfg.IsDebug(), log)

	addr := fmt.Sprintf("%s:%d", cfg.APIHost(), cfg.ProcessorPort())
	log.Info(
		"stats-processor %s listening on %s (ubi-go: %s, sidecar: %s)",
		version, addr, cfg.UbiGoBaseURL(), cfg.AIServiceURL(),
	)
	if err := handler.Run(addr); err != nil {
		log.Fatal("server error: %v", err)
	}
}
