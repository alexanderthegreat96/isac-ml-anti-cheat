package statsprocessor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/dto"
)

// This implementation takes the raw input provided by ubisoft through the
// Ubi-Go micro-service, and performs data mapping
// so we can use it inside our required methods

const (
	keyTotalPlaytime        = "TotalAbsolutePlaytime"
	keyPlaytimeDarkzone     = "TotalPlaytimeDarkzone"
	keyPlaytimeRogue        = "TotalPlaytimeRogue"
	keyMaxRogueTime         = "MaxRogueTime"
	keySumPvpKills          = "SumPvpKills"
	keySumDzKills           = "SumDzKills"
	keySumHeadShots         = "SumHeadShots"
	keyHeadshotKills        = "headshotKills"
	keySumNpcKills          = "SumNpcKills"
	keySumPveKills          = "SumPveKills"
	keyLatestGearScore      = "LatestGearScore"
	keySumCriticalHits      = "SumCriticalHits"
	keySumHits              = "SumHits"
	keySumSkillKills        = "SumSkillKills"
	keyEnsnareKills         = "ensnareKills"
	keyBurningKills         = "burningKills"
	keyBleedingKills        = "bleedingKills"
	keyShockedKills         = "shockedKills"
	keyGrenadeKills         = "weaponNameKills.weaponName.player_grenade_landing"
	keyDemolitionist        = "specializationEquipCount.name.PlayerSpecialization_Demolitionist"
	keyGunner               = "specializationEquipCount.name.playerspecialization_gunner"
	keySurvivalist          = "specializationEquipCount.name.playerspecialization_survivalist"
	keySharpshooter         = "specializationEquipCount.name.playerspecialization_sharpshooter"
	keyFirewall             = "specializationEquipCount.name.playerspecialization_flamethrower"
	keyTechnician           = "specializationEquipCount.name.playerspecialization_technician"
	keyCraftedExotics       = "CraftedItemsExotic.itemQuality.9"
	keyBountiesCompleted    = "SumBountyMissionsCompleted.missionState.Completed"
	keyProjectsCompleted    = "CountProjectsCompleted.projectStatus.Completed"
	keyBlackTusk            = "factionKills.npcFaction.Endgame"
	keyTrueSons             = "factionKills.npcFaction.Militia"
	keyOutcasts             = "factionKills.npcFaction.Cultists"
	keyHyenas               = "factionKills.npcFaction.Blackbloc"
	keyItemsLooted          = "SumItemsLooted"
	keyTotalXpOw            = "TotalXpOw"
	keyTotalXpDz            = "TotalXpDz"
	keyTotalXpPvp           = "TotalXpPvp"
	keyTotalXpClan          = "TotalXpClan"
	keyCommendationScore    = "LatestCommendationScore"
	keyECredits             = "LatestWalletBalanceSplit.currencyName.E-Credits"
	keyLatestWorldTier      = "LatestWorldTier"
	keyDailySumHeadShots    = "DailySumHeadShots"
	keyDailySumCriticalHits = "DailySumCriticalHits"
	keyDailyNpcKills        = "npckillsperiodic"
	keyDarkzoneLevel        = "LatestLevel.rankType.DarkZoneXP"
	keyConflictLevel        = "LatestLevel.rankType.OrganizedPvpXP"
)

func statInt(card map[string]any, key string) int64 {
	raw, present := card[key]
	if !present || raw == nil {
		return 0
	}

	switch v := raw.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0
		}
		if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
			return int64(f)
		}
		return 0
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	case int:
		return int64(v)
	case int64:
		return v
	case bool:
		if v {
			return 1
		}
		return 0
	default:
		return 0
	}
}

func statString(card map[string]any, key string) string {
	raw, present := card[key]
	if !present || raw == nil {
		return ""
	}
	if s, ok := raw.(string); ok {
		return strings.TrimSpace(s)
	}
	return fmt.Sprintf("%v", raw)
}

