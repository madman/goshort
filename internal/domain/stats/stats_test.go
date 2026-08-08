package stats_test

import (
	"testing"
	"time"

	"github.com/madman/goshort/internal/domain/stats"
)

func TestTruncateToMinute(t *testing.T) {
	input := time.Date(2026, 8, 8, 19, 45, 33, 123456789, time.FixedZone("UTC+3", 3*3600))
	expected := time.Date(2026, 8, 8, 16, 45, 0, 0, time.UTC)

	actual := stats.TruncateToMinute(input)

	if !actual.Equal(expected) {
		t.Errorf("expected %v, got %v", expected, actual)
	}
	if actual.Location() != time.UTC {
		t.Errorf("expected UTC location, got %v", actual.Location())
	}
}

func TestStatsQuery_Validate(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name    string
		query   stats.StatsQuery
		wantErr error
	}{
		{
			name: "valid query",
			query: stats.StatsQuery{
				ShortCode: "aZ4m81Qx",
				From:      now.Add(-1 * time.Hour),
				To:        now,
			},
			wantErr: nil,
		},
		{
			name: "empty short code",
			query: stats.StatsQuery{
				ShortCode: "",
				From:      now.Add(-1 * time.Hour),
				To:        now,
			},
			wantErr: stats.ErrEmptyShortCode,
		},
		{
			name: "invalid time range (from after to)",
			query: stats.StatsQuery{
				ShortCode: "aZ4m81Qx",
				From:      now,
				To:        now.Add(-1 * time.Hour),
			},
			wantErr: stats.ErrInvalidTimeRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.query.Validate()
			if err != tt.wantErr {
				t.Errorf("expected error %v, got %v", tt.wantErr, err)
			}
		})
	}
}
