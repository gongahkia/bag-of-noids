package retrieval

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	_ "modernc.org/sqlite"
)

// Vectors live in one SQLite cache per profile. No document text is stored,
// only chunk hashes and vectors, as in the JSON index it replaces.
const vectorsName = "vectors-v1.sqlite"

var legacyIndex = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

func openVectors(ctx context.Context, root string) (*sql.DB, error) {
	path := filepath.Join(root, vectorsName)
	if info, err := os.Lstat(path); err == nil && (!info.Mode().IsRegular() || info.Size() > 1<<30) {
		return nil, errors.New("semantic index is invalid or too large")
	}
	slashed := filepath.ToSlash(path)
	if len(slashed) > 1 && slashed[1] == ':' && !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	u := url.URL{Scheme: "file", Path: slashed}
	values := url.Values{}
	for _, pragma := range []string{"busy_timeout(2000)", "journal_mode(WAL)", "synchronous(NORMAL)", "cache_size(-2048)", "temp_store(MEMORY)", "trusted_schema(OFF)", "secure_delete(ON)", "max_page_count(262144)"} {
		values.Add("_pragma", pragma)
	}
	u.RawQuery = values.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS entries(idx TEXT NOT NULL, key TEXT NOT NULL, doc TEXT NOT NULL, hash TEXT NOT NULL, vector BLOB NOT NULL, PRIMARY KEY(idx, key));
CREATE INDEX IF NOT EXISTS entries_doc ON entries(doc);`); err != nil {
		db.Close()
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	removeLegacyIndexes(root)
	return db, nil
}

// removeLegacyIndexes deletes the JSON vector files this store replaced; they
// are rebuildable caches, and keeping them would keep forgotten vectors.
func removeLegacyIndexes(root string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() && legacyIndex.MatchString(entry.Name()) {
			_ = os.Remove(filepath.Join(root, entry.Name()))
		}
	}
}

func encodeVector(vector []float32) []byte {
	out := make([]byte, 4*len(vector))
	for i, value := range vector {
		binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(value))
	}
	return out
}

func decodeVector(blob []byte, into []float32) []float32 {
	if len(blob)%4 != 0 {
		return into[:0]
	}
	for i := 0; i < len(blob); i += 4 {
		into = append(into, math.Float32frombits(binary.LittleEndian.Uint32(blob[i:])))
	}
	return into
}
