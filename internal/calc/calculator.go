// This implementation
// Is responsible for doing various math operations on the player
// stats

package calc

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// interval and divisor intervals
// are utilized for playtime scaling for accounts
// under 1k hours

// interval is one band of the playtime-scaling table.
type interval struct {
	min        int
	max        int
	multiplier float64
}

// divisorIntervals scales per-hour rates against playtime, so a player with
// few hours is not judged by the same yardstick as a veteran. Identical in
// both calculators.
var divisorIntervals = []interval{
	{0, 100, 3.0},
	{100, 200, 2.5},
	{200, 300, 2.0},
	{300, 400, 1.5},
	{400, 600, 1.2},
	{600, 800, 1.1},
}

// divisorFor returns the scaled divisor for a playtime in hours. Above 800
// hours no multiplier applies.
func divisorFor(timePlayedHours int) float64 {
	for _, band := range divisorIntervals {
		if timePlayedHours >= band.min && timePlayedHours < band.max {
			return float64(timePlayedHours) * band.multiplier
		}
	}
	return float64(timePlayedHours)
}

// percentages computed
type Percentages struct {
	PercentageOfHeadshots int    `json:"percentageOfHeadshots"`
	PercentageOfBodyshots int    `json:"percentageOfBodyshots"`
	TotalHeadshots        int64  `json:"totalHeadshots"`
	TotalBodyshots        int64  `json:"totalBodyshots"`
	BsToHsRatio           string `json:"bsToHsRatio"`
	HsToBsRatio           string `json:"hsToBsRatio"`
}

type Calculator struct {
	TimePlayedTotal int
	Headshots       int64
	SumHits         int64
	SumCriticalHits int64
	Bodyshots       int64
}

func New(timePlayedSeconds, headshots, sumHits, sumCriticalHits int64) *Calculator {
	hours := 0
	if timePlayedSeconds > 0 {
		hours = int(timePlayedSeconds / 3600)
	}

	c := &Calculator{
		TimePlayedTotal: hours,
		Headshots:       headshots,
		SumHits:         sumHits,
		SumCriticalHits: sumCriticalHits,
	}
	if c.SumHits > c.Headshots {
		c.Bodyshots = c.SumHits - c.Headshots
	}
	return c
}

func (c *Calculator) divisor() float64 { return divisorFor(c.TimePlayedTotal) }

func (c *Calculator) scaled(numerator int64) int64 {
	divisor := c.divisor()
	if divisor <= 0 {
		return 0
	}
	return int64(math.Floor(float64(numerator) / divisor))
}

func (c *Calculator) ScaledHitsPerHour() int64 { return c.scaled(c.SumHits) }

func (c *Calculator) ScaledCriticalHitsPerHour() int64 { return c.scaled(c.SumCriticalHits) }

func (c *Calculator) ScaledHeadshotsPerHour() int64 { return c.scaled(c.Headshots) }

func (c *Calculator) ScaledBodyshotsPerHour() int64 { return c.scaled(c.Bodyshots) }

func (c *Calculator) BodyshotsPerHour() int64 {
	if c.TimePlayedTotal != 0 && c.Bodyshots != 0 {
		if c.Bodyshots > int64(c.TimePlayedTotal) {
			return c.ScaledBodyshotsPerHour()
		}
		return 0
	}
	return 0
}

func (c *Calculator) HeadshotsPerHour() int64 {
	if c.TimePlayedTotal > 0 && c.Headshots > 0 {
		return c.ScaledHeadshotsPerHour()
	}
	return 0
}

func (c *Calculator) WeaponHitsPerHour() int64 {
	if c.TimePlayedTotal > 0 && c.SumHits > 0 && c.SumHits > int64(c.TimePlayedTotal) {
		return c.ScaledHitsPerHour()
	}
	return 0
}

func (c *Calculator) CriticalHitsPerHour() int64 {
	if c.TimePlayedTotal > 0 && c.SumCriticalHits > 0 &&
		c.SumCriticalHits > int64(c.TimePlayedTotal) {
		return c.ScaledCriticalHitsPerHour()
	}
	return 0
}

