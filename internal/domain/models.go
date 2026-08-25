package domain

import "time"

type Role string

const (
	RoleVisitor    Role = "visitor"
	RoleInspector  Role = "inspector"
	RoleVenueAdmin Role = "venue_admin"
	RoleDispatcher Role = "dispatcher"
)

func (r Role) Valid() bool {
	switch r {
	case RoleVisitor, RoleInspector, RoleVenueAdmin, RoleDispatcher:
		return true
	default:
		return false
	}
}

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	RealName     string    `json:"real_name"`
	IdentityNo   string    `json:"identity_no"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Session struct {
	TokenHash  string
	UserID     string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
}

func (s Session) ValidAt(now time.Time) bool {
	return s.RevokedAt == nil && now.Before(s.ExpiresAt)
}

type Zone struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Capacity  int       `json:"capacity"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ZoneQuota struct {
	ZoneID    string    `json:"zone_id"`
	Date      time.Time `json:"date"`
	Capacity  int       `json:"capacity"`
	Reserved  int       `json:"reserved"`
	Version   int64     `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ReservationStatus string

const (
	ReservationHeld        ReservationStatus = "held"
	ReservationActive      ReservationStatus = "active"
	ReservationRescheduled ReservationStatus = "rescheduled"
	ReservationCancelled   ReservationStatus = "cancelled"
	ReservationRefunded    ReservationStatus = "refunded"
	ReservationExpired     ReservationStatus = "expired"
)

type Reservation struct {
	ID         string            `json:"id"`
	VisitorID  string            `json:"visitor_id"`
	ZoneID     string            `json:"zone_id"`
	VisitDate  time.Time         `json:"visit_date"`
	Status     ReservationStatus `json:"status"`
	Version    int64             `json:"version"`
	ReplacedBy string            `json:"replaced_by,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type PaymentStatus string

const (
	PaymentCaptured PaymentStatus = "captured"
	PaymentRefunded PaymentStatus = "refunded"
)

type Payment struct {
	ID            string        `json:"id"`
	ReservationID string        `json:"reservation_id"`
	ProviderRef   string        `json:"provider_ref"`
	AmountCents   int64         `json:"amount_cents"`
	Status        PaymentStatus `json:"status"`
	CapturedAt    time.Time     `json:"captured_at"`
	RefundedAt    *time.Time    `json:"refunded_at,omitempty"`
}

type PassStatus string

const (
	PassActive  PassStatus = "active"
	PassRevoked PassStatus = "revoked"
	PassExpired PassStatus = "expired"
)

type Pass struct {
	ID            string     `json:"id"`
	VisitorID     string     `json:"visitor_id"`
	ReservationID string     `json:"reservation_id"`
	ValidFrom     time.Time  `json:"valid_from"`
	ValidUntil    time.Time  `json:"valid_until"`
	Status        PassStatus `json:"status"`
	Version       int64      `json:"version"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (p Pass) Covers(at time.Time) bool {
	return p.Status == PassActive && !at.Before(p.ValidFrom) && at.Before(p.ValidUntil)
}

type VenueKind string

const (
	VenueScenic VenueKind = "scenic"
	VenueMuseum VenueKind = "museum"
)

type RepeatPolicy string

const (
	RepeatMultiple   RepeatPolicy = "multiple"
	RepeatOncePerDay RepeatPolicy = "once_per_day"
)

type Venue struct {
	ID           string       `json:"id"`
	ZoneID       string       `json:"zone_id"`
	Name         string       `json:"name"`
	Kind         VenueKind    `json:"kind"`
	RepeatPolicy RepeatPolicy `json:"repeat_policy"`
	Active       bool         `json:"active"`
	CreatedAt    time.Time    `json:"created_at"`
}

type GateDecision string

const (
	GateAllowed GateDecision = "allowed"
	GateDenied  GateDecision = "denied"
)

type GateCheck struct {
	// Offline scans retain the device event identity across reconciliation.
	ID            string       `json:"id"`
	PassID        string       `json:"pass_id,omitempty"`
	VisitorID     string       `json:"visitor_id"`
	VenueID       string       `json:"venue_id"`
	InspectorID   string       `json:"inspector_id,omitempty"`
	DeviceID      string       `json:"device_id,omitempty"`
	DeviceEventID string       `json:"device_event_id,omitempty"`
	Decision      GateDecision `json:"decision"`
	ReasonCode    string       `json:"reason_code"`
	OccurredAt    time.Time    `json:"occurred_at"`
	ReceivedAt    time.Time    `json:"received_at"`
	RequestID     string       `json:"request_id"`
}

type MuseumSlot struct {
	ID       string    `json:"id"`
	VenueID  string    `json:"venue_id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Capacity int       `json:"capacity"`
	Reserved int       `json:"reserved"`
	Version  int64     `json:"version"`
}

type BookingStatus string

const (
	BookingBooked    BookingStatus = "booked"
	BookingAttended  BookingStatus = "attended"
	BookingCancelled BookingStatus = "cancelled"
	BookingNoShow    BookingStatus = "no_show"
)

type MuseumBooking struct {
	ID        string        `json:"id"`
	SlotID    string        `json:"slot_id"`
	VisitorID string        `json:"visitor_id"`
	Status    BookingStatus `json:"status"`
	Version   int64         `json:"version"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

type Closure struct {
	ID        string     `json:"id"`
	VenueID   string     `json:"venue_id,omitempty"`
	ZoneID    string     `json:"zone_id,omitempty"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    time.Time  `json:"ends_at"`
	Reason    string     `json:"reason"`
	CreatedBy string     `json:"created_by"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (c Closure) ActiveAt(at time.Time) bool {
	return c.RevokedAt == nil && !at.Before(c.StartsAt) && at.Before(c.EndsAt)
}

type ExceptionalRelease struct {
	ID        string     `json:"id"`
	VisitorID string     `json:"visitor_id"`
	VenueID   string     `json:"venue_id"`
	Reason    string     `json:"reason"`
	ExpiresAt time.Time  `json:"expires_at"`
	MaxUses   int        `json:"max_uses"`
	UsedCount int        `json:"used_count"`
	Version   int64      `json:"version"`
	CreatedBy string     `json:"created_by"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func (r ExceptionalRelease) AvailableAt(at time.Time) bool {
	return r.RevokedAt == nil && at.Before(r.ExpiresAt) && r.UsedCount < r.MaxUses
}

type AuditEvent struct {
	Sequence     int64     `json:"sequence"`
	ID           string    `json:"id"`
	ActorID      string    `json:"actor_id,omitempty"`
	Action       string    `json:"action"`
	ObjectType   string    `json:"object_type"`
	ObjectID     string    `json:"object_id"`
	Result       string    `json:"result"`
	RequestID    string    `json:"request_id"`
	DetailsJSON  string    `json:"details_json"`
	PreviousHash string    `json:"previous_hash"`
	EventHash    string    `json:"event_hash"`
	CreatedAt    time.Time `json:"created_at"`
}

type JobState string

const (
	JobPending   JobState = "pending"
	JobLeased    JobState = "leased"
	JobCompleted JobState = "completed"
	JobFailed    JobState = "failed"
)

type OutboxJob struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	AggregateID string     `json:"aggregate_id"`
	PayloadJSON string     `json:"payload_json"`
	State       JobState   `json:"state"`
	Attempts    int        `json:"attempts"`
	AvailableAt time.Time  `json:"available_at"`
	LeaseOwner  string     `json:"lease_owner,omitempty"`
	LeaseUntil  *time.Time `json:"lease_until,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Page struct {
	Limit  int
	Offset int
}

func (p Page) Normalize() Page {
	if p.Limit <= 0 {
		p.Limit = 50
	}
	if p.Limit > 200 {
		p.Limit = 200
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}
