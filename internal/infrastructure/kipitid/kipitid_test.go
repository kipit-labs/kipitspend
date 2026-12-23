package kipitid

import (
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitspend/internal/domain"
	"github.com/kipit-labs/kipitspend/internal/infrastructure/sqlite"
)

// kipitid's friendships are kept, through a snapshot too; linking an account pulls kipitid's profile onto it while the
// link is owed, and gives it the friends of the person the sync made.
func TestSyncAndLink(t *testing.T) {
	ctx := t.Context()
	st, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "kipitspend.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	k := clienttest.NewKipitid(t, "share", "secret")
	c := client.New(client.Config{Issuer: k.URL, ClientID: "share", ClientSecret: "secret", AppURL: "http://share.test"}, nil)
	puller := c.Puller(st.People(k.URL), sqlite.SyncedFriendships{Store: st})
	puller.Log = slog.New(slog.DiscardHandler)
	for _, s := range []string{"sub-ana", "sub-bo"} {
		k.SetUser(client.User{Subject: s, Name: s})
	}
	if err := k.Befriend("sub-bo", "sub-ana", true); err != nil {
		t.Fatal(err)
	}
	if err := puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	// A snapshot after kipitid's restore.
	k.NewEpoch()
	if err := puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	ana, err := st.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@example.com", Name: "Ana", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.HandOver(ctx, accounts.ExternalIdentity{UserID: ana.ID, Issuer: k.URL, Subject: "sub-ana"}); err != nil {
		t.Fatal(err)
	}
	k.SetUser(client.User{Subject: "sub-ana", Name: "Ana K", Language: "fr"})
	if err := (Kipitid{Puller: puller, Links: st}).Linked(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GetUser(ctx, ana.ID); got.Name != "Ana K" || got.Language != "fr" {
		t.Errorf("ana = %+v", got)
	}
	if fs, err := st.ListFriends(ctx, ana.ID); err != nil || len(fs) != 1 || fs[0].Name != "sub-bo" {
		t.Errorf("ana's friends = %+v, %v", fs, err)
	}
	if fs := k.Friendships(); len(fs) != 1 {
		t.Errorf("kipitid's friendships = %+v", fs)
	}
}

func TestSynced(t *testing.T) {
	at := time.Now()
	if revoked, banned := (Kipitid{}).Synced(domain.User{SessionsRevokedAt: &at, KipitidBanned: true}); revoked != &at || !banned {
		t.Errorf("synced = %v, %v", revoked, banned)
	}
}
