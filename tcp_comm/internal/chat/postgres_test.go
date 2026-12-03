package chat

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func isolatedPostgres(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("CHAT_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("CHAT_TEST_POSTGRES is not configured")
	}
	uri, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := "codex_test_" + randomID()[:12]
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec("DROP SCHEMA " + schema + " CASCADE") })
	query := uri.Query()
	query.Set("search_path", schema)
	uri.RawQuery = query.Encode()
	store, err := OpenPostgresStore(context.Background(), uri.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestPostgresChatPersistence(t *testing.T) {
	ctx := context.Background()
	store := isolatedPostgres(t)
	accountDB := store.metadata.(accountStore)
	alice, err := accountDB.registerAccount(ctx, "Alice", "alice", "")
	if err != nil {
		t.Fatal(err)
	}
	if account, err := accountDB.authenticateAccount(ctx, "alice", ""); err != nil || account != alice {
		t.Fatalf("empty-password login: %v", err)
	}
	bob, err := accountDB.registerAccount(ctx, "Bob", "bob", "existing rule")
	if err != nil {
		t.Fatal(err)
	}
	u, err := accountDB.createLoginSession(ctx, alice.Username, alice)
	if err != nil {
		t.Fatal(err)
	}
	msg := Message{SessionID: u.ID, ClientID: "first", Nickname: u.Nickname, Kind: "text", Text: "before\x00after"}
	first, err := store.SaveMessage(msg)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.SaveMessage(msg)
	if err != nil || saved.ID != first.ID || saved.Text != "before\x00after" {
		t.Fatalf("duplicate public message: %v", err)
	}
	social := store.metadata.(socialMetadata)
	if err := social.requestFriend(ctx, alice, bob); err != nil {
		t.Fatal(err)
	}
	list, err := social.listFriends(ctx, bob.ID)
	if err != nil || len(list.Incoming) != 1 {
		t.Fatalf("incoming friends: %+v %v", list, err)
	}
	if err := social.acceptFriend(ctx, bob.ID, alice.ID, list.Incoming[0].Generation); err != nil {
		t.Fatal(err)
	}
	list, err = social.listFriends(ctx, alice.ID)
	if err != nil || len(list.Friends) != 1 {
		t.Fatalf("friends: %+v %v", list, err)
	}
	generation := list.Friends[0].Generation
	dm, _, err := social.sendDirect(ctx, alice.ID, bob.ID, generation, "first", "private\x00text")
	if err != nil {
		t.Fatal(err)
	}
	page, err := social.messagePage(ctx, bob.ID, alice.ID, generation, 0)
	if err != nil || len(page) != 1 || page[0] != dm {
		t.Fatalf("private message history: %+v %v", page, err)
	}
	size := int64(1)
	f, _, err := store.createFile(fileInput{ClientID: "first", Name: "a.txt", Size: &size, Mode: "channel", ChannelID: PublicChannel}, 30, u.ID, u)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.advanceFile(f.ID, 0, 1); err != nil {
		t.Fatal(err)
	}
	if _, msg, err := store.completeFile(f); err != nil || msg == nil || msg.ID <= first.ID {
		t.Fatalf("channel file publication: %+v %v", msg, err)
	}
	messages, err := store.Messages(0, 0, 50)
	if err != nil || len(messages) != 2 || messages[1].File == nil || messages[1].File.ID != f.ID {
		t.Fatalf("channel history: %+v %v", messages, err)
	}
}

func TestPostgresSQLiteMigrationPreservesHistory(t *testing.T) {
	testSQLiteMigrationAndFileHistory(t, isolatedPostgres(t))
}

func TestPostgresMongoMigrationPreservesRevocationAndConversation(t *testing.T) {
	uri := os.Getenv("TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("TEST_MONGODB_URI is not configured")
	}
	target := isolatedPostgres(t)
	ctx := context.Background()
	name := "comm_tcp_test_" + randomID()[:12]
	source, err := OpenMongoStore(ctx, uri, name)
	if err != nil {
		t.Fatal(err)
	}
	m := source.metadata.(*mongoStore)
	defer source.Close()
	defer m.database.Drop(ctx)
	alice, err := m.registerAccount(ctx, "Alice", "alice", "")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := m.registerAccount(ctx, "Bob", "bob", "old password")
	if err != nil {
		t.Fatal(err)
	}
	active, err := m.createLoginSession(ctx, alice.Username, alice)
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := m.createLoginSession(ctx, alice.Username, alice)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteSession(revoked.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.requestFriend(ctx, alice, bob); err != nil {
		t.Fatal(err)
	}
	r, err := m.relation(ctx, bob.ID, alice.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.acceptFriend(ctx, bob.ID, alice.ID, r.Generation); err != nil {
		t.Fatal(err)
	}
	r, err = m.relation(ctx, alice.ID, bob.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"one", "two"} {
		if _, _, err := m.sendDirect(ctx, alice.ID, bob.ID, r.Generation, text, text); err != nil {
			t.Fatal(err)
		}
	}
	r, err = m.relation(ctx, alice.ID, bob.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	// Existing MongoDB can expose its latest message in both collections
	// if a send stopped after archiving the old latest.
	if _, err := m.dmArchive().InsertOne(ctx, archiveMessage{Pair: r.ID, Message: *r.Latest}); err != nil {
		t.Fatal(err)
	}
	if _, err := source.SaveMessage(Message{ClientID: "old", SessionID: active.ID, Kind: "text", Text: "old public"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.counters.UpdateByID(ctx, "messages", bson.M{"$set": bson.M{"value": 50}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		report, err := target.MigrateMongo(ctx, uri, name)
		if err != nil || report.Accounts != 2 || report.DirectMessages != 2 || report.Messages != 1 {
			t.Fatalf("report %+v: %v", report, err)
		}
	}
	if _, err := target.Session(revoked.Token); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("migration revived a revoked session")
	}
	if u, err := target.Session(active.Token); err != nil || u.AccountID != alice.ID {
		t.Fatalf("existing session: %+v %v", u, err)
	}
	pgSocial := target.metadata.(socialMetadata)
	if account, err := pgSocial.authenticateAccount(ctx, "alice", ""); err != nil || account != alice {
		t.Fatalf("migrated empty password: %+v %v", account, err)
	}
	page, err := pgSocial.messagePage(ctx, bob.ID, alice.ID, r.Generation, 0)
	if err != nil || len(page) != 2 || page[0].Text != "one" || page[1].Text != "two" {
		t.Fatalf("private history: %+v %v", page, err)
	}
	if next, _, err := pgSocial.sendDirect(ctx, bob.ID, alice.ID, r.Generation, "three", "three"); err != nil || next.ID != 3 {
		t.Fatalf("continuing private history: %+v %v", next, err)
	}
	if next, err := target.SaveMessage(Message{ClientID: "new", SessionID: active.ID, Kind: "text", Text: "new public"}); err != nil || next.ID <= 50 {
		t.Fatalf("continuing public history: %+v %v", next, err)
	}
}
