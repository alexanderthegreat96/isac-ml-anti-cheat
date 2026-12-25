// Package router wires the stats-processor's HTTP endpoints: given a username
// it pulls stats from Ubi-Go, maps them and scores them via the sidecar.
package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/anticheat"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/cache"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/constants"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/httpx"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/logging"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/statsprocessor"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/ubi"
)

// batchConcurrency bounds how many Ubi-Go lookups a single batch request runs
// at once, so a large batch cannot open an unbounded number of upstream
// connections.
const batchConcurrency = 8

// checkItem is one entry in a batch response.
type checkItem struct {
	Username   string                 `json:"username"`
	Platform   string                 `json:"platform"`
	Status     bool                   `json:"status"`
	Cached     bool                   `json:"cached"`
	Error      string                 `json:"error,omitempty"`
	Code       int                    `json:"code,omitempty"`
	Identifier string                 `json:"identifier,omitempty"`
	Data       *statsprocessor.Result `json:"data,omitempty"`
}

// cachedAnalysis is the slice of a result we persist in redis: enough to rebuild
// a found player's response without touching Ubi-Go or the sidecar again.
type cachedAnalysis struct {
	Username   string                 `json:"username"`
	Identifier string                 `json:"identifier"`
	Data       *statsprocessor.Result `json:"data"`
}

// deps bundles everything the analyze handlers need, so the per-request helpers
// take one argument instead of a growing parameter list.
type deps struct {
	proc  *statsprocessor.Processor
	ubi   *ubi.Client
	cache *cache.Cache
	ttl   int
	log   *logging.Logger
}

