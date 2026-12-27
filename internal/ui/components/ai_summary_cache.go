package components

import (
	"encoding/json"
	"sort"
	"time"

	"mygo_demo/internal/database/repo"
)

// aiSummaryCacheMaxEntries caps how many generated topic summaries are kept
// in the single settings row, so the table never accumulates stale keys.
const aiSummaryCacheMaxEntries = 30

// aiSummaryCacheRecord is one topic's last successful summary. Raw model
// text is kept alongside the commenter directory and reply count it was
// checked against, so restoring it on another window parses to the exact
// same view rather than re-filtering names against a partial reply page.
type aiSummaryCacheRecord struct {
	TopicID    int               `json:"topic_id"`
	Model      string            `json:"model"`
	Text       string            `json:"text"`
	ReplyCount int               `json:"reply_count"`
	Directory  map[string]string `json:"directory"`
	UpdatedAt  int64             `json:"updated_at"`
}

// lookupAISummaryCache returns the cached summary for one topic, if present.
func lookupAISummaryCache(settings *repo.Settings, topicID int) (aiSummaryCacheRecord, bool) {
	if settings == nil || topicID < 1 {
		return aiSummaryCacheRecord{}, false
	}
	records := readAISummaryCacheRecords(settings)
	rec, ok := records[topicID]
	return rec, ok
}

// storeAISummaryCache saves one topic's successful summary, evicting the
// oldest records past the cap.
func storeAISummaryCache(settings *repo.Settings, rec aiSummaryCacheRecord) {
	if settings == nil || rec.TopicID < 1 || rec.Text == "" {
		return
	}
	records := readAISummaryCacheRecords(settings)
	rec.UpdatedAt = time.Now().UnixNano()
	records[rec.TopicID] = rec

	if len(records) > aiSummaryCacheMaxEntries {
		all := make([]aiSummaryCacheRecord, 0, len(records))
		for _, r := range records {
			all = append(all, r)
		}
		sort.Slice(all, func(i, j int) bool { return all[i].UpdatedAt > all[j].UpdatedAt })
		records = make(map[int]aiSummaryCacheRecord, aiSummaryCacheMaxEntries)
		for _, r := range all[:aiSummaryCacheMaxEntries] {
			records[r.TopicID] = r
		}
	}

	data, err := json.Marshal(records)
	if err != nil {
		return
	}
	_ = settings.Set(repo.AISummariesCacheKey, string(data))
}

func readAISummaryCacheRecords(settings *repo.Settings) map[int]aiSummaryCacheRecord {
	records := map[int]aiSummaryCacheRecord{}
	raw, ok, err := settings.Get(repo.AISummariesCacheKey)
	if err != nil || !ok || raw == "" {
		return records
	}
	_ = json.Unmarshal([]byte(raw), &records)
	if records == nil {
		records = map[int]aiSummaryCacheRecord{}
	}
	return records
}
