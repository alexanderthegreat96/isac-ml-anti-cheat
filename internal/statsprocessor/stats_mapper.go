package statsprocessor

import "github.com/alexanderdth/isac-ml-anti-cheat/internal/ubi"

// StatsToCard maps a /stats entry onto the flat statscard contract
// (stat name -> raw value) that FormatUbisoftResponse reads.
//
// Both Ubi-Go endpoints use the same Ubisoft stat names; /stats only wraps each
// value in an object with its date range and omits stats that were never
// recorded, where the statscard sent an empty string. Both read as 0 in
// statInt, so the formatted PlayerStats are unchanged.
func StatsToCard(entry *ubi.PlayerStats) map[string]any {
	if entry == nil {
		return nil
	}

	card := make(map[string]any, len(entry.Stats))
	for name, stat := range entry.Stats {
		card[name] = stat.Value
	}
	return card
}
