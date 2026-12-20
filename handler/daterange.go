package handler

import (
	"fmt"
	"strconv"
	"time"
)

func tunisLocation() *time.Location {
	loc, err := time.LoadLocation("Africa/Tunis")
	if err != nil {
		return time.FixedZone("Africa/Tunis", 3600)
	}
	return loc
}

func civilToday(now time.Time, loc *time.Location) time.Time {
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

// inclusiveCalendarRange parses inclusive civil dates (YYYY-MM-DD) in Africa/Tunis
// and returns the half-open interval [start, until).
func inclusiveCalendarRange(now time.Time, from, to string) (time.Time, time.Time, error) {
	loc := tunisLocation()
	if from == "" || to == "" {
		return time.Time{}, time.Time{}, fmt.Errorf("les deux dates sont requises")
	}
	start, err := time.ParseInLocation(time.DateOnly, from, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("date de début invalide")
	}
	endDay, err := time.ParseInLocation(time.DateOnly, to, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("date de fin invalide")
	}
	if endDay.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("la date de fin précède la date de début")
	}
	if endDay.After(civilToday(now, loc)) {
		return time.Time{}, time.Time{}, fmt.Errorf("la date de fin ne peut pas être dans le futur")
	}
	until := endDay.AddDate(0, 0, 1)
	days := int(until.Sub(start) / (24 * time.Hour))
	if days < 1 || days > 366 {
		return time.Time{}, time.Time{}, fmt.Errorf("la période doit couvrir entre 1 et 366 jours")
	}
	return start, until, nil
}

func rollingDaysRange(now time.Time, days int) (time.Time, time.Time) {
	loc := tunisLocation()
	if days < 1 {
		days = 30
	}
	if days > 366 {
		days = 366
	}
	until := civilToday(now, loc).AddDate(0, 0, 1)
	return until.AddDate(0, 0, -days), until
}

// resolveStatsWindow reads an inclusive from/to range, or falls back to a day count.
func resolveStatsWindow(now time.Time, from, to, daysQuery string) (time.Time, time.Time, error) {
	if from != "" || to != "" {
		return inclusiveCalendarRange(now, from, to)
	}
	days := 30
	if daysQuery != "" {
		n, err := strconv.Atoi(daysQuery)
		if err != nil || n <= 0 {
			return time.Time{}, time.Time{}, fmt.Errorf("période invalide")
		}
		days = n
	}
	start, until := rollingDaysRange(now, days)
	return start, until, nil
}
