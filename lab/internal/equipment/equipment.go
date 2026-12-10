package equipment

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

type Status string

const (
	StatusStopped  Status = "stopped"
	StatusPending  Status = "pending"
	StatusStarting Status = "starting"
	StatusRunning  Status = "running"
	StatusFailing  Status = "failing"
	StatusStopping Status = "stopping"
)

const DefaultInterval = "5s"

var (
	ErrNotFound = errors.New("equipment not found")
	ErrExists   = errors.New("equipment already exists")
	ErrInvalid  = errors.New("invalid equipment")
)

var validID = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,40}[a-z0-9])?$`)

type Equipment struct {
	ID               string     `json:"id"`
	Interval         string     `json:"interval"`
	Enabled          bool       `json:"enabled"`
	Status           Status     `json:"status"`
	Reason           string     `json:"reason,omitempty"`
	Restarts         int32      `json:"restarts"`
	Revision         int64      `json:"revision"`
	ReportedRevision int64      `json:"reported_revision"`
	ReportedAt       *time.Time `json:"reported_at,omitempty"`
}

type Report struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Status   Status `json:"status"`
	Reason   string `json:"reason,omitempty"`
	Restarts int32  `json:"restarts"`
}

func (e Equipment) Validate() error {
	if err := ValidateID(e.ID); err != nil {
		return err
	}

	return ValidateInterval(e.Interval)
}

type Change struct {
	ID       string `json:"id"`
	Interval string `json:"interval"`
}

func (c Change) Validate() error {
	if c.ID == "" && c.Interval == "" {
		return fmt.Errorf("%w: send id, interval or both", ErrInvalid)
	}
	if c.ID != "" {
		if err := ValidateID(c.ID); err != nil {
			return err
		}
	}
	if c.Interval != "" {
		return ValidateInterval(c.Interval)
	}

	return nil
}

func ValidateID(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("%w: id %q must use lowercase letters, numbers and hyphens", ErrInvalid, id)
	}

	return nil
}

func ValidateInterval(interval string) error {
	d, err := time.ParseDuration(interval)
	if err != nil || d < time.Second {
		return fmt.Errorf("%w: interval %q must be a duration of at least 1s", ErrInvalid, interval)
	}

	return nil
}

func (e Equipment) Current() Equipment {
	if e.Revision == e.ReportedRevision {
		return e
	}

	e.Status = StatusStopping
	if e.Enabled {
		e.Status = StatusPending
	}
	e.Reason, e.Restarts = "", 0

	return e
}
