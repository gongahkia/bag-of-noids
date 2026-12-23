package workchange

import (
	"bytes"
	"context"
	"path/filepath"
	"sync"

	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

// ArtifactOutput attaches observation to a run's private output root. Renderers
// can supply the original template bytes they actually used as the new file's
// baseline. Existing staged output takes precedence on later edits.
func (r Recorder) ArtifactOutput(ctx context.Context, root workspace.Root) workspace.Root {
	if !r.Enabled() {
		return root
	}
	var mu sync.Mutex
	return root.ObserveWrites(func(path string, template []byte) func(error) {
		if Limit(path) == 0 {
			return nil
		}
		mu.Lock()
		name := filepath.ToSlash(path)
		op := r.Start("edit", name, nil)
		op.Executing()
		before, known := Read(root, path)
		if known && before == nil {
			before = template
		}
		return func(err error) {
			defer mu.Unlock()
			var changes []Change
			omitted := false
			if err == nil {
				after, read := Read(root, path)
				switch {
				case !known || !read:
					omitted = true
				case bytes.Equal(before, after) && (before == nil) == (after == nil):
				default:
					if change, ok := Verified(name, before, after); ok {
						changes = append(changes, change)
					} else {
						omitted = true
					}
				}
			}
			op.Finish(ctx, changes, nil, omitted, err)
		}
	})
}
