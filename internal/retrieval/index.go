package retrieval

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/filelock"
)

// Document is eligible saved knowledge after its owner has checked scope,
// expiry, and source freshness. No text is stored in the vector index.
type Document struct{ ID, Text string }
type Hit struct {
	ID         string
	Similarity float64
}

// maxDocuments bounds one scope's index. Vectors are scored as they are read
// from SQLite, so memory use does not grow with the number of documents.
const maxDocuments = 16384

// Search incrementally updates one provider/scope index, then returns semantic
// candidates. A caller can continue lexically when this returns an error.
func Search(ctx context.Context, stateDir, scope, query string, documents []Document, embedder Embedder, limit int) ([]Hit, error) {
	if embedder == nil || strings.TrimSpace(query) == "" {
		return nil, errors.New("semantic search is unavailable")
	}
	if len(documents) > maxDocuments {
		return nil, errors.New("semantic index is above its bounded size")
	}
	root, err := indexRoot(stateDir)
	if err != nil {
		return nil, err
	}
	unlock, err := lockIndex(ctx, root)
	if err != nil {
		return nil, err
	}
	defer unlock()
	db, err := openVectors(ctx, root)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	name := indexName(embedder.ID(), scope)
	known := map[string]string{}
	rows, err := db.QueryContext(ctx, `SELECT key, hash FROM entries WHERE idx = ?`, name)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key, hash string
		if err := rows.Scan(&key, &hash); err != nil {
			rows.Close()
			return nil, err
		}
		known[key] = hash
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	current := map[string]bool{}
	type pending struct{ key, doc, hash, text string }
	var missing []pending
	for _, document := range documents {
		if document.ID == "" || len(document.ID) > 128 {
			return nil, errors.New("invalid semantic document ID")
		}
		if _, err := os.Stat(forgottenPath(root, document.ID)); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		for part, chunk := range chunks(document.Text) {
			key := fmt.Sprintf("%s#%d", document.ID, part)
			current[key] = true
			digest := sha256.Sum256([]byte(chunk))
			hash := hex.EncodeToString(digest[:])
			if known[key] == hash {
				continue
			}
			missing = append(missing, pending{key, document.ID, hash, chunk})
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for key := range known {
		if !current[key] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE idx = ? AND key = ?`, name, key); err != nil {
				return nil, err
			}
		}
	}
	for start := 0; start < len(missing); start += 16 {
		end := min(start+16, len(missing))
		texts := make([]string, 0, end-start)
		for _, item := range missing[start:end] {
			texts = append(texts, item.text)
		}
		vectors, err := embedder.Embed(ctx, texts)
		if err != nil {
			return nil, err
		}
		if len(vectors) != end-start {
			return nil, errors.New("semantic embedding count mismatch")
		}
		for i, vector := range vectors {
			if err := validVector(vector); err != nil {
				return nil, err
			}
			item := missing[start+i]
			if _, err := tx.ExecContext(ctx, `INSERT INTO entries(idx, key, doc, hash, vector) VALUES (?, ?, ?, ?, ?)
ON CONFLICT(idx, key) DO UPDATE SET doc = excluded.doc, hash = excluded.hash, vector = excluded.vector`, name, item.key, item.doc, item.hash, encodeVector(vector)); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if len(current) == 0 {
		return nil, nil
	}
	vectors, err := searchEmbedding(ctx, embedder, query)
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, errors.New("semantic query embedding count mismatch")
	}
	if err := validVector(vectors[0]); err != nil {
		return nil, err
	}
	best := map[string]float64{}
	rows, err = db.QueryContext(ctx, `SELECT key, doc, vector FROM entries WHERE idx = ?`, name)
	if err != nil {
		return nil, err
	}
	vector := make([]float32, 0, len(vectors[0]))
	for rows.Next() {
		var key, doc string
		var blob []byte
		if err := rows.Scan(&key, &doc, &blob); err != nil {
			rows.Close()
			return nil, err
		}
		if !current[key] {
			continue
		}
		vector = decodeVector(blob, vector[:0])
		if len(vector) != len(vectors[0]) {
			continue
		}
		if score := cosine(vector, vectors[0]); score > best[doc] {
			best[doc] = score
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, len(best))
	for id, score := range best {
		if score >= 0.45 {
			hits = append(hits, Hit{id, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Similarity == hits[j].Similarity {
			return hits[i].ID < hits[j].ID
		}
		return hits[i].Similarity > hits[j].Similarity
	})
	if limit < 0 {
		limit = 0
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

func chunks(text string) []string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return nil
	}
	result := []string{}
	for start := 0; start < len(runes); {
		end := min(start+1500, len(runes))
		result = append(result, string(runes[start:end]))
		if end == len(runes) {
			break
		}
		start = end - 150
	}
	return result
}

func validVector(vector []float32) error {
	if len(vector) < 16 || len(vector) > 4096 {
		return errors.New("invalid embedding dimension")
	}
	for _, value := range vector {
		if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return errors.New("invalid embedding value")
		}
	}
	return nil
}
func cosine(a, b []float32) float64 {
	var dot, aa, bb float64
	for i, value := range a {
		x, y := float64(value), float64(b[i])
		dot += x * y
		aa += x * x
		bb += y * y
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return dot / math.Sqrt(aa*bb)
}
func indexRoot(stateDir string) (string, error) {
	if stateDir == "" {
		return "", errors.New("semantic state directory is required")
	}
	root := filepath.Join(stateDir, names.Data(stateDir), "retrieval")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	if err := os.Chmod(root, 0700); err != nil {
		return "", err
	}
	return root, nil
}

func lockIndex(ctx context.Context, root string) (func(), error) {
	file, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		if err := filelock.Lock(file, filelock.Exclusive|filelock.Nonblocking); err == nil {
			return func() { _ = filelock.Unlock(file); _ = file.Close() }, nil
		} else if !errors.Is(err, filelock.ErrWouldBlock) {
			_ = file.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			_ = file.Close()
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}
func indexName(embedder, scope string) string {
	hash := sha256.Sum256([]byte(embedder + "\x00" + scope))
	return hex.EncodeToString(hash[:])
}
func forgottenPath(root, id string) string {
	hash := sha256.Sum256([]byte(id))
	return filepath.Join(root, ".forgotten-"+hex.EncodeToString(hash[:]))
}

// DropID removes a forgotten record's vectors from every backend/scope index.
func DropID(stateDir, id string) error {
	return clearID(stateDir, id, true)
}

// InvalidateID clears cached vectors for a live record without excluding it
// from later searches. Call only after saving the authoritative record, while
// holding its owner's mutation lock. This also repairs deletion markers left
// by older save/correction paths; a genuinely forgotten record must use DropID.
func InvalidateID(stateDir, id string) error {
	return clearID(stateDir, id, false)
}

func clearID(stateDir, id string, forgotten bool) error {
	if id == "" || len(id) > 128 {
		return errors.New("invalid semantic document ID")
	}
	root, err := indexRoot(stateDir)
	if err != nil {
		return err
	}
	unlock, err := lockIndex(context.Background(), root)
	if err != nil {
		return err
	}
	defer unlock()
	if forgotten {
		marker, err := os.OpenFile(forgottenPath(root, id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if marker != nil {
			if err := marker.Close(); err != nil {
				return err
			}
		}
	}
	db, err := openVectors(context.Background(), root)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec(`DELETE FROM entries WHERE doc = ?`, id); err != nil {
		return err
	}
	if !forgotten {
		if err := os.Remove(forgottenPath(root, id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Timeout keeps embedding setup from blocking a normal Work turn indefinitely.
func Timeout(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 15*time.Second)
}
