package handler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInclusiveCalendarRange(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)

	start, until, err := inclusiveCalendarRange(now, "2026-12-01", "2026-12-12")
	require.NoError(t, err)
	require.Equal(t, "2026-12-01", start.Format(time.DateOnly))
	require.Equal(t, "2026-12-13", until.Format(time.DateOnly))
	require.Equal(t, "Africa/Tunis", start.Location().String())

	_, _, err = inclusiveCalendarRange(now, "2026-12-10", "2026-12-01")
	require.Error(t, err)
	_, _, err = inclusiveCalendarRange(now, "2026-12-01", "2026-12-20")
	require.Error(t, err)
	_, _, err = inclusiveCalendarRange(now, "2026-12-01", "")
	require.Error(t, err)
	_, _, err = inclusiveCalendarRange(now, "2024-01-01", "2025-06-01")
	require.Error(t, err)
}

func TestResolveStatsWindow(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	start, until, err := resolveStatsWindow(now, "", "", "30")
	require.NoError(t, err)
	require.Equal(t, "2026-11-13", start.Format(time.DateOnly))
	require.Equal(t, "2026-12-13", until.Format(time.DateOnly))

	start, until, err = resolveStatsWindow(now, "2026-12-01", "2026-12-10", "7")
	require.NoError(t, err)
	require.Equal(t, "2026-12-01", start.Format(time.DateOnly))
	require.Equal(t, "2026-12-11", until.Format(time.DateOnly))

	_, _, err = resolveStatsWindow(now, "", "", "abc")
	require.Error(t, err)
}
