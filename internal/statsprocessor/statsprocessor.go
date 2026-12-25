// Package statsprocessor turns a raw Ubi-Go statscard into an anti-cheat
// verdict, with no persistence, cache, merit or moderation lookups: map the
// card, derive the per-hour figures, build the anti-cheat payload, score it.
package statsprocessor

import (
	"context"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/anticheat"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/calc"
	"github.com/alexanderdth/isac-ml-anti-cheat/internal/dto"
)

// Result is the outcome of processing one statscard.
type Result struct {
	Stats          dto.PlayerStats      `json:"stats"`
	Combat         dto.Combat           `json:"combat"`
	Detection      *anticheat.Detection `json:"detection"`
	Legitimacy     string               `json:"legitimacy"`
	ShouldReview   bool                 `json:"shouldReview"`
	ReviewPriority *string              `json:"reviewPriority"`
	IsCheater      bool                 `json:"isCheater"`
}

// Processor scores statscards. It holds only the anti-cheat engine and no
// per-request state, so Process is safe to call concurrently.
type Processor struct {
	ac *anticheat.AntiCheat
}

// New builds a Processor around an anti-cheat engine.
func New(ac *anticheat.AntiCheat) *Processor {
	return &Processor{ac: ac}
}

// Process maps a Ubi-Go statscard, derives the per-hour figures and scores it.
//
// The returned error is the anti-cheat engine's own: a nil Detection with a
// non-nil error means the sidecar was unreachable, in which case the verdict
// defaults to legit (the engine never flags on a scoring failure). The Result
// is always usable.
func (p *Processor) Process(ctx context.Context, card map[string]any) (Result, error) {
	stats := FormatUbisoftResponse(card)

	// Playtime arrives in seconds from Ubisoft.
	playtimeSeconds := stats.TimePlayed
	playtimeHours := calc.FormatSecondsToHours(playtimeSeconds)

	calculator := calc.New(playtimeSeconds, stats.Headshots, stats.SumHits, stats.SumCriticalHits)
	headshotsPerHour := calculator.HeadshotsPerHour()
	bodyshotsPerHour := calculator.BodyshotsPerHour()
	hitsPerHour := calculator.WeaponHitsPerHour()
	critsPerHour := calculator.CriticalHitsPerHour()
	percentages := calculator.CalculatePercentages()

	// Headshot kills come straight from the /stats "headshotKills" counter,
	// already mapped onto stats.KillsHeadshot by FormatUbisoftResponse. The old
	// calc.CalculateTotalHeadshotKillsDefaults estimate is no longer applied.

	// Convert the playtime fields from seconds to whole hours, plus the
	// "00h 00m 00s" formatted variants.
	darkzoneSeconds := stats.TimePlayedDarkZone
	rogueSeconds := stats.TimePlayedRogue
	rogueLongestSeconds := stats.TimePlayedRogueLongest
	pveSeconds := stats.TimePlayedPve

	stats.TimePlayed = playtimeHours
	stats.TimePlayedDarkZone = calc.FormatSecondsToHours(darkzoneSeconds)
	stats.TimePlayedRogue = calc.FormatSecondsToHours(rogueSeconds)
	stats.TimePlayedRogueLongest = calc.FormatSecondsToHours(rogueLongestSeconds)
	stats.TimePlayedPve = calc.FormatSecondsToHours(pveSeconds)

	stats.TimePlayedFormatted = calc.FormatSecondsToHHMMSS(playtimeSeconds)
	stats.TimePlayedDarkZoneFormatted = calc.FormatSecondsToHHMMSS(darkzoneSeconds)
	stats.TimePlayedRogueFormatted = calc.FormatSecondsToHHMMSS(rogueSeconds)
	stats.TimePlayedRogueLongestFormatted = calc.FormatSecondsToHHMMSS(rogueLongestSeconds)
	stats.TimePlayedPveFormatted = calc.FormatSecondsToHHMMSS(pveSeconds)

	stats.HsPerHour = headshotsPerHour
	stats.BsPerHour = bodyshotsPerHour
	stats.ChPerHour = critsPerHour
	stats.WhPerHour = hitsPerHour
	if percentages != nil {
		stats.Bodyshots = percentages.TotalBodyshots
	} else {
		stats.Bodyshots = 0
	}

	combat := combatFrom(stats, headshotsPerHour, bodyshotsPerHour, critsPerHour, hitsPerHour, percentages)

	outcome := p.ac.Evaluate(ctx, anticheat.Input{
		TotalPlaytime: int(playtimeHours),
		HsPerHour:     headshotsPerHour,
		HitsPerHour:   hitsPerHour,
		Percentages:   percentages,
		Stats:         anticheatInput(stats, int(playtimeHours)),
		HasStats:      true,
	})

	return Result{
		Stats:          stats,
		Combat:         combat,
		Detection:      outcome.Detection,
		Legitimacy:     outcome.Legitimacy,
		ShouldReview:   outcome.ShouldReview,
		ReviewPriority: outcome.ReviewPriority,
		IsCheater:      outcome.Legitimacy == anticheat.NotLegit,
	}, outcome.Err
}

// anticheatInput builds the raw stat payload the detector scores. Lifted from
// grabber.anticheatInput.
func anticheatInput(stats dto.PlayerStats, playtimeHours int) anticheat.Stats {
	return anticheat.Stats{
		TimePlayed:    int64(playtimeHours),
		WeaponHits:    stats.SumHits,
		CriticalHits:  stats.SumCriticalHits,
		Headshots:     stats.Headshots,
		Bodyshots:     stats.Bodyshots,
		HeadshotKills: stats.KillsHeadshot,
		NpcKills:      stats.KillsNpc,
	}
}

// combatFrom assembles the per-hour combat summary. Lifted from
// grabber.combatFrom.
func combatFrom(
	stats dto.PlayerStats,
	headshotsPerHour, bodyshotsPerHour, critsPerHour, hitsPerHour int64,
	percentages *calc.Percentages,
) dto.Combat {
	combat := dto.Combat{
		HeadshotsPerHour:      headshotsPerHour,
		BodyshotsPerHour:      bodyshotsPerHour,
		CriticalHitsPerHour:   critsPerHour,
		HitsPerHour:           hitsPerHour,
		Bodyshots:             stats.Bodyshots,
		Headshots:             stats.Headshots,
		Hits:                  stats.SumHits,
		PercentageOfHeadshots: 0,
		PercentageOfBodyshots: 0,
		BsToHsRatio:           0,
		HsToBsRatio:           0,
	}

	if percentages != nil {
		combat.PercentageOfHeadshots = percentages.PercentageOfHeadshots
		combat.PercentageOfBodyshots = percentages.PercentageOfBodyshots
		combat.BsToHsRatio = percentages.BsToHsRatio
		combat.HsToBsRatio = percentages.HsToBsRatio
	}
	return combat
}
