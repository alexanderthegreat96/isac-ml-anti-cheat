// Package config turns the parsed .env into a typed, read-only view of the
// application settings. Trimmed to what the scoring service needs: the HTTP
// server, the Ubi-Go microservice, the ISAC AI sidecar and the anti-cheat
// thresholds. No database, cache, worker-queue or mongo settings live here.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/alexanderthegreat96/envparser/v3"
)

// Config is a typed accessor over an envparser.EnvData.
type Config struct {
	env *envparser.EnvData
}

// AppConfig wraps a parsed env in the typed getters used across the app.
func AppConfig(env *envparser.EnvData) *Config {
	return &Config{env: env}
}

// Load locates and parses .env.
//
// Three attempts, in order: envparser's project-root discovery, a .env beside
// the working directory, then no file at all (the container case, where
// compose supplies every key as a process environment variable). The last is
// not a failure - it returns an empty EnvData.
func Load() (*envparser.EnvData, error) {
	if env, err := envparser.New(
		envparser.WithFilename(".env"),
		envparser.WithRootPath(true),
	); err == nil {
		return env, nil
	}

	if _, statErr := os.Stat(".env"); statErr == nil {
		if env, err := LoadFile(".env"); err == nil {
			return env, nil
		}
	}

	return &envparser.EnvData{EnvContents: map[string]any{}}, nil
}

// HasFile reports whether any settings came from a file, used only to word the
// boot log accurately.
func (c *Config) HasFile() bool {
	return c.env != nil && len(c.env.EnvContents) > 0
}

// LoadFile parses a specific env file by path, without root detection.
func LoadFile(path string) (*envparser.EnvData, error) {
	return envparser.New(
		envparser.WithFilename(path),
		envparser.WithRootPath(false),
	)
}

// Env exposes the underlying parser for callers that need raw access.
func (c *Config) Env() *envparser.EnvData { return c.env }

// -- primitive readers -------------------------------------------------------
//
// Resolution order is: the process environment, then the parsed .env file,
// then the compiled-in default. The process environment wins because that is
// the only channel a container gets.

func (c *Config) resolve(key string) (string, bool) {
	if raw, ok := os.LookupEnv(key); ok {
		if value := strings.TrimSpace(raw); value != "" {
			return value, true
		}
	}

	if c.env == nil || c.env.EnvContents == nil {
		return "", false
	}

	raw, ok := c.env.EnvContents[key]
	if !ok || raw == nil {
		return "", false
	}

	value := strings.TrimSpace(fmt.Sprintf("%v", raw))
	if value == "" || value == "<nil>" {
		return "", false
	}
	return value, true
}

func (c *Config) str(key, def string) string {
	value, ok := c.resolve(key)
	if !ok {
		return def
	}
	return value
}

// int reads an integer, falling back to the default for anything unparseable:
// one malformed setting should not take the process down.
func (c *Config) int(key string, def int) int {
	value, ok := c.resolve(key)
	if !ok {
		return def
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		asFloat, floatErr := strconv.ParseFloat(value, 64)
		if floatErr != nil {
			return def
		}
		return int(asFloat)
	}
	return parsed
}

func (c *Config) float(key string, def float64) float64 {
	value, ok := c.resolve(key)
	if !ok {
		return def
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return def
	}
	return parsed
}

func (c *Config) boolean(key string, def bool) bool {
	value, ok := c.resolve(key)
	if !ok {
		return def
	}
	parsed, err := strconv.ParseBool(strings.ToLower(value))
	if err != nil {
		return def
	}
	return parsed
}

// -- application ------------------------------------------------------------

func (c *Config) IsDebug() bool    { return c.boolean("DEVELOPMENT_MODE", false) }
func (c *Config) APIHost() string  { return c.str("API_HOST", "0.0.0.0") }
func (c *Config) LogLevel() string { return c.str("LOG_LEVEL", "INFO") }

// ProcessorPort is the port the stats-processor's public /analyze API listens on.
func (c *Config) ProcessorPort() int { return c.int("PROCESSOR_PORT", 9875) }

// -- Ubi-Go -----------------------------------------------------------------
//
// Ubi-Go owns the Ubisoft Connect session and proxies the stat endpoints. The
// stats-processor binary reaches it over HTTP; the score-api binary does not
// need it.

func (c *Config) UbiGoURL() string  { return c.str("UBI_GO_URL", "localhost") }
func (c *Config) UbiGoPort() int    { return c.int("UBI_GO_PORT", 8080) }
func (c *Config) UbiGoTimeout() int { return c.int("UBI_GO_TIMEOUT", 10) }

// UbiGoBaseURL is the root of the Ubi-Go microservice.
func (c *Config) UbiGoBaseURL() string {
	return fmt.Sprintf("http://%s:%d", c.UbiGoURL(), c.UbiGoPort())
}

// -- ISAC AI sidecar --------------------------------------------------------
//
// The v8 detector is a pair of scikit-learn pickles, which Go cannot
// deserialize. They stay loaded in a small Python service reached over HTTP.

func (c *Config) AIServiceURL() string {
	return c.str("ISAC_AI_SERVICE_URL", "http://isac-ai-sidecar:9877")
}
func (c *Config) AIServiceTimeout() int { return c.int("ISAC_AI_SERVICE_TIMEOUT", 15) }

// -- redis cache ------------------------------------------------------------
//
// The stats-processor caches successful /analyze responses in the same redis
// ubi-go uses. If REDIS_HOST is empty the cache is disabled and every analyze
// is computed fresh.

func (c *Config) RedisHost() string { return c.str("REDIS_HOST", "") }
func (c *Config) RedisPort() int    { return c.int("REDIS_PORT", 6379) }
func (c *Config) RedisPass() string { return c.str("REDIS_PASS", "") }

// RedisGlobalCacheKey is the top-level namespace every key is prefixed with.
func (c *Config) RedisGlobalCacheKey() string {
	return c.str("REDIS_GLOBAL_CACHE_KEY", "isac-ac")
}

// AnalyzeCacheTTL is how long a cached /analyze response lives, in seconds.
func (c *Config) AnalyzeCacheTTL() int { return c.int("CACHE_ANALYZE_DURATION", 3600) }

// -- rate limiting ----------------------------------------------------------
//
// Limits are in live (uncached) player lookups per minute; 0 disables one.

func (c *Config) RateLimitPerKey() int { return c.int("RATE_LIMIT_PER_KEY", 60) }
func (c *Config) RateLimitGlobal() int { return c.int("RATE_LIMIT_GLOBAL", 120) }

// MaxBatchSize is the most usernames one batch request may carry; 0 means any.
func (c *Config) MaxBatchSize() int { return c.int("MAX_BATCH_SIZE", 50) }

// -- anti-cheat thresholds --------------------------------------------------

func (c *Config) MaxHsPerHour() int       { return c.int("MAX_HS_PER_HOUR", 803) }
func (c *Config) MaxWhPerHour() int       { return c.int("MAX_WH_PER_HOUR", 600000) }
func (c *Config) MaxBsToHsRatio() float64 { return c.float("MAX_BS_TO_HS_RATIO", 1.29) }
func (c *Config) MinHsPerHour() int       { return c.int("MIN_HS_PER_HOUR", 100) }
func (c *Config) MinWhPerHour() int       { return c.int("MIN_WH_PER_HOUR", 200) }
func (c *Config) AntiCheatMinTimePlayed() int {
	return c.int("ANTI_CHEAT_MIN_TIME_PLAYED", 20)
}
