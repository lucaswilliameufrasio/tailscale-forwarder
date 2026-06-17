package proxies

import "time"

type Service struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	SourcePort int       `json:"source_port"`
	TargetAddr string    `json:"target_addr"`
	TargetPort int       `json:"target_port"`
	HTTPS      bool      `json:"https"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
