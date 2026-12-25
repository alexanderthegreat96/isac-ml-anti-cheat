package httpx

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// shorthand for fmt.Sprintf
func sprintf(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	return fmt.Sprintf(format, args...)
}

// trailingZone strips a trailing Z or +hh:mm / -hh:mm offset, as the regex in
// helpers.convert_datetime did.
var trailingZone = regexp.MustCompile(`(Z|[+-]\d{2}:\d{2})$`)

// datetimeLayouts are the four formats convert_datetime tried, in order.
var datetimeLayouts = []string{
	"2006-01-02T15:04:05.999999",
	"2006-01-02 15:04:05.999999",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
}

// ConvertDatetime parses the timestamp shapes the API has to deal with, after
// discarding any timezone suffix. Port of helpers.convert_datetime.
func ConvertDatetime(value string) (time.Time, error) {
	trimmed := trailingZone.ReplaceAllString(strings.TrimSpace(value), "")
	for _, layout := range datetimeLayouts {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unable to parse datetime string: %s", value)
}

// CalculateIntervalInDays is the fractional day gap between two timestamps,
// which is what the snapshot analysis needs for snapshots hours apart. Port of
// helpers.calculate_interval_in_days, including its 0.0-on-error behaviour.
func CalculateIntervalInDays(a, b time.Time) float64 {
	if a.IsZero() || b.IsZero() {
		return 0.0
	}
	delta := a.Sub(b).Seconds()
	return math.Abs(delta) / 86400
}

// CalculateStatsPerHour ports helpers.calculate_stats_per_hour, keeping the
// 30-day floor and the integer rounding of the original.
func CalculateStatsPerHour(days float64, targetHits int, accuracy float64, rpm int, hours float64) int {
	if days < 30 {
		days = 30
	}
	accuracy = accuracy / 100
	hoursToMins := hours * 60

	if days <= 0 || targetHits <= 0 || rpm <= 0 {
		return 0
	}
	hitsPerHour := (float64(targetHits) / days) / (accuracy * float64(rpm) / hoursToMins)
	return int(math.Round(hitsPerHour))
}

// CalculateStatsPerHourDefaults applies the defaults the Python signature had
// (accuracy 75, rpm 850, hours 8.00), which is how every caller invoked it.
func CalculateStatsPerHourDefaults(days float64, targetHits int) int {
	return CalculateStatsPerHour(days, targetHits, 75, 850, 8.00)
}

// ConvertToTitleCase turns snake_case into Title Case. Port of
// helpers.convert_to_title_case.
func ConvertToTitleCase(input string) string {
	words := strings.Split(input, "_")
	for i, word := range words {
		if word == "" {
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + strings.ToLower(word[1:])
	}
	return strings.Join(words, " ")
}

// ConvertToInt parses an integer, returning 0 for anything unparseable, which
// is what helpers.convert_to_int did.
func ConvertToInt(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case nil:
		return 0
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(fmt.Sprintf("%v", value)))
	if err != nil {
		return 0
	}
	return parsed
}

// IsNegativeNumber ports helpers.is_negative_number: non-numeric input is not
// negative rather than an error.
func IsNegativeNumber(value any) bool {
	switch v := value.(type) {
	case int:
		return v < 0
	case int64:
		return v < 0
	case float64:
		return v < 0
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return false
		}
		return parsed < 0
	default:
		return false
	}
}

// FormatDecimalToString renders a number with two decimals, falling back to
// "0.00". Port of helpers.format_decimal_to_string.
func FormatDecimalToString(value any) string {
	switch v := value.(type) {
	case float64:
		return fmt.Sprintf("%.2f", v)
	case float32:
		return fmt.Sprintf("%.2f", float64(v))
	case int:
		return fmt.Sprintf("%.2f", float64(v))
	case int64:
		return fmt.Sprintf("%.2f", float64(v))
	default:
		return "0.00"
	}
}
