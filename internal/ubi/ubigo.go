// Package ubi talks to the Ubi-Go microservice.
//
// Ubi-Go owns the Ubisoft Connect session: it holds the accounts, refreshes
// tickets and proxies the Connect endpoints. This API never speaks to Ubisoft
// directly, which is why no Ubisoft credentials are needed here beyond the
// UBISOFT_ACCOUNTS list Ubi-Go itself consumes.
//

package ubi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/config"
)

// APIError is a failure reported by Ubi-Go, carrying the upstream status so
// callers can pass it through as their own.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API Error %d: %s", e.StatusCode, e.Message)
}

// envelope is Ubi-Go's response wrapper.
type envelope struct {
	Success bool            `json:"success"`
	Error   string          `json:"error"`
	Data    json.RawMessage `json:"data"`
}

// Client is the Ubi-Go HTTP client.
type Client struct {
	baseURL string
	http    *http.Client
}

// NewClient builds a client from configuration.
func NewClient(cfg *config.Config) *Client {
	return &Client{
		baseURL: strings.TrimRight(cfg.UbiGoBaseURL(), "/"),
		http:    &http.Client{Timeout: time.Duration(cfg.UbiGoTimeout()) * time.Second},
	}
}

// get issues a GET and unwraps the envelope, returning the raw data payload.
func (c *Client) get(ctx context.Context, path string, params url.Values) (json.RawMessage, error) {
	endpoint := c.baseURL + path
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, &APIError{StatusCode: http.StatusInternalServerError, Message: err.Error()}
	}
	return c.do(req)
}

func (c *Client) do(req *http.Request) (json.RawMessage, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &APIError{
			StatusCode: http.StatusServiceUnavailable,
			Message:    fmt.Sprintf("Ubi-Go unreachable at %s: %v", c.baseURL, err),
		}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &APIError{StatusCode: resp.StatusCode, Message: "failed reading response: " + err.Error()}
	}

	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, &APIError{
			StatusCode: resp.StatusCode,
			Message:    fmt.Sprintf("Invalid JSON response: %v", err),
		}
	}

	// Ubi-Go signals failure through the body rather than the status code, so
	// success is what decides, exactly as _handle_response did.
	if !env.Success {
		message := env.Error
		if message == "" {
			message = "Unknown error"
		}
		return nil, &APIError{StatusCode: resp.StatusCode, Message: message}
	}
	return env.Data, nil
}

// Profile is a Ubisoft profile as Ubi-Go returns it. The field names are
// Ubisoft's own PascalCase.
type Profile struct {
	ProfileID      string `json:"ProfileId"`
	UserID         string `json:"UserId"`
	NameOnPlatform string `json:"NameOnPlatform"`
	PlatformType   string `json:"PlatformType"`
	IDOnPlatform   string `json:"IdOnPlatform"`
}

// GetProfile retrieves a profile by uid, or by username plus platform. Port of
// get_profile.
func (c *Client) GetProfile(ctx context.Context, uid, username, platform string) (*Profile, error) {
	params := url.Values{}
	if uid != "" {
		params.Set("uid", uid)
	}
	if username != "" {
		params.Set("username", username)
	}
	if platform != "" {
		params.Set("platform", platform)
	}

	data, err := c.get(ctx, "/profile", params)
	if err != nil {
		return nil, err
	}

	var profile Profile
	if err := json.Unmarshal(data, &profile); err != nil {
		return nil, &APIError{
			StatusCode: http.StatusInternalServerError,
			Message:    "failed decoding profile: " + err.Error(),
		}
	}
	return &profile, nil
}

// StatValue is one stat as the /stats endpoint returns it. Value is usually a
// string ("633", "Tier 5") but is kept loose so a numeric value still decodes.
type StatValue struct {
	Value        any            `json:"value"`
	StartDate    *string        `json:"startDate"`
	EndDate      *string        `json:"endDate"`
	LastModified *string        `json:"lastModified"`
	Obj          map[string]any `json:"obj"`
}

// PlayerStats is one profile's entry in the /stats response. Stats is keyed by
// the Ubisoft stat names; a stat never recorded is simply absent, and an
// unknown profile comes back with an empty map.
type PlayerStats struct {
	ProfileID string               `json:"profileId"`
	Cached    bool                 `json:"cached"`
	Stats     map[string]StatValue `json:"stats"`
}

// GetStats retrieves stats for one or more uids from the /stats endpoint.
func (c *Client) GetStats(ctx context.Context, gameID, platform string, uids []string) ([]PlayerStats, error) {
	params := url.Values{}
	params.Set("gameId", gameID)
	params.Set("platform", platform)
	params.Set("uids", strings.Join(uids, ","))

	data, err := c.get(ctx, "/stats", params)
	if err != nil {
		return nil, err
	}

	var stats []PlayerStats
	if err := json.Unmarshal(data, &stats); err != nil {
		return nil, &APIError{
			StatusCode: http.StatusInternalServerError,
			Message:    "failed decoding stats: " + err.Error(),
		}
	}
	return stats, nil
}

// GetPlayerStats retrieves the stats of a single uid, picking its entry out of
// the batch response. A uid missing from the response yields an empty entry
// rather than an error, matching how /stats reports an unknown profile.
func (c *Client) GetPlayerStats(ctx context.Context, uid, gameID, platform string) (*PlayerStats, error) {
	entries, err := c.GetStats(ctx, gameID, platform, []string{uid})
	if err != nil {
		return nil, err
	}
	for i := range entries {
		if strings.EqualFold(entries[i].ProfileID, uid) {
			return &entries[i], nil
		}
	}
	return &PlayerStats{ProfileID: uid, Stats: map[string]StatValue{}}, nil
}

// Health reports whether Ubi-Go is up. Port of health.
func (c *Client) Health(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false
	}

	var env envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return false
	}
	return env.Success
}
