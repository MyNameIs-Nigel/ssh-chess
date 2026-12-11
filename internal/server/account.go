package server

import (
	"context"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/handle"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
)

// accountTimeout bounds the database work done while a player waits at the
// other end of a freshly opened SSH session.
const accountTimeout = 5 * time.Second

// openAccount fills in everything about a session that comes from storage: the
// player's handle, their appearance, their record, and whether they have a
// game waiting for them.
//
// None of it is fatal. A database that is briefly unavailable should cost a
// player their resume card and their colour scheme, not their connection —
// they can still play, and the match they start will be written when the store
// comes back. Every failure is logged and skipped.
func (srv *Server) openAccount(ctx context.Context, state *sessionState, id identity.SessionIdentity, publicKey string) {
	state.handle = handle.For(id.Fingerprint)

	if srv.deps.Store == nil {
		return
	}
	dbCtx, cancel := context.WithTimeout(ctx, accountTimeout)
	defer cancel()

	// Trust on first use: seeing a key is what creates the account. The
	// authorized_keys form is already resolved — for a proxied session it is
	// the *player's* key rather than the router's, which is the whole reason
	// identity resolution happens before this.
	err := srv.deps.Store.TouchAccount(dbCtx, id.Fingerprint, publicKey, state.handle, time.Now().Unix())
	if err != nil {
		srv.logger.Error("could not record the account", "fingerprint", id.Fingerprint, "error", err)
		return
	}

	resolved := srv.resolveAppearance(dbCtx, id.Fingerprint)
	state.appearance = resolved.Appearance
	state.pref = resolved.Preference

	if rec, err := srv.deps.Store.Record(dbCtx, id.Fingerprint); err == nil {
		state.record = rec
	} else {
		srv.logger.Error("could not read the player's record", "fingerprint", id.Fingerprint, "error", err)
	}

	if stats, err := srv.deps.Store.PlayerStats(dbCtx, id.Fingerprint); err == nil {
		state.stats = stats
	} else {
		srv.logger.Error("could not read the player's stats", "fingerprint", id.Fingerprint, "error", err)
	}

	if srv.deps.Matches != nil {
		if matchID, ok := srv.deps.Matches.ActiveFor(dbCtx, id.Fingerprint); ok {
			state.resumeID = matchID
		}
	}
}
