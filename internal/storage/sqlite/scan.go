package sqlite

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
)

const timestampFormat = time.RFC3339Nano

func encodeTime(value time.Time) string { return value.UTC().Format(timestampFormat) }

func encodeDate(value time.Time) string { return value.Format("2006-01-02") }

func decodeTime(value string) (time.Time, error) {
	parsed, err := time.Parse(timestampFormat, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse stored timestamp %q: %w", value, err)
	}
	return parsed, nil
}

func decodeDate(value string) (time.Time, error) {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse stored date %q: %w", value, err)
	}
	return parsed, nil
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return encodeTime(*value)
}

type scanner interface {
	Scan(...any) error
}

func scanUser(row scanner) (domain.User, error) {
	var user domain.User
	var role string
	var active int
	var created, updated string
	err := row.Scan(&user.ID, &user.Email, &user.PasswordHash, &role, &user.RealName, &user.IdentityNo, &active, &created, &updated)
	if err != nil {
		return domain.User{}, err
	}
	user.Role = domain.Role(role)
	user.Active = active == 1
	if user.CreatedAt, err = decodeTime(created); err != nil {
		return domain.User{}, err
	}
	if user.UpdatedAt, err = decodeTime(updated); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func scanSession(row scanner) (domain.Session, error) {
	var session domain.Session
	var expires, created, seen string
	var revoked sql.NullString
	err := row.Scan(&session.TokenHash, &session.UserID, &expires, &revoked, &created, &seen)
	if err != nil {
		return domain.Session{}, err
	}
	var parseErr error
	if session.ExpiresAt, parseErr = decodeTime(expires); parseErr != nil {
		return domain.Session{}, parseErr
	}
	if session.CreatedAt, parseErr = decodeTime(created); parseErr != nil {
		return domain.Session{}, parseErr
	}
	if session.LastSeenAt, parseErr = decodeTime(seen); parseErr != nil {
		return domain.Session{}, parseErr
	}
	if revoked.Valid {
		value, err := decodeTime(revoked.String)
		if err != nil {
			return domain.Session{}, err
		}
		session.RevokedAt = &value
	}
	return session, nil
}

func scanReservation(row scanner) (domain.Reservation, error) {
	var reservation domain.Reservation
	var visitDate, status, created, updated string
	var replaced sql.NullString
	err := row.Scan(&reservation.ID, &reservation.VisitorID, &reservation.ZoneID, &visitDate, &status,
		&reservation.Version, &replaced, &created, &updated)
	if err != nil {
		return domain.Reservation{}, err
	}
	reservation.Status = domain.ReservationStatus(status)
	reservation.ReplacedBy = replaced.String
	if reservation.VisitDate, err = decodeDate(visitDate); err != nil {
		return domain.Reservation{}, err
	}
	if reservation.CreatedAt, err = decodeTime(created); err != nil {
		return domain.Reservation{}, err
	}
	if reservation.UpdatedAt, err = decodeTime(updated); err != nil {
		return domain.Reservation{}, err
	}
	return reservation, nil
}

func scanPass(row scanner) (domain.Pass, error) {
	var pass domain.Pass
	var from, until, status, created, updated string
	err := row.Scan(&pass.ID, &pass.VisitorID, &pass.ReservationID, &from, &until, &status, &pass.Version, &created, &updated)
	if err != nil {
		return domain.Pass{}, err
	}
	pass.Status = domain.PassStatus(status)
	if pass.ValidFrom, err = decodeTime(from); err != nil {
		return domain.Pass{}, err
	}
	if pass.ValidUntil, err = decodeTime(until); err != nil {
		return domain.Pass{}, err
	}
	if pass.CreatedAt, err = decodeTime(created); err != nil {
		return domain.Pass{}, err
	}
	if pass.UpdatedAt, err = decodeTime(updated); err != nil {
		return domain.Pass{}, err
	}
	return pass, nil
}
