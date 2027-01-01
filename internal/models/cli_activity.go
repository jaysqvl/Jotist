package models

import "time"

// CLIActivity is the stamp of a computer whose CLI added a recording or asked the
// server to transcribe it. It is history for the CLI tab, never an access rule: the
// name is whatever the client reported, and scripts may not report one.
type CLIActivity struct {
	TranscriptionJobID string    `json:"-" gorm:"primaryKey;type:varchar(36)"`
	Device             string    `json:"device" gorm:"primaryKey;type:varchar(64)"`
	Address            string    `json:"address" gorm:"type:varchar(45);not null;default:''"`
	FirstRequestAt     time.Time `json:"first_request_at" gorm:"not null"`
	LastRequestAt      time.Time `json:"last_request_at" gorm:"not null"`
}
