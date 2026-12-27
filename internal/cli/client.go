package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const maxCLIResponseBytes int64 = 1024 * 1024

var uploadHTTPClient = &http.Client{Timeout: 5 * time.Minute, CheckRedirect: checkRedirect}

// Chunks are 50 MB by default, which takes a while on a slow connection.
var chunkHTTPClient = &http.Client{Timeout: 30 * time.Minute, CheckRedirect: checkRedirect}

// checkRedirect lets a server move its own clients from http to https. Any other
// redirect could send recordings and the login to someone else.
func checkRedirect(req *http.Request, via []*http.Request) error {
	from := via[0]
	if len(via) == 1 && req.Method == from.Method && from.URL.Scheme == "http" &&
		req.URL.Scheme == "https" && req.URL.Hostname() == from.URL.Hostname() {
		return nil
	}
	return fmt.Errorf("the server redirects to %s; use that address if it is your server", req.URL.Redacted())
}

type resumableCreateResponse struct {
	ID        string                  `json:"id"`
	Status    string                  `json:"status"`
	Token     string                  `json:"token"`
	ChunkSize int64                   `json:"chunk_size"`
	ProfileID string                  `json:"profile_id"`
	ResultID  string                  `json:"result_id"`
	ExpiresAt time.Time               `json:"expires_at"`
	Files     []resumableFileResponse `json:"files"`
}

type resumableFileResponse struct {
	ID             string `json:"id"`
	ChunkCount     int    `json:"chunk_count"`
	AcceptedChunks []int  `json:"accepted_chunks"`
}

type cachedUploadSession struct {
	ID          string `json:"id"`
	Token       string `json:"token"`
	ChunkSize   int64  `json:"chunk_size"`
	Fingerprint string `json:"fingerprint"`
	saveErr     error
}

// uploadedRecording is a finished upload. Until it is forgotten, uploading the same
// file with the same profile finds this recording again instead of adding another.
type uploadedRecording struct {
	ID          string
	fingerprint string
	saveErr     error // The upload could not be remembered, so repeating it adds another.
}

func (r *uploadedRecording) forget() { _ = removeCachedUploadSession(r.fingerprint) }

// UploadFile uploads a file to the Jotist server
func UploadFile(filePath string) error {
	recording, err := uploadRecording(filePath, "")
	if err != nil {
		return err
	}
	recording.forget()
	return nil
}

// uploadRecording uploads a file, continuing an interrupted upload of it. With a
// profile, the server transcribes the recording as soon as the upload completes.
func uploadRecording(filePath, profileID string) (*uploadedRecording, error) {
	config := GetConfig()
	if config.ServerURL == "" {
		return nil, fmt.Errorf("server URL not configured. Please run 'jotist login' or 'jotist install'")
	}
	if config.Token == "" {
		return nil, fmt.Errorf("not logged in (token missing). Please run 'jotist login'")
	}

	info, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("cannot upload directory: %s", filePath)
	}

	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	session, status, err := getOrCreateCLIUploadSession(config, filePath, profileID, info)
	if err != nil {
		return nil, err
	}
	if status.ResultID != "" {
		return &uploadedRecording{ID: status.ResultID, fingerprint: session.Fingerprint}, nil
	}

	if status.ChunkSize > 0 {
		session.ChunkSize = status.ChunkSize
	}
	accepted := map[int]bool{}
	if len(status.Files) > 0 {
		for _, chunk := range status.Files[0].AcceptedChunks {
			accepted[chunk] = true
		}
	}

	chunkCount := int((info.Size() + session.ChunkSize - 1) / session.ChunkSize)
	buffer := make([]byte, session.ChunkSize)
	for index := 0; index < chunkCount; index++ {
		if accepted[index] {
			continue
		}

		start := int64(index) * session.ChunkSize
		endExclusive := start + session.ChunkSize
		if endExclusive > info.Size() {
			endExclusive = info.Size()
		}
		size := endExclusive - start
		chunk := buffer[:size]

		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return nil, fmt.Errorf("failed to seek file: %w", err)
		}
		if _, err := io.ReadFull(file, chunk); err != nil {
			return nil, fmt.Errorf("failed to read chunk %d: %w", index, err)
		}

		if err := uploadCLIChunk(config, session, index, start, endExclusive, info.Size(), chunk); err != nil {
			return nil, err
		}
	}

	recordingID, err := completeCLIUpload(config, session)
	if err != nil {
		return nil, err
	}
	return &uploadedRecording{ID: recordingID, fingerprint: session.Fingerprint, saveErr: session.saveErr}, nil
}

