package repository

import (
	"context"
	"time"

	"github.com/jaysqvl/Jotist/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RecordCLIActivity stamps a recording with the device that asked for work on it
// and the address it connected from. A repeat request updates the device's stamp.
func RecordCLIActivity(ctx context.Context, db *gorm.DB, jobID, device, address string) error {
	now := time.Now()
	return retryDatabaseContention(ctx, func() error {
		return db.WithContext(ctx).Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "transcription_job_id"}, {Name: "device"}},
			DoUpdates: clause.AssignmentColumns([]string{"address", "last_request_at"}),
		}).Create(&models.CLIActivity{
			TranscriptionJobID: jobID,
			Device:             device,
			Address:            address,
			FirstRequestAt:     now,
			LastRequestAt:      now,
		}).Error
	})
}
