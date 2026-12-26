package faces

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMissingAssets(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		if engine, err := OpenDirectory(dir); engine != nil || err != ErrUnavailable {
			t.Fatal("accepted missing or invalid file")
		}
		if err := os.WriteFile(filepath.Join(dir, "onnxruntime.dll"), []byte("invalid"), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func testEngine(t *testing.T) *Engine {
	t.Helper()
	if os.Getenv("FV_FACE_TEST") != "1" {
		t.Skip("optional native face test")
	}
	dir, err := filepath.Abs("../../native")
	if err != nil {
		t.Fatal(err)
	}
	e, err := OpenDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}
func TestLoadModels(t *testing.T) { testEngine(t) }