func getOrCreateCLIUploadSession(config *Config, filePath, profileID string, info os.FileInfo) (*cachedUploadSession, *resumableCreateResponse, error) {
	fingerprint, err := cliUploadFingerprint(config.ServerURL, filePath, profileID, info)
	if err != nil {
		return nil, nil, err
	}
	if cached, err := readCachedUploadSession(fingerprint); err == nil {
		status, err := fetchCLIUploadStatus(config, cached.ID)
		if err != nil {
			// The upload can still be continued once the server is reachable.
			return nil, nil, err
		}
		if status != nil && (status.ResultID != "" || status.Status == "active" && time.Now().Before(status.ExpiresAt)) {
			return cached, status, nil
		}
		_ = removeCachedUploadSession(fingerprint)
	}

	request := map[string]interface{}{
		"kind":  "audio",
		"title": filepath.Base(filePath),
		"files": []map[string]interface{}{
			{
				"id":            "audio",
				"role":          "audio",
				"name":          filepath.Base(filePath),
				"content_type":  "application/octet-stream",
				"size":          info.Size(),
				"last_modified": info.ModTime().UnixMilli(),
			},
		},
	}
	if profileID != "" {
		request["kind"], request["profile_id"] = "submit", profileID
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, nil, err
	}

	req, err := http.NewRequest("POST", fmt.Sprintf("%s/api/v1/transcription/uploads", config.ServerURL), bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	setCLIAuth(req, config)

	resp, err := uploadHTTPClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create upload session: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxCLIResponseBytes))
		return nil, nil, fmt.Errorf("failed to create upload session with status %d: %s", resp.StatusCode, string(respBody))
	}

	var created resumableCreateResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxCLIResponseBytes)).Decode(&created); err != nil {
		return nil, nil, err
	}
	if created.Token == "" || created.ChunkSize <= 0 {
		return nil, nil, fmt.Errorf("server returned an invalid upload session")
	}

	session := &cachedUploadSession{
		ID:          created.ID,
		Token:       created.Token,
		ChunkSize:   created.ChunkSize,
		Fingerprint: fingerprint,
	}
	if created.ProfileID != profileID {
		// Older servers ignore the profile and would run their default model.
		cancelCLIUpload(config, session)
		return nil, nil, fmt.Errorf("this server is too old to start a profile with an upload; update the server to use this command")
	}
	session.saveErr = writeCachedUploadSession(session)
	return session, &created, nil
}

func cancelCLIUpload(config *Config, session *cachedUploadSession) {
	req, err := http.NewRequest("DELETE", fmt.Sprintf("%s/api/v1/transcription/uploads/%s", config.ServerURL, session.ID), nil)
	if err != nil {
		return
	}
	setCLIAuth(req, config)
	req.Header.Set("X-Upload-Token", session.Token)
	if resp, err := uploadHTTPClient.Do(req); err == nil {
		_ = resp.Body.Close()
	}
}

// fetchCLIUploadStatus returns nil when the server no longer has the session.
func fetchCLIUploadStatus(config *Config, sessionID string) (*resumableCreateResponse, error) {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/api/v1/transcription/uploads/%s", config.ServerURL, sessionID), nil)
	if err != nil {
		return nil, err
	}
	setCLIAuth(req, config)
	resp, err := uploadHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upload status failed with status %d", resp.StatusCode)
	}
	var status resumableCreateResponse
	return &status, json.NewDecoder(io.LimitReader(resp.Body, maxCLIResponseBytes)).Decode(&status)
}

