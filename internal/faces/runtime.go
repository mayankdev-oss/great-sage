// Package faces runs the pinned offline CPU models. Keep its tensors,
// landmarks and embeddings internal to the Go process.
package faces

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/mayankdev-oss/great-sage/internal/wincrt"
	ort "github.com/yalue/onnxruntime_go"
)

var ErrUnavailable = errors.New("face search needs verified models and the CPU runtime")
var ErrInference = errors.New("could not process this photo")

//go:embed assets.json
var assets []byte
var release struct {
	Pipeline string
	Assets   []struct{ Name, SHA256 string }
}

func init() {
	if err := json.Unmarshal(assets, &release); err != nil {
		panic(err)
	}
}
func Version() string { return release.Pipeline }

// The environment is global to the binding. Only model sessions live for
// the lifetime of an unlocked vault.
var initialize = sync.OnceValue(func() error {
	if err := ort.InitializeEnvironment(ort.WithLogLevelError()); err != nil {
		return ErrUnavailable
	}
	if err := ort.DisableTelemetry(); err != nil {
		return ErrUnavailable
	}
	return nil
})

type Engine struct {
	detector, recognizer *ort.DynamicAdvancedSession
}

func (e *Engine) Close() {
	if e.detector != nil {
		e.detector.Destroy()
		e.detector = nil
	}
	if e.recognizer != nil {
		e.recognizer.Destroy()
		e.recognizer = nil
	}
}

func Open() (*Engine, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, ErrUnavailable
	}
	return OpenDirectory(filepath.Dir(exe))
}

// dir is an installation or test directory, never an input from WebView.
func OpenDirectory(dir string) (*Engine, error) {
	if !filepath.IsAbs(dir) || !wincrt.Inference() {
		return nil, ErrUnavailable
	}
	var files [3][]byte
	for i, a := range release.Assets[:3] {
		path := filepath.Join(dir, a.Name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
			return nil, ErrUnavailable
		}
		data, err := os.ReadFile(path)
		sum := sha256.Sum256(data)
		if err != nil || hex.EncodeToString(sum[:]) != a.SHA256 {
			return nil, ErrUnavailable
		}
		files[i] = data
	}
	ort.SetSharedLibraryPath(filepath.Join(dir, release.Assets[0].Name))
	if initialize() != nil {
		return nil, ErrUnavailable
	}
	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, ErrUnavailable
	}
	defer options.Destroy()
	if options.SetIntraOpNumThreads(2) != nil || options.SetInterOpNumThreads(1) != nil || options.DisableProfiling() != nil {
		return nil, ErrUnavailable
	}
	e := &Engine{}
	outputs := []string{"cls_8", "cls_16", "cls_32", "obj_8", "obj_16", "obj_32", "bbox_8", "bbox_16", "bbox_32", "kps_8", "kps_16", "kps_32"}
	e.detector, err = ort.NewDynamicAdvancedSessionWithONNXData(files[1], []string{"input"}, outputs, options)
	if err == nil {
		e.recognizer, err = ort.NewDynamicAdvancedSessionWithONNXData(files[2], []string{"data"}, []string{"fc1"}, options)
	}
	if err != nil {
		e.Close()
		return nil, ErrUnavailable
	}
	return e, nil
}

// Only the callback may access output slices. The binding owns their memory.
func run(s *ort.DynamicAdvancedSession, pixels []float32, w, h, count int, consume func([][]float32) error) error {
	defer clear(pixels)
	if s == nil {
		return ErrUnavailable
	}
	input, err := ort.NewTensor(ort.NewShape(1, 3, int64(h), int64(w)), pixels)
	if err != nil {
		return ErrInference
	}
	defer input.Destroy()
	out := make([]ort.Value, count)
	defer func() {
		for _, v := range out {
			if v != nil {
				if t, ok := v.(*ort.Tensor[float32]); ok {
					clear(t.GetData())
				}
				v.Destroy()
			}
		}
	}()
	if err = s.Run([]ort.Value{input}, out); err != nil {
		return ErrInference
	}
	values := make([][]float32, count)
	for i, v := range out {
		tensor, ok := v.(*ort.Tensor[float32])
		if !ok {
			return ErrInference
		}
		values[i] = tensor.GetData()
	}
	return consume(values)
}
