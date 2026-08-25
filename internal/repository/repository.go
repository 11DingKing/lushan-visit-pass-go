package repository

import (
	"context"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
)

type Queries interface {
	UserByEmail(ctx context.Context, email string) (domain.User, error)
	UserByID(ctx context.Context, id string) (domain.User, error)
	SessionByHash(ctx context.Context, tokenHash string) (domain.Session, error)
	ZoneByID(ctx context.Context, id string) (domain.Zone, error)
	ReservationByID(ctx context.Context, id string) (domain.Reservation, error)
	ReservationByIdentityDate(ctx context.Context, visitorID, zoneID string, date time.Time) (domain.Reservation, error)
	PaymentByReservation(ctx context.Context, reservationID string) (domain.Payment, error)
	PassByReservation(ctx context.Context, reservationID string) (domain.Pass, error)
	ActivePassForVisitor(ctx context.Context, visitorID string, at time.Time) (domain.Pass, error)
	VenueByID(ctx context.Context, id string) (domain.Venue, error)
	MuseumSlotByID(ctx context.Context, id string) (domain.MuseumSlot, error)
	MuseumBookingByID(ctx context.Context, id string) (domain.MuseumBooking, error)
	ActiveClosure(ctx context.Context, zoneID, venueID string, at time.Time) (domain.Closure, error)
	AvailableRelease(ctx context.Context, visitorID, venueID string, at time.Time) (domain.ExceptionalRelease, error)
	GateCheckByDeviceEvent(ctx context.Context, deviceID, eventID string) (domain.GateCheck, error)
	AllowedGateCheckCount(ctx context.Context, passID, venueID string, from, until time.Time) (int, error)
	Idempotency(ctx context.Context, scope, key string) (IdempotencyRecord, error)
	AuditEvents(ctx context.Context, page domain.Page) ([]domain.AuditEvent, error)
	LatestAuditEvent(ctx context.Context) (domain.AuditEvent, error)
}

type Mutations interface {
	CreateSession(ctx context.Context, session domain.Session) error
	TouchSession(ctx context.Context, tokenHash string, at time.Time) error
	RevokeSession(ctx context.Context, tokenHash string, at time.Time) error
	RevokeExpiredSessions(ctx context.Context, at time.Time) (int64, error)
	EnsureQuota(ctx context.Context, zone domain.Zone, date, at time.Time) error
	ClaimQuota(ctx context.Context, zoneID string, date, at time.Time) error
	ReleaseQuota(ctx context.Context, zoneID string, date, at time.Time) error
	CreateReservation(ctx context.Context, reservation domain.Reservation) error
	UpdateReservation(ctx context.Context, reservation domain.Reservation, expectedVersion int64) error
	CreatePayment(ctx context.Context, payment domain.Payment) error
	UpdatePayment(ctx context.Context, payment domain.Payment) error
	CreatePass(ctx context.Context, pass domain.Pass) error
	UpdatePass(ctx context.Context, pass domain.Pass, expectedVersion int64) error
	MoveEntitlement(ctx context.Context, oldReservationID, newReservationID string, validFrom, validUntil, at time.Time) error
	ClaimMuseumSlot(ctx context.Context, slotID string, at time.Time) error
	ReleaseMuseumSlot(ctx context.Context, slotID string) error
	CreateMuseumBooking(ctx context.Context, booking domain.MuseumBooking) error
	UpdateMuseumBooking(ctx context.Context, booking domain.MuseumBooking, expectedVersion int64) error
	CreateClosure(ctx context.Context, closure domain.Closure) error
	CreateExceptionalRelease(ctx context.Context, release domain.ExceptionalRelease) error
	UseExceptionalRelease(ctx context.Context, release domain.ExceptionalRelease, expectedVersion int64) error
	CreateGateCheck(ctx context.Context, check domain.GateCheck) error
	CreateOfflineUpload(ctx context.Context, upload OfflineUpload) error
	CreateRefund(ctx context.Context, refund Refund) error
	CompleteRefund(ctx context.Context, id string, at time.Time) error
	BeginIdempotency(ctx context.Context, record IdempotencyRecord) error
	CompleteIdempotency(ctx context.Context, record IdempotencyRecord) error
	AppendAuditEvent(ctx context.Context, event domain.AuditEvent) (domain.AuditEvent, error)
	EnqueueJob(ctx context.Context, job domain.OutboxJob) error
}

type Store interface {
	// Idempotency leases are reclaimable after expiry.
	Queries
	Mutations
	WithinTx(ctx context.Context, fn func(Tx) error) error
	Ping(ctx context.Context) error
	Close() error
	ClaimJobs(ctx context.Context, owner string, now time.Time, lease time.Duration, limit int) ([]domain.OutboxJob, error)
	CompleteJob(ctx context.Context, jobID, owner string, at time.Time) error
	RetryJob(ctx context.Context, jobID, owner, message string, availableAt, at time.Time, permanent bool) error
}

type Tx interface {
	Queries
	Mutations
}

type IdempotencyRecord struct {
	Scope        string
	Key          string
	RequestHash  string
	ResponseCode int
	ResponseBody []byte
	State        string
	LeaseUntil   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Refund struct {
	ID            string
	ReservationID string
	PaymentID     string
	RequestedBy   string
	Reason        string
	Status        string
	CreatedAt     time.Time
	CompletedAt   *time.Time
}

type OfflineUpload struct {
	ID            string
	DeviceID      string
	BatchKey      string
	ReceivedBy    string
	ItemCount     int
	AcceptedCount int
	RejectedCount int
	CreatedAt     time.Time
}
