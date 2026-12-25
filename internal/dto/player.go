package dto

// PlayerStats is the mapped stat set derived from a Ubi-Go statscard. Only the
// fields the anti-cheat payload and the combat summary need are kept; the
// moderation/profile fields from the full API are intentionally absent.
type PlayerStats struct {
	TimePlayed                      int64  `json:"timePlayed"`
	TimePlayedDarkZone              int64  `json:"timePlayedDarkZone"`
	TimePlayedFormatted             string `json:"timePlayedFormatted"`
	TimePlayedDarkZoneFormatted     string `json:"timePlayedDarkZoneFormatted"`
	KillsPvp                        int64  `json:"killsPvp"`
	KillsHeadshot                   int64  `json:"killsHeadshot"`
	Headshots                       int64  `json:"headshots"`
	TimePlayedRogue                 int64  `json:"timePlayedRogue"`
	TimePlayedRogueLongest          int64  `json:"timePlayedRogueLongest"`
	TimePlayedRogueFormatted        string `json:"timePlayedRogueFormatted"`
	TimePlayedRogueLongestFormatted string `json:"timePlayedRogueLongestFormatted"`
	RoguesKilled                    int64  `json:"roguesKilled"`
	KillsNpc                        int64  `json:"killsNpc"`
	TimePlayedPve                   int64  `json:"timePlayedPve"`
	TimePlayedPveFormatted          string `json:"timePlayedPveFormatted"`
	LatestGearScore                 int64  `json:"latestGearScore"`
	SumCriticalHits                 int64  `json:"sumCriticalHits"`
	SumHits                         int64  `json:"sumHits"`
	SumSkillKills                   int64  `json:"sumSkillKills"`
	EnsnareKills                    int64  `json:"ensnareKills"`
	BurningKills                    int64  `json:"burningKills"`
	BleedingKills                   int64  `json:"bleedingKills"`
	ShockKills                      int64  `json:"shockKills"`
	GrenadeKills                    int64  `json:"grenadeKills"`
	DemolitionistKills              int64  `json:"demolitionistKills"`
	GunnerKills                     int64  `json:"gunnerKills"`
	SurvivalistKills                int64  `json:"survivalistKills"`
	SharpshooterKills               int64  `json:"sharpshooterKills"`
	FirewallKills                   int64  `json:"firewallKills"`
	TechnicianKills                 int64  `json:"technicianKills"`
	CraftedExotics                  int64  `json:"craftedExotics"`
	BountiesCompleted               int64  `json:"bountiesCompleted"`
	ProjectsCompleted               int64  `json:"projectsCompleted"`
	BlackTuskKilled                 int64  `json:"blackTuskKilled"`
	TrueSonsKilled                  int64  `json:"trueSonsKilled"`
	OutcastsKilled                  int64  `json:"outcastsKilled"`
	HyenasKilled                    int64  `json:"hyenasKilled"`
	ItemsLooted                     int64  `json:"itemsLooted"`
	OpenWorldXp                     int64  `json:"openWorldXp"`
	DarkZoneXp                      int64  `json:"darkZoneXp"`
	PvpXp                           int64  `json:"pvpXp"`
	ClanXp                          int64  `json:"clanXp"`
	CommendationScore               int64  `json:"commendationScore"`
	ECredits                        int64  `json:"eCredits"`
	LatestWorldTier                 string `json:"latestWorldTier"`
	DailySumHeadShots               int64  `json:"dailySumHeadShots"`
	DailySumCriticalHits            int64  `json:"dailySumCriticalHits"`
	DailyNpcKills                   int64  `json:"dailyNpcKills"`
	DarkzoneLevel                   int64  `json:"darkzoneLevel"`
	ConflictLevel                   int64  `json:"conflictLevel"`
	Bodyshots                       int64  `json:"bodyshots"`
	HsPerHour                       int64  `json:"hsPerHour"`
	BsPerHour                       int64  `json:"bsPerHour"`
	ChPerHour                       int64  `json:"chPerHour"`
	WhPerHour                       int64  `json:"whPerHour"`

	// OverallKills is the sum of every kill source, used to approximate
	// headshot kills; not reported by Ubisoft directly.
	OverallKills *int64 `json:"overallKills,omitempty"`
}

// Combat is the per-hour summary surfaced alongside the anti-cheat verdict.
type Combat struct {
	HeadshotsPerHour      int64 `json:"headshotsPerHour"`
	BodyshotsPerHour      int64 `json:"bodyshotsPerHour"`
	CriticalHitsPerHour   int64 `json:"criticalHitsPerHour"`
	HitsPerHour           int64 `json:"hitsPerHour"`
	Bodyshots             int64 `json:"bodyshots"`
	Headshots             int64 `json:"headshots"`
	Hits                  int64 `json:"hits"`
	PercentageOfHeadshots any   `json:"percentageOfHeadshots"`
	PercentageOfBodyshots any   `json:"percentageOfBodyshots"`
	BsToHsRatio           any   `json:"bsToHsRatio"`
	HsToBsRatio           any   `json:"hsToBsRatio"`
}
