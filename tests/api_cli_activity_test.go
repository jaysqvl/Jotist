package tests

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"github.com/jaysqvl/Jotist/internal/models"
)

func (suite *APIHandlerTestSuite) recordings(query string) []models.TranscriptionJob {
	w := suite.makeAuthenticatedRequest(http.MethodGet, "/api/v1/transcription/list"+query, nil, true)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	var response struct {
		Jobs []models.TranscriptionJob `json:"jobs"`
	}
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &response))
	return response.Jobs
}

// webListing returns the recording IDs in the Web tab.
func (suite *APIHandlerTestSuite) webListing() []string {
	ids := []string{}
	for _, job := range suite.recordings("?source=web") {
		ids = append(ids, job.ID)
	}
	return ids
}

// cliListing returns the CLI tab's recordings as recording ID -> device names.
func (suite *APIHandlerTestSuite) cliListing() map[string][]string {
	listing := map[string][]string{}
	for _, job := range suite.recordings("?source=cli&sort_by=cli_activity") {
		for _, activity := range job.CLIActivity {
			listing[job.ID] = append(listing[job.ID], activity.Device)
		}
	}
	return listing
}

func (suite *APIHandlerTestSuite) requestWithHeaders(method, path string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	req, err := http.NewRequest(method, path, bytes.NewReader(body))
	suite.Require().NoError(err)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	req.RemoteAddr = "192.0.2.10:50000"
	w := httptest.NewRecorder()
	suite.router.ServeHTTP(w, req)
	return w
}

func (suite *APIHandlerTestSuite) uploadAs(headers map[string]string) string {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("audio", "meeting.mp3")
	suite.Require().NoError(err)
	_, err = part.Write([]byte("audio"))
	suite.Require().NoError(err)
	suite.Require().NoError(writer.Close())
	request := map[string]string{"Content-Type": writer.FormDataContentType()}
	for name, value := range headers {
		request[name] = value
	}
	w := suite.requestWithHeaders(http.MethodPost, "/api/v1/transcription/upload", body.Bytes(), request)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	var job models.TranscriptionJob
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &job))
	return job.ID
}

func (suite *APIHandlerTestSuite) TestWebAndCLITabsSplitTheRecordings() {
	cliToken, err := suite.helper.AuthService.GenerateLongLivedToken(suite.helper.TestUser)
	suite.Require().NoError(err)
	web := map[string]string{"Authorization": "Bearer " + suite.helper.TestToken}
	olderCLI := map[string]string{"Authorization": "Bearer " + cliToken}
	agent := map[string]string{"Authorization": "Bearer " + cliToken, "X-Jotist-CLI-Device": "offsite-agent"}

	fromWeb := suite.uploadAs(web)
	fromAPIKey := suite.uploadAs(map[string]string{"X-API-Key": suite.helper.TestAPIKey})
	fromOlderCLI := suite.uploadAs(olderCLI)
	fromAgent := suite.uploadAs(agent)
	suite.Equal(map[string][]string{fromOlderCLI: {""}, fromAgent: {"offsite-agent"}}, suite.cliListing())
	for _, job := range suite.recordings("?source=cli") {
		suite.Equal("192.0.2.10", job.CLIActivity[0].Address, "every stamp has the connecting address")
	}
	suite.ElementsMatch([]string{fromWeb, fromAPIKey}, suite.webListing())

	// Transcribing a web upload from the CLI moves it to the CLI tab. Reading it does not.
	run := []byte(`{"parameters":{"model_family":"whisper","model":"tiny"}}`)
	w := suite.requestWithHeaders(http.MethodGet, "/api/v1/transcription/"+fromWeb+"/status", nil, agent)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	suite.NotContains(suite.cliListing(), fromWeb)
	w = suite.requestWithHeaders(http.MethodPost, "/api/v1/transcription/missing/queue", run, agent)
	suite.Require().Equal(http.StatusNotFound, w.Code, w.Body.String())
	w = suite.requestWithHeaders(http.MethodPost, "/api/v1/transcription/"+fromWeb+"/queue", run, agent)
	suite.Require().Equal(http.StatusCreated, w.Code, w.Body.String())
	w = suite.requestWithHeaders(http.MethodPost, "/api/v1/transcription/"+fromOlderCLI+"/start", []byte(`{"model":"tiny"}`), agent)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	suite.Equal(map[string][]string{
		fromWeb:      {"offsite-agent"},
		fromOlderCLI: {"offsite-agent", ""},
		fromAgent:    {"offsite-agent"},
	}, suite.cliListing())
	suite.Equal([]string{fromAPIKey}, suite.webListing())

	// The tab counts ask for the total alone.
	w = suite.makeAuthenticatedRequest(http.MethodGet, "/api/v1/transcription/list?source=cli&limit=0", nil, true)
	suite.Equal(http.StatusOK, w.Code)
	suite.JSONEq(`{"jobs":[],"pagination":{"page":1,"limit":0,"total":3,"pages":0}}`, w.Body.String())

	w = suite.makeAuthenticatedRequest(http.MethodGet, "/api/v1/transcription/list?source=phone", nil, true)
	suite.Equal(http.StatusBadRequest, w.Code, w.Body.String())

	// A client that syncs one tab still has to learn about deletions.
	w = suite.requestWithHeaders(http.MethodDelete, "/api/v1/transcription/"+fromAgent, nil, web)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	suite.NotContains(suite.cliListing(), fromAgent)
	suite.Equal([]string{fromAPIKey}, suite.webListing())
	for _, source := range []string{"web", "cli"} {
		var deleted []string
		for _, job := range suite.recordings("?updated_after=2020-01-01T00:00:00Z&source=" + source) {
			if job.DeletedAt.Valid {
				deleted = append(deleted, job.ID)
			}
		}
		suite.Contains(deleted, fromAgent, source)
	}
}

