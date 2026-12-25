package statsprocessor

import (
	"encoding/json"
	"testing"

	"github.com/alexanderdth/isac-ml-anti-cheat/internal/ubi"
)

// liveStatsEntry is a trimmed capture of a real Ubi-Go /stats data entry.
const liveStatsEntry = `{
	"cached": true,
	"profileId": "8070bc50-2270-46af-ba81-d62b6d7f9a6f",
	"stats": {
		"LatestGearScore": {"endDate": null, "lastModified": "2026-12-07T17:29:43.521Z", "obj": {}, "startDate": "2019-01-24T07:49:00.008Z", "value": "0"},
		"LatestLevel.rankType.NormalXP": {"endDate": null, "obj": {}, "value": "40"},
		"LatestWalletBalanceSplit.currencyName.E-Credits": {"endDate": null, "obj": {}, "value": "100"},
		"LatestWorldTier": {"endDate": null, "obj": {}, "value": "Tier 5"},
		"MaxRogueTime": {"endDate": null, "obj": {}, "value": "0"},
		"SumCriticalHits": {"endDate": null, "obj": {}, "value": "633"},
		"SumDzKills": {"endDate": null, "obj": {}, "value": "0"},
		"SumHeadShots": {"endDate": null, "obj": {}, "value": "750"},
		"SumHits": {"endDate": null, "obj": {}, "value": "7946"},
		"SumItemsLooted": {"endDate": null, "obj": {}, "value": "174"},
		"SumNpcKills": {"endDate": null, "obj": {}, "value": "597"},
		"SumPveKills": {"endDate": null, "obj": {}, "value": "592"},
		"SumPvpKills": {"endDate": null, "obj": {}, "value": "0"},
		"SumSkillKills": {"endDate": null, "obj": {}, "value": "54"},
		"TotalAbsolutePlaytime": {"endDate": null, "obj": {}, "value": "79686"},
		"TotalPlaytimeDarkzone": {"endDate": null, "obj": {}, "value": "4943"},
		"TotalPlaytimeRogue": {"endDate": null, "obj": {}, "value": "0"},
		"TotalXpDz": {"endDate": null, "obj": {}, "value": "10047"},
		"TotalXpOw": {"endDate": null, "obj": {}, "value": "313364159"},
		"headshotKills": {"endDate": null, "obj": {}, "value": "180"},
		"bleedingKills": {"endDate": null, "obj": {}, "value": "6"},
		"burningKills": {"endDate": null, "obj": {}, "value": "19"},
		"shockedKills": {"endDate": null, "obj": {}, "value": "8"},
		"factionKills.npcFaction.Blackbloc": {"endDate": null, "obj": {}, "value": "49"},
		"factionKills.npcFaction.Endgame": {"endDate": null, "obj": {}, "value": "16"},
		"factionKills.npcFaction.Militia": {"endDate": null, "obj": {}, "value": "1"},
		"weaponNameKills.weaponName.player_grenade_landing": {"endDate": null, "obj": {}, "value": "40"}
	}
}`

func decodeLiveStats(t *testing.T) *ubi.PlayerStats {
	t.Helper()
	var entry ubi.PlayerStats
	if err := json.Unmarshal([]byte(liveStatsEntry), &entry); err != nil {
		t.Fatalf("decoding /stats entry: %v", err)
	}
	return &entry
}

func TestStatsToCardFlattensValues(t *testing.T) {
	card := StatsToCard(decodeLiveStats(t))

	if got := card["SumHeadShots"]; got != "750" {
		t.Errorf("SumHeadShots = %v, want \"750\"", got)
	}
	if got := card["LatestWalletBalanceSplit.currencyName.E-Credits"]; got != "100" {
		t.Errorf("dotted key = %v, want \"100\"", got)
	}
}

// The mapped card must format exactly as the equivalent statscard would.
func TestStatsToCardMatchesStatscardContract(t *testing.T) {
	statscard := map[string]any{}
	for name, stat := range decodeLiveStats(t).Stats {
		statscard[name] = stat.Value
	}
	// Stats the statscard sent as "" are simply absent from /stats.
	statscard["CraftedItemsExotic.itemQuality.9"] = ""
	statscard["LatestLevel.rankType.DarkZoneXP"] = ""
	statscard["specializationEquipCount.name.playerspecialization_gunner"] = ""

	want := FormatUbisoftResponse(statscard)
	got := FormatUbisoftResponse(StatsToCard(decodeLiveStats(t)))

	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(got)
	if string(wantJSON) != string(gotJSON) {
		t.Errorf("formatted stats differ:\n got %s\nwant %s", gotJSON, wantJSON)
	}

	if got.TimePlayed != 79686 || got.TimePlayedPve != 79686-4943 {
		t.Errorf("playtime = %d / pve %d", got.TimePlayed, got.TimePlayedPve)
	}
	if got.KillsHeadshot != 180 {
		t.Errorf("KillsHeadshot = %d, want the real headshotKills counter", got.KillsHeadshot)
	}
	if got.KillsNpc != 597+592 || got.HyenasKilled != 49 || got.LatestWorldTier != "Tier 5" {
		t.Errorf("unexpected mapping: %+v", got)
	}
}

func TestStatsToCardUnknownProfile(t *testing.T) {
	stats := FormatUbisoftResponse(StatsToCard(&ubi.PlayerStats{Stats: map[string]ubi.StatValue{}}))
	if stats.TimePlayed != 0 {
		t.Errorf("TimePlayed = %d, want 0 so processing falls back / skips", stats.TimePlayed)
	}
	if StatsToCard(nil) != nil {
		t.Error("nil entry must map to a nil card")
	}
}