func FormatUbisoftResponse(card map[string]any) dto.PlayerStats {
	if card == nil {
		return dto.PlayerStats{}
	}

	totalPlaytime := statInt(card, keyTotalPlaytime)
	darkzonePlaytime := statInt(card, keyPlaytimeDarkzone)
	roguePlaytime := statInt(card, keyPlaytimeRogue)
	maxRogueTime := statInt(card, keyMaxRogueTime)

	pvePlaytime := totalPlaytime - darkzonePlaytime

	stats := dto.PlayerStats{
		TimePlayed:                      totalPlaytime,
		TimePlayedDarkZone:              darkzonePlaytime,
		TimePlayedFormatted:             strconv.FormatInt(totalPlaytime, 10),
		TimePlayedDarkZoneFormatted:     strconv.FormatInt(darkzonePlaytime, 10),
		TimePlayedRogue:                 roguePlaytime,
		TimePlayedRogueLongest:          maxRogueTime,
		TimePlayedRogueFormatted:        strconv.FormatInt(roguePlaytime, 10),
		TimePlayedRogueLongestFormatted: strconv.FormatInt(maxRogueTime, 10),
		TimePlayedPve:                   pvePlaytime,
		TimePlayedPveFormatted:          strconv.FormatInt(pvePlaytime, 10),

		KillsPvp:      statInt(card, keySumPvpKills) + statInt(card, keySumDzKills),
		KillsHeadshot: statInt(card, keyHeadshotKills),
		Headshots:     statInt(card, keySumHeadShots),
		RoguesKilled:  statInt(card, keySumPvpKills),
		KillsNpc:      statInt(card, keySumNpcKills) + statInt(card, keySumPveKills),

		LatestGearScore: statInt(card, keyLatestGearScore),
		SumCriticalHits: statInt(card, keySumCriticalHits),
		SumHits:         statInt(card, keySumHits),
		SumSkillKills:   statInt(card, keySumSkillKills),

		EnsnareKills:  statInt(card, keyEnsnareKills),
		BurningKills:  statInt(card, keyBurningKills),
		BleedingKills: statInt(card, keyBleedingKills),
		ShockKills:    statInt(card, keyShockedKills),
		GrenadeKills:  statInt(card, keyGrenadeKills),

		DemolitionistKills: statInt(card, keyDemolitionist),
		GunnerKills:        statInt(card, keyGunner),
		SurvivalistKills:   statInt(card, keySurvivalist),
		SharpshooterKills:  statInt(card, keySharpshooter),
		FirewallKills:      statInt(card, keyFirewall),
		TechnicianKills:    statInt(card, keyTechnician),

		CraftedExotics:    statInt(card, keyCraftedExotics),
		BountiesCompleted: statInt(card, keyBountiesCompleted),
		ProjectsCompleted: statInt(card, keyProjectsCompleted),

		BlackTuskKilled: statInt(card, keyBlackTusk),
		TrueSonsKilled:  statInt(card, keyTrueSons),
		OutcastsKilled:  statInt(card, keyOutcasts),
		HyenasKilled:    statInt(card, keyHyenas),

		ItemsLooted:       statInt(card, keyItemsLooted),
		OpenWorldXp:       statInt(card, keyTotalXpOw),
		DarkZoneXp:        statInt(card, keyTotalXpDz),
		PvpXp:             statInt(card, keyTotalXpPvp),
		ClanXp:            statInt(card, keyTotalXpClan),
		CommendationScore: statInt(card, keyCommendationScore),
		ECredits:          statInt(card, keyECredits),
		LatestWorldTier:   statString(card, keyLatestWorldTier),

		DailySumHeadShots:    statInt(card, keyDailySumHeadShots),
		DailySumCriticalHits: statInt(card, keyDailySumCriticalHits),
		DailyNpcKills:        statInt(card, keyDailyNpcKills),

		DarkzoneLevel: statInt(card, keyDarkzoneLevel),
		ConflictLevel: statInt(card, keyConflictLevel),
	}

	// computes ALL THE KEYS POSSIBLE
	overall := stats.KillsNpc +
		stats.RoguesKilled +
		stats.KillsPvp +
		stats.SumSkillKills +
		stats.EnsnareKills +
		stats.BurningKills +
		stats.BleedingKills +
		stats.ShockKills +
		stats.GrenadeKills +
		stats.DemolitionistKills +
		stats.GunnerKills +
		stats.SurvivalistKills +
		stats.SharpshooterKills +
		stats.FirewallKills +
		stats.TechnicianKills +
		stats.BlackTuskKilled +
		stats.TrueSonsKilled +
		stats.OutcastsKilled +
		stats.HyenasKilled
	stats.OverallKills = &overall

	return stats
}
