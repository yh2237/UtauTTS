package main

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/yh2237/gograd/autograd"
	"github.com/yh2237/gograd/cuda"
	"github.com/yh2237/gograd/tensor"
)

func TestSpeechTimingPyTorchParity(t *testing.T) {
	requirePyTorch(t)
	dir := t.TempDir()
	cmd := exec.Command("python", "testdata/gen_model_fixture.py", "--output", dir)
	if reference := os.Getenv("GOGRAD_SPEECH_REFERENCE"); reference != "" {
		cmd.Args = append(cmd.Args, "--reference", reference)
	}
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("fixture: %v\n%s", e, out)
	}
	data, e := os.ReadFile(filepath.Join(dir, "fixture.json"))
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		IDs      []int                `json:"ids"`
		Cont     []float32            `json:"cont"`
		Target   []float32            `json:"target"`
		NanRows  []int                `json:"nan_rows"`
		Output   []float32            `json:"output"`
		Loss     float32              `json:"loss"`
		ClipNorm float32              `json:"clip_norm"`
		Grads    map[string][]float32 `json:"grads"`
		Post     map[string][]float32 `json:"post"`
	}
	if e = json.Unmarshal(data, &f); e != nil {
		t.Fatal(e)
	}
	for _, row := range f.NanRows {
		for j := 0; j < 80; j++ {
			f.Target[row*80+j] = float32(math.NaN())
		}
	}
	for _, device := range []tensor.Device{tensor.CPU, tensor.CUDA} {
		t.Run(string(device), func(t *testing.T) {
			if device == tensor.CUDA && !cuda.Available() {
				t.Skip("CUDA unavailable")
			}
			if device == tensor.CUDA {
				ctx, e := autograd.NewCUDAContext()
				if e != nil {
					t.Fatal(e)
				}
				defer ctx.Close()
			}
			m, e := newSpeechTiming(40, 4, device, rand.New(rand.NewSource(0)))
			if e != nil {
				t.Fatal(e)
			}
			if e = m.Module.LoadSafeTensors(filepath.Join(dir, "weights.safetensors")); e != nil {
				t.Fatal(e)
			}
			cont, e := autograd.New(f.Cont, []int{2, 7, 4}, device, false)
			if e != nil {
				t.Fatal(e)
			}
			target, e := autograd.New(f.Target, []int{2, 7, 80}, device, false)
			if e != nil {
				t.Fatal(e)
			}
			pred, _ := m.Forward(f.IDs, cont, 99)
			if device == tensor.CUDA && (pred.Buffer() == nil || pred.Data != nil) {
				t.Fatal("speech timing forward left CUDA device")
			}
			got, e := pred.ToHost()
			if e != nil {
				t.Fatal(e)
			}
			checkSpeechValues(t, "output", got, f.Output, 1e-5)
			outputErr := speechMaxDiff(got, f.Output)
			loss := autograd.MaskedLoss(pred, target, false)
			got, e = loss.ToHost()
			if e != nil {
				t.Fatal(e)
			}
			checkSpeechValues(t, "loss", got, []float32{f.Loss}, 1e-5)
			lossErr := speechMaxDiff(got, []float32{f.Loss})
			if e = loss.Backward(); e != nil {
				t.Fatal(e)
			}
			var gradErr float64
			for _, p := range m.Parameters() {
				g, e := p.Value.GradToHost()
				if e != nil {
					t.Fatal(e)
				}
				checkSpeechValues(t, p.Name+" gradient", g, f.Grads[p.Name], 1e-5)
				gradErr = math.Max(gradErr, speechMaxDiff(g, f.Grads[p.Name]))
			}
			params := m.Parameters()
			norm := autograd.ClipGradNorm(params, 1)
			if device == tensor.CUDA {
				norm = autograd.GradientNormToHost()
			}
			checkSpeechValues(t, "clip norm", []float32{norm}, []float32{f.ClipNorm}, 1e-4)
			const learningRate = .002
			opt := autograd.NewAdamW(params, learningRate, .0001)
			opt.Step()
			var stepErr float64
			for _, p := range params {
				v, e := p.Value.ToHost()
				if e != nil {
					t.Fatal(e)
				}
				// 勾配がほぼ0の要素では、AdamWの更新（学習率×m/√v）がCPUの演算の差で学習率の幅まで動く。
				checkSpeechValues(t, p.Name+" AdamW", v, f.Post[p.Name], learningRate/2)
				stepErr = math.Max(stepErr, speechMaxDiff(v, f.Post[p.Name]))
			}
			t.Logf("max abs: forward %.6g loss %.6g gradients %.6g AdamW %.6g", outputErr, lossErr, gradErr, stepErr)
			loss.ReleaseGraph()
			cont.Close()
			target.Close()
		})
	}
}

func checkSpeechValues(t *testing.T, label string, got, want []float32, tol float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s length %d != %d", label, len(got), len(want))
	}
	var maxAbs float64
	at := 0
	for i := range got {
		d := math.Abs(float64(got[i] - want[i]))
		if d > maxAbs {
			maxAbs, at = d, i
		}
	}
	if maxAbs > tol {
		t.Errorf("%s max abs %.6g at %d: got %.6g want %.6g", label, maxAbs, at, got[at], want[at])
	}
}

func speechMaxDiff(got, want []float32) float64 {
	var maxAbs float64
	for i := range got {
		maxAbs = math.Max(maxAbs, math.Abs(float64(got[i]-want[i])))
	}
	return maxAbs
}

var (
	pytorchOnce      sync.Once
	pytorchAvailable bool
)

func requirePyTorch(t *testing.T) {
	t.Helper()
	pytorchOnce.Do(func() {
		pytorchAvailable = exec.Command("python", "-c", "import numpy, torch").Run() == nil
	})
	if !pytorchAvailable && os.Getenv("GOGRAD_REQUIRE_PYTORCH") != "1" {
		t.Skip("python with numpy and torch is unavailable")
	}
}
