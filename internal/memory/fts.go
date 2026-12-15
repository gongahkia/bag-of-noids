package memory

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/retrieval"
	_ "modernc.org/sqlite"
)

// The recall index is a rebuildable cache of saved memory text for full-text
// search. Words match by stem ("meetings" finds "meeting") and results rank
// by BM25. It lives beside the chat index, outside the memory folder that may
// sync between devices, and any failure falls back to plain word matching.
const recallIndexName = "memory-recall-v1.sqlite"

func (s Store) recallIndexPath() string {
	return filepath.Join(filepath.Dir(s.root), "cache", recallIndexName)
}

func recallURL(path string) string {
	path = filepath.ToSlash(path)
	if len(path) > 1 && path[1] == ':' && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	values := url.Values{}
	for _, pragma := range []string{"busy_timeout(2000)", "journal_mode(WAL)", "synchronous(NORMAL)", "cache_size(-1024)", "temp_store(MEMORY)", "trusted_schema(OFF)", "secure_delete(ON)", "max_page_count(65536)"} {
		values.Add("_pragma", pragma)
	}
	u.RawQuery = values.Encode()
	return u.String()
}

func openRecallIndex(ctx context.Context, path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil && (!info.Mode().IsRegular() || info.Size() > 256<<20) {
		return nil, errors.New("memory recall index is invalid or too large")
	}
	db, err := sql.Open("sqlite", recallURL(path))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `CREATE VIRTUAL TABLE IF NOT EXISTS recall USING fts5(id UNINDEXED, body, tokenize='porter unicode61');
CREATE TABLE IF NOT EXISTS revisions(id TEXT PRIMARY KEY, rev TEXT NOT NULL);`); err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return db, nil
}

func recallBody(r Record) string { return r.Text + "\n" + r.Kind + "\n" + r.Source }

func recallRevision(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:16])
}

// syncRecallIndex brings the index up to date for these records and drops
// rows for memories whose files no longer exist.
func syncRecallIndex(ctx context.Context, db *sql.DB, records []Record, onDisk map[string]bool) error {
	known := map[string]string{}
	rows, err := db.QueryContext(ctx, `SELECT id, rev FROM revisions`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, rev string
		if err := rows.Scan(&id, &rev); err != nil {
			rows.Close()
			return err
		}
		known[id] = rev
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current := map[string]bool{}
	for _, record := range records {
		body := recallBody(record)
		rev := recallRevision(body)
		current[record.ID] = true
		if known[record.ID] == rev {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recall WHERE id = ?`, record.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recall(id, body) VALUES (?, ?)`, record.ID, body); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO revisions(id, rev) VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET rev = excluded.rev`, record.ID, rev); err != nil {
			return err
		}
	}
	for id := range known {
		if current[id] || onDisk[id] {
			continue
		}
		if err := dropRecallRow(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func dropRecallRow(ctx context.Context, db execer, id string) error {
	if _, err := db.ExecContext(ctx, `DELETE FROM recall WHERE id = ?`, id); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM revisions WHERE id = ?`, id)
	return err
}

// forgetRecall removes deleted memories from the index at once, so their text
// does not wait in the cache for the next search. A missing index is fine.
func (s Store) forgetRecall(ids ...string) {
	path := s.recallIndexPath()
	if _, err := os.Lstat(path); err != nil || len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	db, err := openRecallIndex(ctx, path)
	if err != nil {
		return
	}
	defer db.Close()
	for _, id := range ids {
		if dropRecallRow(ctx, db, id) != nil {
			// The next search prunes it from the file list instead.
			return
		}
	}
}

func (s Store) memoryFilesOnDisk() (map[string]bool, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if name := entry.Name(); !entry.IsDir() && filepath.Ext(name) == ".json" {
			ids[strings.TrimSuffix(name, ".json")] = true
		}
	}
	return ids, nil
}

func ftsTerm(term string) string { return `"` + strings.ReplaceAll(term, `"`, `""`) + `"` }

const maxRankedTerms = 64

var errTooManyTerms = errors.New("query has too many words for ranked recall")

// rankedSearch returns eligible records that share at least two query words
// (or every word of a shorter query), by stem, ordered by BM25 relevance with
// a boost for the current goal.
func (s Store) rankedSearch(records []Record, query, goalID string, limit int) ([]Record, error) {
	terms := make([]string, 0, 12)
	for term := range tokenize(query) {
		terms = append(terms, term)
	}
	sort.Strings(terms)
	// Every word counts, as in exact matching; a very long query (a scheduled
	// task's prompt and event) uses exact matching rather than one index
	// query per word.
	if len(terms) > maxRankedTerms {
		return nil, errTooManyTerms
	}
	if len(terms) == 0 || len(records) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	db, err := openRecallIndex(ctx, s.recallIndexPath())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	onDisk, err := s.memoryFilesOnDisk()
	if err != nil {
		return nil, err
	}
	if err := syncRecallIndex(ctx, db, records, onDisk); err != nil {
		return nil, err
	}
	eligible := make(map[string]Record, len(records))
	for _, record := range records {
		eligible[record.ID] = record
	}
	matched := map[string][]string{}
	for _, term := range terms {
		rows, err := db.QueryContext(ctx, `SELECT id FROM recall WHERE recall MATCH ?`, "body:"+ftsTerm(term))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			if _, ok := eligible[id]; ok {
				matched[id] = append(matched[id], term)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	quoted := make([]string, len(terms))
	for i, term := range terms {
		quoted[i] = ftsTerm(term)
	}
	rank := map[string]float64{}
	rows, err := db.QueryContext(ctx, `SELECT id, bm25(recall) FROM recall WHERE recall MATCH ? ORDER BY bm25(recall) LIMIT 400`, "body:("+strings.Join(quoted, " OR ")+")")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var score float64
		if err := rows.Scan(&id, &score); err != nil {
			rows.Close()
			return nil, err
		}
		rank[id] = -score // bm25 is lower for better matches
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	type scored struct {
		record Record
		score  float64
	}
	need := min(2, len(terms))
	var results []scored
	for id, words := range matched {
		if len(words) < need {
			continue
		}
		record := eligible[id]
		record.MatchedTerms = words
		record.MatchScope = "global"
		score := float64(len(words)) + rank[id]
		if goalID != "" && record.GoalID == goalID {
			score += 2
			record.MatchScope = "goal"
		}
		results = append(results, scored{record, score})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		if !results[i].record.UpdatedAt.Equal(results[j].record.UpdatedAt) {
			return results[i].record.UpdatedAt.After(results[j].record.UpdatedAt)
		}
		return results[i].record.ID < results[j].record.ID
	})
	limit = max(0, min(limit, len(results)))
	out := make([]Record, 0, limit)
	for _, result := range results[:limit] {
		out = append(out, result.record)
	}
	return out, nil
}

// dropRecall removes a deleted memory from both recall indexes.
func (s Store) dropRecall(id string) error {
	s.forgetRecall(id)
	return retrieval.DropID(filepath.Dir(filepath.Dir(s.root)), id)
}