func uploadCLIChunk(config *Config, session *cachedUploadSession, index int, start, endExclusive, totalSize int64, chunk []byte) error {
	sum := sha256.Sum256(chunk)
	url := fmt.Sprintf("%s/api/v1/transcription/uploads/%s/files/audio/chunks/%d", config.ServerURL, session.ID, index)
	contentRange := fmt.Sprintf("bytes %d-%d/%d", start, endExclusive-1, totalSize)
	chunkHash := hex.EncodeToString(sum[:])

	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		req, err := http.NewRequest("PUT", url, bytes.NewReader(chunk))
		if err != nil {
			return err
		}
		setCLIAuth(req, config)
		req.Header.Set("Content-Range", contentRange)
		req.Header.Set("X-Upload-Token", session.Token)
		req.Header.Set("X-Chunk-SHA256", chunkHash)
		req.ContentLength = int64(len(chunk))

		resp, err := chunkHTTPClient.Do(req)
		if err == nil && resp != nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, maxCLIResponseBytes))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
			lastErr = fmt.Errorf("chunk %d failed with status %d: %s", index, resp.StatusCode, string(body))
		} else if err != nil {
			lastErr = err
		}
		time.Sleep(time.Duration(1<<attempt) * time.Second)
	}
	return lastErr
}

// completeCLIUpload finishes the upload and returns the new recording's ID.
func completeCLIUpload(config *Config, session *cachedUploadSession) (string, error) {
	req, err := http.NewRequest("POST", fmt.Sprintf("%s/api/v1/transcription/uploads/%s/complete", config.ServerURL, session.ID), nil)
	if err != nil {
		return "", err
	}
	setCLIAuth(req, config)
	req.Header.Set("X-Upload-Token", session.Token)
	resp, err := uploadHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxCLIResponseBytes))
		return "", fmt.Errorf("complete upload failed with status %d: %s", resp.StatusCode, string(body))
	}
	var recording struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxControlResponseBytes)).Decode(&recording); err != nil {
		return "", fmt.Errorf("read completed upload: %w", err)
	}
	if recording.ID == "" {
		return "", fmt.Errorf("server did not return the uploaded recording")
	}
	return recording.ID, nil
}

// setCLIAuth signs a request and names the device behind it, which is how the
// server attributes work to the CLI.
func setCLIAuth(req *http.Request, config *Config) {
	req.Header.Set("Authorization", "Bearer "+config.Token)
	req.Header.Set("X-Jotist-CLI-Device", config.deviceLabel())
}

// cliUploadFingerprint identifies an upload that can be continued. The profile is
// part of it so that a plain upload never stands in for a transcription.
func cliUploadFingerprint(serverURL, filePath, profileID string, info os.FileInfo) (string, error) {
	path, err := filepath.Abs(filePath)
	if err != nil {
		return "", err
	}
	key := serverURL + "|" + path + "|" + strconv.FormatInt(info.Size(), 10) + "|" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
	if profileID != "" {
		key += "|" + profileID
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:]), nil
}

// uploadSessionPath is where an upload is remembered until its result has been
// delivered. Each has its own file because several commands can upload at once.
func uploadSessionPath(fingerprint string) (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return "", err
		}
		dir = home
	}
	folder := filepath.Join(dir, "jotist", "uploads")
	if err := os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	if err := os.Chmod(folder, 0700); err != nil {
		return "", err
	}
	return filepath.Join(folder, fingerprint+".json"), nil
}

func readCachedUploadSession(fingerprint string) (*cachedUploadSession, error) {
	path, err := uploadSessionPath(fingerprint)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var session cachedUploadSession
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, err
	}
	return &session, nil
}

func writeCachedUploadSession(session *cachedUploadSession) error {
	path, err := uploadSessionPath(session.Fingerprint)
	if err != nil {
		return err
	}
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func removeCachedUploadSession(fingerprint string) error {
	path, err := uploadSessionPath(fingerprint)
	if err != nil {
		return err
	}
	return os.Remove(path)
}
