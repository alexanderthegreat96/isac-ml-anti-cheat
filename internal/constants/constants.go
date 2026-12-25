package constants

import (
	"slices"
	"time"
)

// Redis client defaults (used by the cache package).
const (
	DEFAULT_REDIS_TIMEOUT = 1 * time.Second
	DEFAULT_REDIS_RETRIES = 3
	DEFAULT_REDIS_DELAY   = 2 * time.Second
)

// Platforms accepted on every /{platform}/ route: ["uplay", "psn", "xbl"].
var AllowedPlatforms = []string{"uplay", "psn", "xbl"}

// IsAllowedPlatform reports whether platform is one the service serves.
func IsAllowedPlatform(platform string) bool {
	return slices.Contains(AllowedPlatforms, platform)
}

// Ubisoft space ids per platform, used for the Division 2 statscard.
var GameIDMap = map[string]string{
	"uplay": "60859c37-949d-49e2-8fc8-6d8dc40f1a9e",
	"psn":   "8aecdffb-6372-48b6-a684-8085a288069f",
	"xbl":   "902e9524-f2bb-4039-8dc5-a36f7d261987",
}

// GameIDFor returns the space id for platform, defaulting to uplay.
func GameIDFor(platform string) string {
	if id, ok := GameIDMap[platform]; ok {
		return id
	}
	return GameIDMap["uplay"]
}
