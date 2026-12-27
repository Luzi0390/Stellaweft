package shared

import "time"

const (
	DefaultNoticeLimit      = 5
	MaxNoticeLimit          = 50
	DefaultFailureThreshold = 3
	DefaultFailureCooldown  = 24 * time.Hour
)

type NoticeRef struct {
	Space          int64  `json:"space_id"`
	Record         int64  `json:"record_no"`
	Kind           string `json:"kind"`
	PreviouslyRead bool   `json:"previously_read,omitempty"`
	State          string `json:"state,omitempty"`
	Replacement    int64  `json:"replacement,omitempty"`
	Questions      int    `json:"questions,omitempty"`
	Mentions       int    `json:"mentions,omitempty"`
	Replies        int    `json:"replies,omitempty"`
}

type Notifications struct {
	Questions int         `json:"questions"`
	Deferred  int         `json:"deferred,omitempty"`
	Next      string      `json:"next,omitempty"`
	New       int         `json:"new"`
	Records   int         `json:"records"`
	Unread    int         `json:"unread"`
	Mentions  int         `json:"mentions"`
	Replies   int         `json:"replies"`
	Updates   int         `json:"updates"`
	Latest    int64       `json:"latest_event_id"`
	Direct    []NoticeRef `json:"direct"`
}