func (suite *APIHandlerTestSuite) TestCLIStampsResumableUploadsImportsAndResumedRuns() {
	cliToken, err := suite.helper.AuthService.GenerateLongLivedToken(suite.helper.TestUser)
	suite.Require().NoError(err)
	asCLI := func(path string, body []byte, uploadToken string) string {
		w := suite.requestWithHeaders(http.MethodPost, "/api/v1/transcription/"+path, body, map[string]string{
			"Authorization": "Bearer " + cliToken, "X-Jotist-CLI-Device": "laptop", "X-Upload-Token": uploadToken,
		})
		suite.Require().Contains([]int{http.StatusOK, http.StatusAccepted}, w.Code, w.Body.String())
		var job models.TranscriptionJob
		suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &job))
		return job.ID
	}

	audio := []byte("hello-world")
	session := suite.createAudioUploadSession(audio, "resumable.mp3")
	suite.uploadAllChunks(session, audio)
	resumable := asCLI("uploads/"+session.ID+"/complete", nil, session.Token)

	// Stands in for yt-dlp, which writes the file named by --output.
	tools := suite.T().TempDir()
	script := "#!/bin/sh\nwhile [ \"$1\" != --output ]; do shift; done\nprintf audio > \"${2%.*}.mp3\"\n"
	suite.Require().NoError(os.WriteFile(filepath.Join(tools, "yt-dlp"), []byte(script), 0o755))
	suite.T().Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	imported := asCLI("youtube", []byte(`{"url":"https://www.youtube.com/watch?v=abc123","title":"Talk"}`), "")

	resumed := suite.uploadAs(map[string]string{"X-API-Key": suite.helper.TestAPIKey})
	run := models.TranscriptionJobExecution{TranscriptionJobID: resumed, StartedAt: time.Now(), Status: models.StatusPending, RecoveryVersion: 1, RecoveryState: "pending"}
	suite.Require().NoError(suite.helper.DB.Create(&run).Error)
	suite.Equal([]string{resumed}, suite.webListing())
	asCLI(resumed+"/runs/"+run.ID+"/resume", nil, "")

	suite.Equal(map[string][]string{resumable: {"laptop"}, imported: {"laptop"}, resumed: {"laptop"}}, suite.cliListing())
	suite.Empty(suite.webListing())
}

func (suite *APIHandlerTestSuite) TestSubmitUploadStartsSavedProfile() {
	hfToken := "submit-profile-hf-secret"
	profile := &models.TranscriptionProfile{Name: "Meetings", Parameters: models.WhisperXParams{
		ModelFamily: "openai", Model: "whisper-1", Device: "cpu", Diarize: true, DiarizeModel: "pyannote", HfToken: &hfToken, HFTokenSource: "custom",
	}}
	suite.Require().NoError(suite.helper.DB.Create(profile).Error)
	audio := []byte("hello-world")
	create := func(kind, profileID string) *httptest.ResponseRecorder {
		return suite.makeAuthenticatedRequest(http.MethodPost, "/api/v1/transcription/uploads", map[string]any{
			"kind": kind, "title": "Planning", "profile_id": profileID, "parameters": map[string]any{"model": "client-overwrite"},
			"files": []map[string]any{{"id": "audio", "role": "audio", "name": "planning.mp3", "size": len(audio)}},
		}, true)
	}

	// Mistakes are reported before the audio is sent.
	w := create("submit", "missing")
	suite.Equal(http.StatusBadRequest, w.Code, w.Body.String())
	suite.Contains(w.Body.String(), "Profile not found")
	w = create("audio", profile.ID)
	suite.Equal(http.StatusBadRequest, w.Code, w.Body.String())

	w = create("submit", profile.ID)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	var session struct {
		testUploadSessionResponse
		ProfileID string `json:"profile_id"`
	}
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &session))
	suite.Equal(profile.ID, session.ProfileID, "clients rely on this echo to detect servers that ignore profiles")
	suite.uploadAllChunks(session.testUploadSessionResponse, audio)
	w = suite.completeUploadSession(session.testUploadSessionResponse)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())
	suite.NotContains(w.Body.String(), hfToken)

	var response models.TranscriptionJob
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &response))
	var stored models.TranscriptionJob
	suite.Require().NoError(suite.helper.DB.First(&stored, "id = ?", response.ID).Error)
	suite.Equal(models.StatusPending, stored.Status)
	suite.Equal("Planning", *stored.Title)
	suite.Equal("whisper-1", stored.Parameters.Model, "the saved profile wins over parameters sent with it")
	suite.True(stored.Diarization)
	suite.Require().NotNil(stored.Parameters.HfToken)
	suite.Equal(hfToken, *stored.Parameters.HfToken)
}
