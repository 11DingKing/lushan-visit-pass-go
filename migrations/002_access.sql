CREATE TABLE venues (
    id TEXT PRIMARY KEY,
    zone_id TEXT NOT NULL REFERENCES zones(id),
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('scenic','museum')),
    repeat_policy TEXT NOT NULL CHECK (repeat_policy IN ('multiple','once_per_day')),
    active INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    UNIQUE(zone_id, name)
);

CREATE TABLE gate_checks (
    id TEXT PRIMARY KEY,
    pass_id TEXT REFERENCES passes(id),
    visitor_id TEXT NOT NULL REFERENCES users(id),
    venue_id TEXT NOT NULL REFERENCES venues(id),
    inspector_id TEXT REFERENCES users(id),
    device_id TEXT,
    device_event_id TEXT,
    decision TEXT NOT NULL CHECK (decision IN ('allowed','denied')),
    reason_code TEXT NOT NULL,
    occurred_at TEXT NOT NULL,
    received_at TEXT NOT NULL,
    request_id TEXT NOT NULL,
    UNIQUE(device_id, device_event_id)
);
CREATE INDEX idx_gate_checks_pass_time ON gate_checks(pass_id, occurred_at);

CREATE TABLE museum_slots (
    id TEXT PRIMARY KEY,
    venue_id TEXT NOT NULL REFERENCES venues(id),
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity >= 0),
    reserved INTEGER NOT NULL DEFAULT 0 CHECK (reserved >= 0 AND reserved <= capacity),
    version INTEGER NOT NULL DEFAULT 1,
    UNIQUE(venue_id, starts_at)
);

CREATE TABLE museum_bookings (
    id TEXT PRIMARY KEY,
    slot_id TEXT NOT NULL REFERENCES museum_slots(id),
    visitor_id TEXT NOT NULL REFERENCES users(id),
    status TEXT NOT NULL CHECK (status IN ('booked','attended','cancelled','no_show')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(slot_id, visitor_id)
);

CREATE TABLE closures (
    id TEXT PRIMARY KEY,
    venue_id TEXT REFERENCES venues(id),
    zone_id TEXT REFERENCES zones(id),
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_by TEXT NOT NULL REFERENCES users(id),
    revoked_at TEXT,
    created_at TEXT NOT NULL,
    CHECK ((venue_id IS NOT NULL) <> (zone_id IS NOT NULL))
);
CREATE INDEX idx_closures_window ON closures(starts_at, ends_at);

CREATE TABLE exceptional_releases (
    id TEXT PRIMARY KEY,
    visitor_id TEXT NOT NULL REFERENCES users(id),
    venue_id TEXT NOT NULL REFERENCES venues(id),
    reason TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    max_uses INTEGER NOT NULL CHECK (max_uses > 0),
    used_count INTEGER NOT NULL DEFAULT 0 CHECK (used_count >= 0 AND used_count <= max_uses),
    version INTEGER NOT NULL DEFAULT 1,
    created_by TEXT NOT NULL REFERENCES users(id),
    revoked_at TEXT,
    created_at TEXT NOT NULL
);