// Algorithm that aproximates headshot kills based on a couple of input params
// of headshot kills, since the Connect API does not report them directly.
// PS: it does report it directly, but on a different endpoint
// I do not want to mess up the response mapping structure from them
// so I am using it like this
//
//	H = (T / A) * P * (headshots / T) * A
//
// where T is total kills, A is average bullets to kill and P is crit chance.
func CalculateTotalHeadshotKills(totalKills, totalHeadshots int64, avgBulletsToKill, avgCritChance float64) int64 {
	if totalKills == 0 || totalHeadshots == 0 {
		return 0
	}
	if avgBulletsToKill == 0 {
		return 0
	}
	value := (float64(totalKills) / avgBulletsToKill) *
		(avgCritChance / 100) *
		(float64(totalHeadshots) / float64(totalKills)) *
		avgBulletsToKill
	return int64(math.Ceil(value))
}

// default is 50 bullets and 30 crit chance
func CalculateTotalHeadshotKillsDefaults(totalKills, totalHeadshots int64) int64 {
	return CalculateTotalHeadshotKills(totalKills, totalHeadshots, 50, 30)
}

// percentage compute
func (c *Calculator) CalculatePercentages() *Percentages {
	if c.TimePlayedTotal == 0 || c.Headshots == 0 || c.SumHits == 0 {
		return nil
	}
	if c.TimePlayedTotal <= 0 || c.Headshots <= 0 || c.SumHits <= 0 {
		return nil
	}
	if c.SumHits <= c.Headshots {
		return nil
	}

	percentageOfHeadshots := int(math.Ceil((float64(c.Headshots) / float64(c.SumHits)) * 100))
	percentageOfBodyshots := int(math.Ceil(float64(100 - percentageOfHeadshots)))
	totalBodyshots := c.SumHits - c.Headshots

	return &Percentages{
		PercentageOfHeadshots: percentageOfHeadshots,
		PercentageOfBodyshots: percentageOfBodyshots,
		TotalHeadshots:        c.Headshots,
		TotalBodyshots:        totalBodyshots,
		BsToHsRatio:           fmt.Sprintf("%.2f", float64(totalBodyshots)/float64(c.Headshots)),
		HsToBsRatio:           fmt.Sprintf("%.2f", float64(c.Headshots)/float64(totalBodyshots+1)),
	}
}

// The implementation below is not really used
// It comes as a legacy feature which ISAC used to have
// since we have access to raw playtime, we do not need to
// do string parsing, but it's here, if ever needed
var (
	nonAlnum    = regexp.MustCompile(`[^a-zA-Z0-9]`)
	hoursPart   = regexp.MustCompile(`(\d+)h`)
	minutesPart = regexp.MustCompile(`(\d+)m`)
	secondsPart = regexp.MustCompile(`(\d+)s`)
)

// example input: 1212h 31m
// result: 1212
func TimeUnitConvertToHours(input string) int {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return 0
	}

	if n, err := strconv.Atoi(trimmed); err == nil {
		return n
	}

	cleaned := nonAlnum.ReplaceAllString(trimmed, "")

	hours := firstGroupInt(hoursPart, cleaned)
	minutes := firstGroupInt(minutesPart, cleaned)
	seconds := firstGroupInt(secondsPart, cleaned)

	total := float64(hours) + (float64(minutes) / 60) + (float64(seconds) / 3600)
	return int(math.Round(total))
}

func firstGroupInt(re *regexp.Regexp, s string) int {
	match := re.FindStringSubmatch(s)
	if len(match) < 2 {
		return 0
	}
	n, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return n
}

func FormatSecondsToHHMMSS(seconds int64) string {
	if seconds <= 0 {
		return "0 h"
	}
	hours := seconds / 3600
	seconds %= 3600
	minutes := seconds / 60
	seconds %= 60
	return fmt.Sprintf("%02dh %02dm %02ds", hours, minutes, seconds)
}

func FormatSecondsToHours(seconds int64) int64 {
	if seconds <= 0 {
		return 0
	}
	return seconds / 3600
}
