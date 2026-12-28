package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/httpx"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/logging"
)

const (
	apiKeyHeader      = "X-Api-Key"
	invalidKeyMessage = "Missing or invalid API key; send it in the " + apiKeyHeader + " header"
)

// publicPaths need no API key: container health checks cannot send one. Paths
// must match exactly.
var publicPaths = map[string]bool{
	"/health": true,
}

// KeyValidator reports whether an API key is known.
type KeyValidator interface {
	Valid(key string) (bool, error)
}

// requireAPIKey rejects requests to non-public paths unless they carry a known
// key in the X-Api-Key header.
func requireAPIKey(keys KeyValidator, log *logging.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if publicPaths[c.Request.URL.Path] {
			return
		}

		valid, err := keys.Valid(c.GetHeader(apiKeyHeader))
		if err != nil {
			log.Error("API key check failed: %v", err)
			httpx.Invalid(c, "Unable to verify API key", http.StatusInternalServerError)
			c.Abort()
			return
		}
		if !valid {
			httpx.Invalid(c, invalidKeyMessage, http.StatusUnauthorized)
			c.Abort()
		}
	}
}
