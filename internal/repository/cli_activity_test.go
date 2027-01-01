package repository

import (
	"context"
	"testing"
	"time"

	"github.com/jaysqvl/Jotist/internal/models"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCLIActivityFiltersAndOrdersRecordings(t *testing.T) {
	ctx := context.Background()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.TranscriptionJob{}, &models.CLIActivity{}))
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i, title := range []string{"standup", "interview", "web only"} {
		require.NoError(t, db.Create(&models.TranscriptionJob{
			ID: title, Title: &title, AudioPath: title + ".wav", Status: models.StatusCompleted, CreatedAt: base.Add(time.Duration(i) * time.Hour),
		}).Error)
	}
	repo := NewJobRepository(db)
	list := func(search, source string) ([]models.TranscriptionJob, int64) {
		t.Helper()
		jobs, total, err := repo.ListWithParams(ctx, 0, 10, "cli_activity", "desc", search, nil, source)
		require.NoError(t, err)
		return jobs, total
	}

	require.NoError(t, RecordCLIActivity(ctx, db, "standup", "laptop", "192.0.2.1"))
	require.NoError(t, RecordCLIActivity(ctx, db, "interview", "", "192.0.2.3"))
	require.NoError(t, RecordCLIActivity(ctx, db, "standup", "agent", "192.0.2.2"))

	jobs, total := list("", "cli")
	require.Equal(t, int64(2), total)
	require.Equal(t, []string{"standup", "interview"}, jobIDs(jobs), "the newest CLI request comes first, not the newest recording")
	require.Len(t, jobs[0].CLIActivity, 2)
	require.Equal(t, "agent", jobs[0].CLIActivity[0].Device, "devices are listed newest first")
	require.Equal(t, "192.0.2.2", jobs[0].CLIActivity[0].Address)
	require.Equal(t, "", jobs[1].CLIActivity[0].Device)

	// The search has its own OR and must not widen the source filter.
	_, total = list("web", "cli")
	require.Zero(t, total)
	_, total = list("standup", "web")
	require.Zero(t, total)
	jobs, total = list("interview", "cli")
	require.Equal(t, int64(1), total)
	require.Equal(t, []string{"interview"}, jobIDs(jobs))

	// A repeat request moves the recording up and updates the device's address.
	first := jobs[0].CLIActivity[0].FirstRequestAt
	require.NoError(t, RecordCLIActivity(ctx, db, "interview", "", "198.51.100.4"))
	jobs, _ = list("", "cli")
	require.Equal(t, []string{"interview", "standup"}, jobIDs(jobs))
	require.Len(t, jobs[0].CLIActivity, 1)
	require.Equal(t, "198.51.100.4", jobs[0].CLIActivity[0].Address)
	require.True(t, jobs[0].CLIActivity[0].FirstRequestAt.Equal(first))
	require.True(t, jobs[0].CLIActivity[0].LastRequestAt.After(first))

	jobs, total = list("", "web")
	require.Equal(t, int64(1), total)
	require.Equal(t, []string{"web only"}, jobIDs(jobs))

	jobs, total = list("", "")
	require.Equal(t, int64(3), total)
	require.Equal(t, "web only", jobs[2].ID)
	require.Empty(t, jobs[2].CLIActivity)
}
