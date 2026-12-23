package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/kipit-labs/kipitid/accounts"
	kipitidclient "github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitspend/internal/config"
	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/kipitid"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitspend/internal/usecase/users"
)

const leaveUsage = `usage: kipitspend leave-kipitid <email>

Takes kipitspend off kipitid and keeps everyone, their money, the shared spaces
and the share links. <email> is the person who will be admin: they must have signed
in here before. Back up the database and stop kipitspend first, and keep the
KIPITSPEND_OIDC_* settings until it's done. Nothing is asked of kipitid, which
may be gone. Run again, it gives a new link.`

const leftSteps = `kipitspend left kipitid. Next:

1. Remove KIPITSPEND_OIDC_ISSUER, KIPITSPEND_OIDC_CLIENT_ID,
   KIPITSPEND_OIDC_CLIENT_SECRET and KIPITSPEND_LOCAL_LOGIN from its settings,
   and start it. Started with them, it connects to kipitid again.
2. As %s, open this link within 24 hours and choose a password:

   %s

3. On the People page, give those marked Pending who should get in their
   password link. Everyone in kipitid is listed. AI agents are connected again
   by whoever used one.
`

// leaveCmd runs `kipitspend leave-kipitid <email>`.
func leaveCmd(args []string) error {
	if len(args) != 1 || args[0] == "" || args[0][0] == '-' {
		fmt.Fprintln(os.Stderr, leaveUsage)
		return errors.New("expected an email")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	if _, err := os.Stat(cfg.DBPath()); err != nil { // opening it would make an empty one
		return fmt.Errorf("no kipitspend database: %w", err)
	}
	st, err := sqlite.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	return leaveKipitid(ctx, cfg, st, args[0], os.Stdout, slog.New(slog.NewTextHandler(os.Stderr, nil)))
}

// leaveKipitid takes the app on st off kipitid, email's account its admin, and writes the next steps to out. It never
// calls InitAuth, which connects an app that left again.
func leaveKipitid(ctx context.Context, cfg config.Config, st *sqlite.Store, email string, out io.Writer, log *slog.Logger) error {
	// Once left, for a new link, it goes by the kipitid left: the settings may name none anymore.
	left, err := st.LeftKipitid(ctx)
	if err != nil {
		return err
	}
	issuer := cmp.Or(left, cfg.OIDCIssuer)
	if issuer == "" {
		return errors.New("set the KIPITSPEND_OIDC_* settings kipitspend runs with: they say which kipitid to leave")
	}
	if left == "" {
		// People of a provider that isn't kipitid would be left with no way in.
		if cur, err := st.People(issuer).Cursor(ctx); err != nil {
			return err
		} else if cur == (kipitidclient.Cursor{}) {
			return errors.New("this database never connected to kipitid: nothing to leave")
		}
	}
	opts := accountOptions(cfg, log)
	opts.Home, opts.Kipitid = homeProvider(issuer), kipitid.Kipitid{Links: st}
	link, err := accounts.New[domain.User](users.Repo{AccountRepository: st, Connected: true}, opts).LeaveKipitid(ctx, email)
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		return fmt.Errorf("%s has no account here: the admin to be must have signed in to kipitspend before", email)
	case errors.Is(err, accounts.ErrBannedUser):
		return fmt.Errorf("%s is banned: name someone else", email)
	case errors.Is(err, accounts.ErrNotOnKipitid):
		return fmt.Errorf("this database holds no one of a kipitid at %s: check KIPITSPEND_OIDC_ISSUER", issuer)
	case err != nil:
		return err
	}
	_, err = fmt.Fprintf(out, leftSteps, email, link)
	return err
}
