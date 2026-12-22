// Package users holds what kipitspend adds to the accounts module's accounts: the profile a person edits, and what an
// account of kipitid's world does on leaving.
package users

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/money"
)

var (
	ErrInvalidLanguage    = domain.Coded(domain.ErrInvalid, "invalid_language", "language must be en or fr")
	ErrProfileAtProvider  = domain.Coded(domain.ErrForbidden, "profile_at_provider", "edit your profile at the sign-in provider")
	ErrTimeZone           = domain.Coded(domain.ErrInvalid, "invalid_time_zone", "a time zone is an IANA name, such as Europe/Paris")
	ErrHomeCurrencyLocked = domain.Coded(domain.ErrConflict, "home_currency_locked", "the home currency changes only before the first entry")
)

// Service edits the signed-in user's profile. Connected to kipitid, a linked account's profile (name, language) is
// kipitid's: its sync is the only writer of those.
type Service struct {
	users     domain.UserRepository
	connected bool
}

func NewService(users domain.UserRepository, connected bool) *Service {
	return &Service{users: users, connected: connected}
}

// Profile is a change to the signed-in user's own profile; nil fields stay.
type Profile struct {
	Name     *string `json:"name"`
	Language *string `json:"language"`
	// HomeCurrency is kipitspend's own, never the provider's.
	HomeCurrency *string `json:"homeCurrency"`
	// TimeZone is the IANA zone the person's today is in; the app sends the browser's.
	TimeZone *string `json:"timeZone"`
}

func (s *Service) UpdateMe(ctx context.Context, me domain.User, p Profile) (domain.User, error) {
	if p.HomeCurrency != nil && *p.HomeCurrency != me.HomeCurrency {
		if _, ok := money.Digits(*p.HomeCurrency); !ok {
			return domain.User{}, domain.ErrUnknownCurrency
		}
		err := s.users.SetHomeCurrency(ctx, me.ID, *p.HomeCurrency)
		if domain.IsKind(err, domain.ErrConflict) {
			return domain.User{}, ErrHomeCurrencyLocked
		} else if err != nil {
			return domain.User{}, err
		}
		me.HomeCurrency = *p.HomeCurrency
	}
	if p.TimeZone != nil && *p.TimeZone != me.TimeZone {
		if _, err := time.LoadLocation(*p.TimeZone); err != nil || *p.TimeZone == "" || *p.TimeZone == "Local" {
			return domain.User{}, ErrTimeZone
		}
		if err := s.users.SetTimeZone(ctx, me.ID, *p.TimeZone); err != nil {
			return domain.User{}, err
		}
		me.TimeZone = *p.TimeZone
	}
	if p.Name == nil && p.Language == nil {
		return me, nil
	}
	if s.connected {
		if ids, err := s.users.ListIdentities(ctx, me.ID); err != nil {
			return domain.User{}, err
		} else if slices.ContainsFunc(ids, func(i accounts.ExternalIdentity) bool { return !accounts.IsLeftIssuer(i.Issuer) }) {
			return domain.User{}, ErrProfileAtProvider
		}
	}
	if p.Name != nil {
		me.Name = strings.TrimSpace(*p.Name)
		if utf8.RuneCountInString(me.Name) > accounts.MaxName {
			return domain.User{}, accounts.ErrNameTooLong
		}
	}
	if p.Language != nil {
		if l := *p.Language; l != "" && l != "en" && l != "fr" {
			return domain.User{}, ErrInvalidLanguage
		}
		me.Language = *p.Language
	}
	return me, s.users.UpdateProfile(ctx, me)
}

// Repo is the store as the accounts module's repository. Connected to kipitid, deleting an account linked to it
// leaves kipitspend instead (LeaveUser, which tells in its transaction): the person stays, as kipitid's, not on
// kipitspend anymore.
type Repo struct {
	domain.AccountRepository
	Connected bool
}

func (r Repo) DeleteUser(ctx context.Context, id string) error {
	if r.Connected {
		return r.LeaveUser(ctx, id)
	}
	return r.AccountRepository.DeleteUser(ctx, id)
}
