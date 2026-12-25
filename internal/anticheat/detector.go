// Package anticheat decides whether a player's stats indicate cheating.
// This communicates directly with the sidecar
// which means that it is what calls the inference API

package anticheat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/config"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/logging"
)

// the struct below is the raw input
type Stats struct {
	TimePlayed    int64 `json:"timePlayed"`
	WeaponHits    int64 `json:"weaponHits"`
	CriticalHits  int64 `json:"criticalHits"`
	Headshots     int64 `json:"headshots"`
	Bodyshots     int64 `json:"bodyshots"`
	HeadshotKills int64 `json:"headshotKills"`
	NpcKills      int64 `json:"npcKills"`
}

// feature deviations
// which we utilize to perform inference on
type FeatureDeviation struct {
	InputValue          float64  `json:"input_value"`
	MedianValue         float64  `json:"median_value"`
	DeviationValue      float64  `json:"deviation_value"`
	DeviationPercentage float64  `json:"deviation_percentage"`
	StdZScore           float64  `json:"std_z_score"`
	ZScore              float64  `json:"z_score"`
	Flag                string   `json:"flag"`
	P99                 *float64 `json:"p99,omitempty"`
}

// data model for the advisory step
type Advisory struct {
	Available               bool     `json:"available"`
	AdvisoryOnly            *bool    `json:"advisory_only,omitempty"`
	ModelPopulation         *string  `json:"model_population,omitempty"`
	Score                   *float64 `json:"score,omitempty"`
	QueueThreshold          *float64 `json:"queue_threshold,omitempty"`
	WouldQueueIndependently *bool    `json:"would_queue_independently,omitempty"`
	CheaterPercentage       *float64 `json:"cheater_percentage,omitempty"`
	Caveat                  *string  `json:"caveat,omitempty"`
	Reason                  *string  `json:"reason,omitempty"`
}

// Detection is the detector's payload.
//
// ConfidenceScore and CheaterPercentage are two independent numbers, named
// apart on purpose:
//
//   - ConfidenceScore is the queue model's confidence in THIS verdict (0..1),
//     a ranking score and not a probability of cheating. It is 1.0 on a rule
//     flag.
//   - CheaterPercentage / CheaterProbability is the calibrated whole-dataset
//     P(cheater) - the actual "how likely a cheater" figure. Pinned to 100 on
//     a rule flag, null when the scorer could not run.
//
// ShouldFlag and ShouldReview are the booleans a consumer acts on: flag means
// take action now, review means put it in front of a person, never both.
type Detection struct {
	IsCheater          bool     `json:"is_cheater"`
	ShouldFlag         bool     `json:"should_flag"`
	ShouldReview       bool     `json:"should_review"`
	ClassificationTier string   `json:"classification_tier"`
	CheaterProbability *string  `json:"cheater_probability"`
	CheaterPercentage  *float64 `json:"cheater_percentage"`
	ConfidenceScore    float64  `json:"confidence_score"`

	Verdict  string `json:"verdict"`
	Action   string `json:"action"`
	Scorable *bool  `json:"scorable,omitempty"`
	Stage    *int   `json:"stage,omitempty"`

	Reason              *string  `json:"reason,omitempty"`
	Rule                *string  `json:"rule,omitempty"`
	Note                *string  `json:"note,omitempty"`
	Caveat              *string  `json:"caveat,omitempty"`
	DataFault           *string  `json:"data_fault,omitempty"`
	HeadshotsPerHour    *float64 `json:"headshotsPerHour,omitempty"`
	MarginOverThreshold *float64 `json:"margin_over_threshold,omitempty"`
	ReviewPriority      *string  `json:"review_priority,omitempty"`
	ModelPopulation     *string  `json:"model_population,omitempty"`
	Score               *float64 `json:"score,omitempty"`
	QueueThreshold      *float64 `json:"queue_threshold,omitempty"`

	Advisory            *Advisory                   `json:"advisory,omitempty"`
	Computed            map[string]FeatureDeviation `json:"computed"`
	ComputedUnavailable *string                     `json:"computed_unavailable,omitempty"`
}

// detector response
type Envelope struct {
	Status bool       `json:"status"`
	Data   *Detection `json:"data"`
}

// Client talks to the isac-ai-sidecar inference service.
type Client struct {
	baseURL string
	http    *http.Client
	log     *logging.Logger
}

func NewClient(cfg *config.Config, log *logging.Logger) *Client {
	return &Client{
		baseURL: strings.TrimRight(cfg.AIServiceURL(), "/"),
		http:    &http.Client{Timeout: time.Duration(cfg.AIServiceTimeout()) * time.Second},
		log:     log,
	}
}

// Predict scores a stat set, returning the detector envelope unchanged.
func (c *Client) Predict(ctx context.Context, stats Stats) (*Envelope, error) {
	body, err := json.Marshal(stats)
	if err != nil {
		return nil, fmt.Errorf("failed to encode stats: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/predict", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("inference service unreachable at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	// The sidecar answers 200 for a scored verdict and 422 for input it could
	// not score; both carry a valid envelope, so both are decoded. Anything
	// else is a transport or service failure.
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusUnprocessableEntity {
		return nil, fmt.Errorf("inference service returned HTTP %d", resp.StatusCode)
	}

	var envelope Envelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, fmt.Errorf("failed to decode inference response: %w", err)
	}
	if envelope.Data == nil {
		return nil, fmt.Errorf("inference response carried no data")
	}
	return &envelope, nil
}

// Health reports whether the sidecar is up and has its models loaded.
func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("inference service unreachable at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("inference service unhealthy: HTTP %d", resp.StatusCode)
	}
	return nil
}
