package models

import "time"

type HitLog struct {
	ID        int64     `json:"id" db:"id"`
	ClientID  string    `json:"client_id" db:"client_id"`
	APIKey    string    `json:"api_key" db:"api_key"`
	Endpoint  string    `json:"endpoint" db:"endpoint"`
	IP        string    `json:"ip" db:"ip"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}
