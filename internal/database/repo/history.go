package repo

import (
	"database/sql"
	"fmt"
	"time"

	"mygo_demo/internal/database"
)

// maxHistoryEntries is how many visited topics are kept; older ones are
// pruned as new topics are visited so the table cannot grow without end.
const maxHistoryEntries = 200

// HistoryTopic is one topic the member opened.
type HistoryTopic struct {
	TopicID    int
	TopicTitle string
	NodeName   string
	AvatarURL  string
	MemberName string
	VisitedAt  time.Time
}

// History is the repository of topics the member has visited.
type History struct {
	db *sql.DB
}

// NewHistory returns a history repository backed by conn.
func NewHistory(conn *database.DB) *History {
	return &History{db: conn.SQL()}
}

// Visit records that a topic was opened: a new row is added, or an existing
// one moves to the top with its latest title, node and poster. Rows past the
// cap are pruned so only the most recent visits remain.
func (r *History) Visit(topicID int, title, nodeName, avatarURL, memberName string) error {
	if topicID < 1 {
		return fmt.Errorf("invalid topic id: %d", topicID)
	}

	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("begin history visit: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`INSERT INTO history (topic_id, topic_title, node_name, avatar_url, member_name, visited_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(topic_id) DO UPDATE SET
			topic_title = excluded.topic_title,
			node_name = excluded.node_name,
			avatar_url = COALESCE(NULLIF(excluded.avatar_url, ''), avatar_url),
			member_name = COALESCE(NULLIF(excluded.member_name, ''), member_name),
			visited_at = excluded.visited_at`,
		topicID, title, nodeName, avatarURL, memberName, time.Now().Unix()); err != nil {
		return fmt.Errorf("record history visit %d: %w", topicID, err)
	}
	if _, err := tx.Exec(`DELETE FROM history WHERE topic_id NOT IN
		(SELECT topic_id FROM history ORDER BY visited_at DESC, topic_id LIMIT ?)`,
		maxHistoryEntries); err != nil {
		return fmt.Errorf("prune history: %w", err)
	}
	return tx.Commit()
}

// List returns the most recently visited topics first, at most limit.
func (r *History) List(limit int) ([]HistoryTopic, error) {
	if limit <= 0 {
		limit = maxHistoryEntries
	}
	rows, err := r.db.Query(`SELECT topic_id, topic_title, node_name, avatar_url, member_name, visited_at
		FROM history ORDER BY visited_at DESC, topic_id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}
	defer rows.Close()

	var out []HistoryTopic
	for rows.Next() {
		var (
			h         HistoryTopic
			visitedAt int64
		)
		if err := rows.Scan(&h.TopicID, &h.TopicTitle, &h.NodeName, &h.AvatarURL, &h.MemberName, &visitedAt); err != nil {
			return nil, fmt.Errorf("scan history: %w", err)
		}
		h.VisitedAt = time.Unix(visitedAt, 0)
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list history: %w", err)
	}
	return out, nil
}

// UpdatePoster fills in the poster of an older visit that was recorded
// before avatars were stored. It leaves the title, node and visit time
// untouched, and is a no-op for a topic that is no longer in the table.
func (r *History) UpdatePoster(topicID int, avatarURL, memberName string) error {
	if topicID < 1 {
		return fmt.Errorf("invalid topic id: %d", topicID)
	}
	if _, err := r.db.Exec(`UPDATE history SET avatar_url = ?, member_name = ? WHERE topic_id = ?`,
		avatarURL, memberName, topicID); err != nil {
		return fmt.Errorf("update history poster %d: %w", topicID, err)
	}
	return nil
}

// Count returns how many topics have been visited.
func (r *History) Count() (int, error) {
	var count int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM history`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count history: %w", err)
	}
	return count, nil
}

// Remove drops one topic from the history. Removing one that is absent is
// not an error.
func (r *History) Remove(topicID int) error {
	if _, err := r.db.Exec(`DELETE FROM history WHERE topic_id = ?`, topicID); err != nil {
		return fmt.Errorf("remove history %d: %w", topicID, err)
	}
	return nil
}

// Clear drops every visited topic.
func (r *History) Clear() error {
	if _, err := r.db.Exec(`DELETE FROM history`); err != nil {
		return fmt.Errorf("clear history: %w", err)
	}
	return nil
}