// NewProcessorAPI builds the engine for the stats-processor service: resolve a
// player through Ubi-Go, map the stats and score them. Successful lookups are
// cached in redis (when configured) for ttl seconds.
func NewProcessorAPI(
	proc *statsprocessor.Processor,
	u *ubi.Client,
	client *anticheat.Client,
	redisCache *cache.Cache,
	ttl int,
	devMode bool,
	log *logging.Logger,
) *gin.Engine {
	d := &deps{proc: proc, ubi: u, cache: redisCache, ttl: ttl, log: log}

	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/health", func(c *gin.Context) {
		ctx := c.Request.Context()
		sidecarOK := client.Health(ctx) == nil
		ubiOK := u.Health(ctx)
		status := http.StatusOK
		if !sidecarOK || !ubiOK {
			status = http.StatusServiceUnavailable
		}
		httpx.Valid(c, gin.H{
			"status":  sidecarOK && ubiOK,
			"sidecar": sidecarOK,
			"ubi_go":  ubiOK,
		}, status)
	})

	r.GET("/analyze/:platform/:username", func(c *gin.Context) {
		platform := c.Param("platform")
		username := c.Param("username")

		if !constants.IsAllowedPlatform(platform) {
			httpx.InvalidPlatform(c)
			return
		}
		if username == "" {
			httpx.Map(c, httpx.Fail(http.StatusBadRequest, "username is required"), devMode)
			return
		}

		item := d.checkOne(c.Request.Context(), username, platform, wantsFresh(c))
		if !item.Status {
			// Surface Ubi-Go's own status and message (e.g. an invalid username),
			// unchanged by dev mode - these are upstream, caller-facing errors.
			code := item.Code
			if code == 0 {
				code = http.StatusBadGateway
			}
			httpx.Invalid(c, item.Error, code)
			return
		}
		httpx.Valid(c, gin.H{
			"status": true,
			"cached": item.Cached,
			"data": gin.H{
				"username":       item.Username,
				"identifier":     item.Identifier,
				"platform":       item.Platform,
				"legitimacy":     item.Data.Legitimacy,
				"isCheater":      item.Data.IsCheater,
				"shouldReview":   item.Data.ShouldReview,
				"reviewPriority": item.Data.ReviewPriority,
				"stats":          item.Data.Stats,
				"combat":         item.Data.Combat,
				"detection":      item.Data.Detection,
			},
		}, http.StatusOK)
	})

	r.POST("/analyze/:platform/batch", func(c *gin.Context) {
		platform := c.Param("platform")
		if !constants.IsAllowedPlatform(platform) {
			httpx.InvalidPlatform(c)
			return
		}

		var req struct {
			Usernames []string `json:"usernames"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			httpx.Map(c, httpx.Fail(http.StatusBadRequest, "invalid batch payload: %s", err.Error()), devMode)
			return
		}
		if len(req.Usernames) == 0 {
			httpx.Map(c, httpx.Fail(http.StatusBadRequest, "no usernames to check"), devMode)
			return
		}

		results := d.checkMany(c.Request.Context(), platform, req.Usernames, wantsFresh(c))
		httpx.Valid(c, gin.H{"status": true, "data": results}, http.StatusOK)
	})

	return r
}

// wantsFresh reports whether the caller asked to bypass the cache via the
// ?fresh query param. A bare ?fresh counts as true; ?fresh=0/false does not.
func wantsFresh(c *gin.Context) bool {
	v, ok := c.GetQuery("fresh")
	if !ok {
		return false
	}
	if v == "" {
		return true
	}
	b, _ := strconv.ParseBool(v)
	return b
}

// cacheKey namespaces a cached analyze by platform and normalised username, so
// "SomePlayer" and "someplayer" share one entry.
func cacheKey(platform, username string) string {
	return "analyze:" + platform + ":" + strings.ToLower(strings.TrimSpace(username))
}

// checkOne resolves a single player through Ubi-Go and scores the stats,
// serving a cached response when one exists and caching a fresh, scored one.
// With fresh set, the cache read is skipped (a live lookup is forced), but the
// result still refreshes the cache.
func (d *deps) checkOne(ctx context.Context, username, platform string, fresh bool) checkItem {
	item := checkItem{Username: username, Platform: platform}
	key := cacheKey(platform, username)

	// Cache hit: rebuild the response without any upstream call.
	if !fresh && d.cache != nil {
		if hit, err := d.cache.Get(ctx, key); err == nil && hit.Data != "" {
			var cached cachedAnalysis
			if json.Unmarshal([]byte(hit.Data), &cached) == nil && cached.Data != nil {
				item.Username = cached.Username
				item.Identifier = cached.Identifier
				item.Data = cached.Data
				item.Status = true
				item.Cached = true
				return item
			}
		}
	}

	profile, err := d.ubi.GetProfile(ctx, "", username, platform)
	if err != nil {
		item.Error, item.Code = ubiError(err)
		return item
	}

	playerStats, err := d.ubi.GetPlayerStats(ctx, profile.ProfileID, constants.GameIDFor(platform), platform)
	if err != nil {
		item.Error, item.Code = ubiError(err)
		item.Identifier = profile.ProfileID
		return item
	}

	card := statsprocessor.StatsToCard(playerStats)
	res, procErr := d.proc.Process(ctx, card)
	if procErr != nil {
		// Scoring failed on the sidecar; the verdict is a safe default of legit.
		// Surface the result anyway, log it, and do NOT cache an unscored result.
		d.log.Warning("scoring failed for %s (%s): %v", username, platform, procErr)
	}

	if profile.NameOnPlatform != "" {
		item.Username = profile.NameOnPlatform
	}
	item.Identifier = profile.ProfileID
	item.Data = &res
	item.Status = true

	// Only a found, successfully scored player is worth caching.
	if procErr == nil {
		d.store(ctx, key, item)
	}
	return item
}

// store writes a found+scored result to the cache. Failures are logged, not
// surfaced: caching must never fail the request that produced the value.
func (d *deps) store(ctx context.Context, key string, item checkItem) {
	if d.cache == nil {
		return
	}
	payload, err := json.Marshal(cachedAnalysis{
		Username:   item.Username,
		Identifier: item.Identifier,
		Data:       item.Data,
	})
	if err != nil {
		return
	}
	if _, err := d.cache.SetData(ctx, key, string(payload), d.ttl); err != nil {
		d.log.Warning("cache store failed for %s: %v", key, err)
	}
}

// checkMany runs checkOne across a batch with bounded concurrency, preserving
// input order.
func (d *deps) checkMany(ctx context.Context, platform string, usernames []string, fresh bool) []checkItem {
	results := make([]checkItem, len(usernames))
	sem := make(chan struct{}, batchConcurrency)
	var wg sync.WaitGroup

	for i, username := range usernames {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, username string) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = d.checkOne(ctx, username, platform, fresh)
		}(i, username)
	}

	wg.Wait()
	return results
}

// ubiError unwraps a Ubi-Go APIError into a message and an HTTP status to pass
// through to the client - so an invalid username or an unreachable Ubi-Go are
// reported as-is rather than hidden behind a generic 502. A failure Ubi-Go
// reports with a non-error (2xx) status is normalised to 404, since from our
// side the player simply could not be resolved.
func ubiError(err error) (string, int) {
	var apiErr *ubi.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.StatusCode
		if code < 400 {
			code = http.StatusNotFound
		}
		return apiErr.Message, code
	}
	return err.Error(), http.StatusBadGateway
}
