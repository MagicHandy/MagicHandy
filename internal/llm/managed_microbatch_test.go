package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManagedMicrobatchHeadroom(t *testing.T) {
	for _, tt := range []struct {
		model int
		free  string
		want  int
	}{
		{8400, " 9680\r\n", 1024},
		{8400, "9679", 512},
		{8400, "8100", 512},
		{0, "16384", 512},
		{8400, "16384\n2048", 512},
		{8400, "[N/A]", 512},
		{8400, "", 512},
		{8400, "-1", 512},
	} {
		if got := managedMicrobatch(tt.model, parseFreeVRAM(tt.free)); got != tt.want {
			t.Errorf("model=%d free=%q got %d want %d", tt.model, tt.free, got, tt.want)
		}
	}
}

func batchTestOptions(t *testing.T) ManagedLlamaCPPOptions {
	t.Helper()
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "model.gguf")
	if err := os.WriteFile(modelPath, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAGICHANDY_TEST_LLAMA_RUNNER", "1")
	t.Setenv("MAGICHANDY_TEST_LLAMA_RUNNER_COUNT", filepath.Join(dir, "count"))
	t.Setenv("MAGICHANDY_TEST_LLAMA_RUNNER_ARGS", filepath.Join(dir, "args"))
	model, _ := FindCatalogModel("gemma-4-12b-heretic-q4km")
	return ManagedLlamaCPPOptions{
		HTTPProviderOptions: HTTPProviderOptions{BaseURL: "http://127.0.0.1:18095", Model: "managed-test"},
		RunnerPath:          os.Args[0], ModelPath: modelPath, Backend: "cuda", ModelSHA256: model.SHA256, ContextSize: 32768,
	}
}

func TestManagedMicrobatchScope(t *testing.T) {
	opts := batchTestOptions(t)
	for _, tt := range []struct {
		backend, digest string
		window          int
		probe           bool
	}{
		{"cuda", opts.ModelSHA256, 32768, true},
		{"cuda", "", 32768, false},
		{"cpu", opts.ModelSHA256, 32768, false},
		{"cuda", opts.ModelSHA256, 65536, false},
	} {
		o := opts
		o.Backend, o.ModelSHA256, o.ContextSize = tt.backend, tt.digest, tt.window
		p, err := NewManagedLlamaCPPProvider(o)
		if err != nil {
			t.Fatal(err)
		}
		if (p.freeVRAM != nil) != tt.probe {
			t.Errorf("wrong GPU probe eligibility for %+v", tt)
		}
	}
}

func TestManagedMicrobatchAllocationRetry(t *testing.T) {
	for _, tt := range []struct {
		name      string
		free      int
		message   string
		starts    int
		lastBatch string
	}{
		{"memory failure", 14000, "CUDA error: out of memory", 2, "512"},
		{"constrained", 9000, "failed to allocate CUDA0 buffer", 1, "512"},
		{"unrelated error", 14000, "invalid GGUF header", 1, "1024"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := batchTestOptions(t)
			p, err := NewManagedLlamaCPPProvider(opts)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = p.Close() })
			p.freeVRAM = func(context.Context) int { return tt.free }
			t.Setenv("MAGICHANDY_TEST_LLAMA_RUNNER_EXIT", tt.message)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			status := p.Load(ctx)
			if status.Available || status.Loaded || !strings.Contains(status.Message, tt.message) {
				t.Fatalf("unexpected startup result: %+v", status)
			}
			if got := waitForStartCount(t, filepath.Join(filepath.Dir(opts.ModelPath), "count")); got != tt.starts {
				t.Fatalf("%d starts, want %d", got, tt.starts)
			}
			b, err := os.ReadFile(filepath.Join(filepath.Dir(opts.ModelPath), "args")) // #nosec G304 -- test-owned fixture.
			if err != nil || !strings.Contains(string(b), "--ubatch-size\n"+tt.lastBatch+"\n") {
				t.Fatalf("args %q, %v", b, err)
			}
			if strings.Contains(string(b), "--spec-type\nngram-simple") != (tt.lastBatch == "1024") ||
				strings.Count(string(b), "--ubatch-size") != 1 {
				t.Fatal("unexpected draft flags or duplicate microbatch")
			}
		})
	}
}

func TestManagedMicrobatchNoStartAfterUnloadOrCancellation(t *testing.T) {
	p, err := NewManagedLlamaCPPProvider(batchTestOptions(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.freeVRAM = func(ctx context.Context) int {
		p.Unload(ctx)
		return 16000
	}
	if err := p.ensureStarted(ctx); err == nil {
		t.Fatal("load survived unload during probe")
	}
	p.freeVRAM = func(context.Context) int {
		cancel()
		return 16000
	}
	if err := p.ensureStarted(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("load returned %v", err)
	}
	p.microbatch = largeMicrobatch
	_, _ = p.loadReport.Write([]byte("CUDA error: out of mem"))
	_, _ = p.loadReport.Write([]byte("ory\n"))
	if !p.loadReport.memoryFailure() {
		t.Fatal("split allocation error not recognized")
	}
	p.Unload(t.Context())
	if restarted, err := p.retrySmallBatch(t.Context(), p.client); err != nil || restarted {
		t.Fatalf("retried after unload: %v, %v", restarted, err)
	}
	if p.ProcessID() != 0 {
		t.Fatal("unexpected process after cancellation")
	}
}

func TestManagedCompactJSON(t *testing.T) {
	const schema = `{"type":"object","properties":{"reply":{"type":"string"}},"required":["reply"]}`
	received := make(chan openAIChatRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q openAIChatRequest
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		received <- q
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"{}\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()
	for _, tt := range []struct {
		managed, allow, schema bool
		reason                 string
		budget                 int
		want                   bool
	}{
		{true, true, true, "off", 0, true},
		{false, true, true, "off", 0, false},
		{true, false, true, "off", 0, false},
		{true, true, false, "off", 0, false},
		{true, true, true, "auto", 0, false},
		{true, true, true, "off", 128, false},
	} {
		p, err := NewLlamaCPPProvider(HTTPProviderOptions{BaseURL: server.URL, Model: "local"})
		if err != nil {
			t.Fatal(err)
		}
		p.compactGemma = tt.managed
		req := ChatRequest{Messages: []Message{{Role: "user", Content: "Keep spaces and line breaks.\nSecond line."}}, CompactJSON: tt.allow, ReasoningMode: tt.reason, ReasoningBudgetTokens: tt.budget}
		if tt.schema {
			req.JSONSchema = json.RawMessage(schema)
		}
		if _, err = p.StreamChat(t.Context(), req, nil); err != nil {
			t.Fatal(err)
		}
		body := <-received
		if tt.want && (len(body.LogitBias) != 1 || body.LogitBias["107"] != -100) || !tt.want && body.LogitBias != nil {
			t.Errorf("options %+v: bias %+v", tt, body.LogitBias)
		}
		if body.Messages[0] != req.Messages[0] || tt.schema && string(body.ResponseFormat.JSONSchema.Schema) != schema {
			t.Error("compact generation rewrote the prompt or schema")
		}
	}
}

func TestManagedGemmaProfileUsesModelDigest(t *testing.T) {
	model, _ := FindCatalogModel(gemma12BProfile)
	if !UsesGemma12BProfile(managedModelID("renamed import", model.SHA256)) || UsesGemma12BProfile(model.DisplayName) || UsesGemma12BProfile(managedModelID(model.DisplayName, strings.Repeat("f", 64))) {
		t.Fatal("profile must follow the managed model digest")
	}
}
