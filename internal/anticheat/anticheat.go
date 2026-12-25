package anticheat

import (
	"context"
	"strconv"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/calc"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/config"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/logging"
)

// this should normally be a boolean
// is_legit: True or False
// but it's kept for backward compatibility purposes
// the system already employs: is_cheater: bool
const (
	Legit    = "legit"
	NotLegit = "not_legit"
)

// cheat detection outcome
type Outcome struct {
	Legitimacy     string
	ShouldReview   bool
	ReviewPriority *string
	Detection      *Detection
	Err            error
}

type AntiCheat struct {
	cfg    *config.Config
	client *Client
	log    *logging.Logger
}

func New(cfg *config.Config, client *Client, log *logging.Logger) *AntiCheat {
	return &AntiCheat{cfg: cfg, client: client, log: log}
}

type Input struct {
	TotalPlaytime int
	HsPerHour     int64
	HitsPerHour   int64
	Percentages   *calc.Percentages
	Stats         Stats
	HasStats      bool
}

// Evaluation Policy:
//
//  1. Under the minimum playtime, nothing is checked and the account is legit.
//  2. The model runs. Only its stage-1 deterministic rule can return
//     not_legit, i.e. auto-flag an account without a person looking.
//  3. The env thresholds run last and no longer auto-flag. They used to; now
//     they only raise ShouldReview, so the stage-1 rule is the single path to
//     an automatic cheater flag.
func (a *AntiCheat) Evaluate(ctx context.Context, in Input) Outcome {
	out := Outcome{Legitimacy: Legit}

	if in.TotalPlaytime < a.cfg.AntiCheatMinTimePlayed() {
		return out
	}

	if in.HasStats {
		envelope, err := a.client.Predict(ctx, in.Stats)
		switch {
		case err != nil:
			// if the sidecar fails -> we wanna continue the operation
			// the sidecar in most cases will mark for review
			// in the rare instances where it employs a stage 1 flag -> max hs per hour exceeded
			// it will result in an identical result with the threshold cheker, which functions
			// all the time
			a.log.Error("anti-cheat inference failed, treating as legit: %v", err)
			out.Err = err
		case envelope.Data != nil:
			out.Detection = envelope.Data
			out.ShouldReview = envelope.Data.ShouldReview
			out.ReviewPriority = envelope.Data.ReviewPriority

			if envelope.Data.ShouldFlag {
				out.Legitimacy = NotLegit
				return out
			}
		}
	}

	// threshold review here
	if in.HsPerHour > int64(a.cfg.MinHsPerHour()) && in.HitsPerHour > int64(a.cfg.MinWhPerHour()) {
		if in.Percentages != nil {
			if in.HsPerHour >= int64(a.cfg.MaxHsPerHour()) {
				out.ShouldReview = true
			}

			if ratio, err := strconv.ParseFloat(in.Percentages.BsToHsRatio, 64); err == nil {
				if ratio <= a.cfg.MaxBsToHsRatio() {
					out.ShouldReview = true
				}
			}

			if in.HitsPerHour >= int64(a.cfg.MaxWhPerHour()) {
				out.ShouldReview = true
			}
		}
	}

	// mark the account for review
	// and set the review priority
	// this comes out AFTER the sidecar which runs
	// the inference, returns a result
	if out.ShouldReview && out.ReviewPriority == nil {
		medium := "MEDIUM"
		out.ReviewPriority = &medium
	}

	return out
}
