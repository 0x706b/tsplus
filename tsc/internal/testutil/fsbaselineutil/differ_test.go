package fsbaselineutil

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/collections"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/iovfs"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/vfstest"
	"gotest.tools/v3/assert"
)

func TestContentProjectionDoesNotChangeSnapshots(t *testing.T) {
	t.Parallel()
	fs := vfstest.FromMap(map[string]any{"/file.txt": "original"}, tspath.CaseSensitive).(iovfs.FsWithSys)
	d := &FSDiffer{FS: fs, WrittenFiles: &collections.SyncSet[tspath.RootedFilePath]{}}
	render := d.CaptureFSwithDiff()
	assert.Equal(t, d.SerializedDiff().Snap["/file.txt"].Content, "original")
	assert.Equal(t, len(d.ChangedPaths()), 0)
	assert.NilError(t, fs.WriteFile("/file.txt", "modified"))
	assert.Equal(t, len(d.ChangedPaths()), 1)
	var newer strings.Builder
	d.BaselineFSwithDiff(&newer)
	assert.Assert(t, strings.Contains(newer.String(), "modified"))
	d.FormatContent = func(path, content string, captured *Snapshot) string {
		assert.Equal(t, path, "/file.txt")
		assert.Equal(t, content, "original")
		assert.Equal(t, captured.Snap[path].Content, "original")
		return "display only"
	}
	var initial strings.Builder
	render(&initial)
	assert.Assert(t, strings.Contains(initial.String(), "display only"))
	assert.Equal(t, d.SerializedDiff().Snap["/file.txt"].Content, "modified")
	actual, _ := fs.ReadFile("/file.txt")
	assert.Equal(t, actual, "modified")
	assert.Equal(t, len(d.ChangedPaths()), 0)
}
