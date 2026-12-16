package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestMigrateHistoryAvatarColumns checks that a database created before the
// poster columns existed gains them on Open, without losing existing rows,
// and that a second Open is harmless.
func TestMigrateHistoryAvatarColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mygo.db")

	// Simulate an older database: the history table without avatar columns.
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open old db: %v", err)
	}
	_, err = old.Exec(`CREATE TABLE history (
		topic_id INTEGER PRIMARY KEY,
		topic_title TEXT NOT NULL DEFAULT '',
		node_name TEXT NOT NULL DEFAULT '',
		visited_at INTEGER NOT NULL
	);
	INSERT INTO history (topic_id, topic_title, node_name, visited_at)
		VALUES (7, 'kept', 'go', 100);`)
	if err != nil {
		t.Fatalf("create old schema: %v", err)
	}
	old.Close()

	// Opening through the app runs the schema and the migration.
	conn, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer conn.Close()
	if err := migrateHistoryAvatarColumns(conn.SQL()); err != nil {
		t.Fatalf("migrate again: %v", err)
	}

	var title, avatar, member string
	if err := conn.SQL().QueryRow(`SELECT topic_title, avatar_url, member_name FROM history WHERE topic_id = 7`).
		Scan(&title, &avatar, &member); err != nil {
		t.Fatalf("read migrated row: %v", err)
	}
	if title != "kept" {
		t.Errorf("title = %q, want kept", title)
	}
	if avatar != "" || member != "" {
		t.Errorf("new columns should default empty, got %q / %q", avatar, member)
	}
}
