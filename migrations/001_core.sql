CREATE TABLE users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('visitor','inspector','venue_admin','dispatcher')),
    real_name TEXT NOT NULL,
    identity_no TEXT NOT NULL UNIQUE,
    active INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    created_at TEXT NOT NULL,
    last_seen_at TEXT NOT NULL
);
CREATE INDEX idx_sessions_user ON sessions(user_id, expires_at);

CREATE TABLE zones (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    capacity INTEGER NOT NULL CHECK (capacity >= 0),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE zone_quotas (
    zone_id TEXT NOT NULL REFERENCES zones(id),
    visit_date TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK (capacity >= 0),
    reserved INTEGER NOT NULL DEFAULT 0 CHECK (reserved >= 0 AND reserved <= capacity),
    version INTEGER NOT NULL DEFAULT 1,
    updated_at TEXT NOT NULL,
    PRIMARY KEY(zone_id, visit_date)
);

CREATE TABLE reservations (
    id TEXT PRIMARY KEY,
    visitor_id TEXT NOT NULL REFERENCES users(id),
    zone_id TEXT NOT NULL REFERENCES zones(id),
    visit_date TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('held','active','rescheduled','cancelled','refunded','expired')),
    version INTEGER NOT NULL DEFAULT 1,
    replaced_by TEXT REFERENCES reservations(id),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(visitor_id, zone_id, visit_date)
);
CREATE INDEX idx_reservations_visitor ON reservations(visitor_id, status, visit_date);

CREATE TABLE payments (
    id TEXT PRIMARY KEY,
    reservation_id TEXT NOT NULL UNIQUE REFERENCES reservations(id),
    provider_ref TEXT NOT NULL UNIQUE,
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
    status TEXT NOT NULL CHECK (status IN ('captured','refunded')),
    captured_at TEXT NOT NULL,
    refunded_at TEXT
);

CREATE TABLE passes (
    id TEXT PRIMARY KEY,
    visitor_id TEXT NOT NULL REFERENCES users(id),
    reservation_id TEXT NOT NULL UNIQUE REFERENCES reservations(id),
    valid_from TEXT NOT NULL,
    valid_until TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active','revoked','expired')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_passes_visitor ON passes(visitor_id, status, valid_until);
