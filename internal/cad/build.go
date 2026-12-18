// Package cad runs a fixed solid modeller in a bounded child process. Only
// typed numbers and boolean operation names cross the process boundary.
package cad

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

//go:embed build.py
var script string

var ErrKernel = errors.New("CAD kernel unavailable")

type Invalid string

func (s Invalid) Error() string { return string(s) }

type Body struct {
	Size          [3]float64
	Volume, Floor float64
	STEP, STL     []byte
}

// Coalesce concurrent downloads and bound both CPU and resident cache size.
// The versioned recipe persisted with each design is the source of truth.
var gate = make(chan struct{}, 1)
var cache []entry

type entry struct {
	key  [32]byte
	body Body
}

func Build(ctx context.Context, features []domain.Feature) (Body, error) {
	if !domain.ValidFeatures(features) {
		return Body{}, Invalid("需要 1 至 16 个特征，首个为 add，尺寸在 0.1 到 2000 mm，圆角半径不超过最短边的一半。")
	}
	payload, err := json.Marshal(features)
	if err != nil {
		return Body{}, err
	}
	key := sha256.Sum256(payload)
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return Body{}, ctx.Err()
	}
	for _, item := range cache {
		if item.key == key {
			return item.body, nil
		}
	}
	body, err := render(ctx, payload)
	if err != nil {
		return Body{}, err
	}
	total := len(body.STEP) + len(body.STL)
	next := []entry{{key, body}}
	for _, item := range cache {
		total += len(item.body.STEP) + len(item.body.STL)
		if total > 32<<20 || len(next) >= 16 {
			break
		}
		next = append(next, item)
	}
	cache = next
	return body, nil
}

func render(parent context.Context, payload []byte) (Body, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "studio-cad-")
	if err != nil {
		return Body{}, err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", script)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "XDG_CACHE_HOME=" + dir, "TMPDIR=" + dir, "OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=1", "PATH=/usr/bin:/bin"}
	cmd.Stdin = bytes.NewReader(payload)
	data, err := cmd.Output()
	if parent.Err() != nil {
		return Body{}, parent.Err()
	}
	if err != nil {
		return Body{}, fmt.Errorf("%w: %v", ErrKernel, err)
	}
	var output struct {
		Size                  [3]float64
		Volume, Bottom, Floor float64
		Invalid               int
		Reason                string
	}
	if json.Unmarshal(data, &output) != nil {
		return Body{}, ErrKernel
	}
	if output.Invalid > 0 {
		reason := "结果必须是一个连通有效的实体，检查相交位置、圆角与壁厚"
		if output.Reason == "unchanged" {
			reason = "未改变体积，检查位置和深度，或删除重复操作"
		}
		return Body{}, Invalid(fmt.Sprintf("第 %d 个特征%s", output.Invalid, reason))
	}
	if math.Abs(output.Bottom) > 0.001 {
		return Body{}, Invalid("成品底面应在 Z=0")
	}
	body := Body{Size: output.Size, Volume: output.Volume, Floor: output.Floor}
	if body.STEP, err = os.ReadFile(filepath.Join(dir, "body.step")); err != nil || !bytes.HasPrefix(body.STEP, []byte("ISO-10303-21;")) {
		return Body{}, ErrKernel
	}
	if body.STL, err = os.ReadFile(filepath.Join(dir, "body.stl")); err != nil || len(body.STL) < 134 {
		return Body{}, ErrKernel
	}
	return body, nil
}
