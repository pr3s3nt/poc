package persistence

import (
	"context"
	domain "orchestrator/internal/domain/delivery"
	"time"
)

// Read-only leases cannot authorize Submit, apply, withdrawal or state writes.
// IntentID pins the admitted revision; stale workers cannot overwrite its successor.
type DeliveryPollLease struct {
	OrganizationID string
	UnitID         string
	IntentID       string
	Owner          string
	Fence          int64
	LeaseUntil     time.Time
	NextPollAt     time.Time
	Sequence       int64
}
type DeliveryObservation struct {
	ID          string             `json:"id"`
	UnitID      string             `json:"unitId"`
	WorkloadID  string             `json:"workloadId"`
	Sequence    int64              `json:"sequence"`
	Observation domain.Observation `json:"observation"`
	ReasonCode  string             `json:"reasonCode,omitempty"`
	StoredAt    time.Time          `json:"storedAt"`
}

// Observable reports whether the CD controller holds this revision: it was
// acknowledged, or published with an exact receipt before its rollout failed.
func (e DeliveryExecution) Observable() bool {
	if e.Mutation.Status == domain.IntentAcknowledged {
		return true
	}
	return e.Mutation.Status == domain.IntentFailed && e.Mutation.Action == domain.Submit &&
		e.Receipt.IntentID == e.Mutation.ID && e.Receipt.RevisionID == e.Revision.ID
}

type DeliveryObservationRepository interface {
	ClaimDeliveryPoll(context.Context, DeliveryPollLease, time.Time) (DeliveryPollLease, error)
	SaveDeliveryObservation(context.Context, DeliveryPollLease, DeliveryObservation, time.Time) error
	ListDeliveryObservations(context.Context, string, string, int64, int64, string, int) ([]DeliveryObservation, error)
}
