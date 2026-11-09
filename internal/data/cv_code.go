package data

import "time"

type CVCode struct {
	ID            string     `json:"id"`
	Note          string     `json:"note"`
	MaxDownloads  *int       `json:"maxDownloads"`
	DownloadCount int        `json:"downloadCount"`
	ReservedCount int        `json:"reservedCount"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	Active        bool       `json:"active"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	DeactivatedAt *time.Time `json:"deactivatedAt"`
}

type CVCodeEvent struct {
	ID         int64     `json:"id"`
	EventType  string    `json:"eventType"`
	ActorID    *string   `json:"actorId"`
	Language   *string   `json:"language"`
	OccurredAt time.Time `json:"occurredAt"`
}
