package equipment

import (
	"errors"
	"testing"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		name  string
		input Equipment
		valid bool
	}{
		{"valid", Equipment{ID: "psa-01", Interval: "5s"}, true},
		{"uppercase", Equipment{ID: "PSA-01", Interval: "5s"}, false},
		{"yaml injection", Equipment{ID: "a\nkind: Pod", Interval: "5s"}, false},
		{"empty id", Equipment{Interval: "5s"}, false},
		{"not a duration", Equipment{ID: "psa-01", Interval: "5"}, false},
		{"too short", Equipment{ID: "psa-01", Interval: "10ms"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.input.Validate()
			if tt.valid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tt.valid && !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v, want ErrInvalid", err)
			}
		})
	}
}

func TestCurrent(t *testing.T) {
	tests := []struct {
		name  string
		input Equipment
		want  Status
	}{
		{"reported", Equipment{Enabled: true, Status: StatusRunning, Revision: 1, ReportedRevision: 1}, StatusRunning},
		{"start not handled", Equipment{Enabled: true, Status: StatusStopped, Revision: 1}, StatusPending},
		{"stop not handled", Equipment{Status: StatusRunning, Revision: 2, ReportedRevision: 1}, StatusStopping},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.input.Current().Status; got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}
