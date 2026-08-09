// Package querylog appends every search query to a JSONL file under .pkb, so
// the accumulated log can later seed a search eval/validation suite. Only the
// query and the indexed commit are recorded; results can be reconstructed by
// re-running the query against that commit's index.
package querylog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/dlants/pkb/internal/paths"
)

// Path is the repo-relative location of the query log.
const Path = paths.MetadataDir + "/queries.jsonl"


// Entry is one JSONL record.
type Entry struct {
	Timestamp string `json:"timestamp"`
	Query     string `json:"query"`
	Commit    string `json:"commit,omitempty"`
}

// Append writes one entry to the log. Appends of lines under the pipe buffer
// size are atomic, so concurrent pkb invocations cannot interleave records.
func Append(root paths.AbsPath, e Entry) error {
	if e.Timestamp == "" {
		e.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	p := filepath.Join(string(root), filepath.FromSlash(Path))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}
