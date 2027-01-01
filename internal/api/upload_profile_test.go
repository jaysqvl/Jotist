package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jaysqvl/Jotist/internal/models"
	"github.com/jaysqvl/Jotist/internal/repository"

	"github.com/stretchr/testify/require"
)

func submitProfileFixture(t *testing.T) (*Handler, *models.TranscriptionProfile, func() (int, models.TranscriptionJob)) {
	t.Helper()
	h, db, session, token := uploadCompletionFixture(t, models.UploadKindSubmit)
	require.NoError(t, db.AutoMigrate(&models.TranscriptionProfile{}, &models.AdaptiveProfileRevision{}, &models.AdaptivePlanSelection{}, &models.AdaptiveLearnedPlan{}))
	h.profileRepo = repository.NewProfileRepository(db)
	profile := &models.TranscriptionProfile{Name: "Meetings", Parameters: defaultTranscriptionParams()}
	profile.Parameters.AdaptivePolicy = &models.AdaptiveExecutionPolicy{Learn: true}
	require.NoError(t, h.profileRepo.Create(context.Background(), profile))
	require.NoError(t, db.Model(&session).Update("profile_id", profile.ID).Error)
	return h, profile, func() (int, models.TranscriptionJob) {
		w := completeFixtureUpload(h, session.ID, token)
		var response, stored models.TranscriptionJob
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		if response.ID != "" {
			require.NoError(t, db.First(&stored, "id = ?", response.ID).Error)
		}
		return w.Code, stored
	}
}

func TestSubmitUploadKeepsProfileLearningSnapshot(t *testing.T) {
	_, profile, complete := submitProfileFixture(t)
	status, job := complete()
	require.Equal(t, http.StatusOK, status)
	require.NotNil(t, job.Parameters.AdaptivePolicy)
	require.True(t, job.Parameters.AdaptivePolicy.SnapshotTaken)
	require.Equal(t, profile.ID, job.Parameters.AdaptivePolicy.ProfileID)
}

func TestSubmitUploadRechecksProfileOnCompletion(t *testing.T) {
	h, profile, complete := submitProfileFixture(t)
	profile.Parameters.IsMultiTrackEnabled = true
	require.NoError(t, h.profileRepo.Update(context.Background(), profile))
	status, _ := complete()
	require.Equal(t, http.StatusBadRequest, status, "the profile changed while the audio was uploading")

	profile.Parameters.IsMultiTrackEnabled = false
	require.NoError(t, h.profileRepo.Update(context.Background(), profile))
	status, _ = complete()
	require.Equal(t, http.StatusOK, status, "the uploaded audio is still there to retry with")
}
