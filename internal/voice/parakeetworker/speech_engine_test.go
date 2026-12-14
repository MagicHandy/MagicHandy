package parakeetworker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestManagedServerSpeechArgsWithVAD(t *testing.T) {
	srv := newManagedServer(managedServerConfig{
		engine:   ServerEngineSpeech,
		path:     "/bin/speech.exe",
		model:    "/models/cohere.gguf",
		vadModel: "/models/silero.gguf",
		device:   "gpu",
		port:     8990,
		threads:  12,
	})
	got := srv.buildArgs()
	want := []string{
		"serve",
		"/models/cohere.gguf",
		"/models/silero.gguf",
		"--host", "127.0.0.1",
		"--port", "8990",
		"--device", "gpu",
		"--threads", "12",
		"--vad.threshold", "0.25",
		"--vad.min-speech-duration-ms", "100",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("speech args mismatch:\n got: %v\nwant: %v", got, want)
	}
}

func TestManagedServerParakeetArgsUnchanged(t *testing.T) {
	srv := newManagedServer(managedServerConfig{
		path:    "/bin/parakeet-server.exe",
		model:   "/models/tdt.gguf",
		port:    8990,
		threads: 8,
	})
	got := srv.buildArgs()
	want := []string{"--model", "/models/tdt.gguf", "--host", "127.0.0.1", "--port", "8990", "--threads", "8"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parakeet args mismatch:\n got: %v\nwant: %v", got, want)
	}
}

func TestMultipartAudioWithLanguageAndChunking(t *testing.T) {
	body, contentType, length, err := multipartAudioWithFields(
		strings.NewReader("0123456789"),
		10,
		"wav",
		multipartFields{language: "en", chunkingStrategy: "auto"},
	)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(encoded)) != length {
		t.Fatalf("content-length %d != %d", length, len(encoded))
	}
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatal(err)
	}
	form, err := multipart.NewReader(bytes.NewReader(encoded), params["boundary"]).ReadForm(1024)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = form.RemoveAll() }()
	if got := form.Value["language"]; len(got) != 1 || got[0] != "en" {
		t.Fatalf("language = %v, want [en]", got)
	}
	if got := form.Value["chunking_strategy"]; len(got) != 1 || got[0] != "auto" {
		t.Fatalf("chunking_strategy = %v, want [auto]", got)
	}
	if _, hasModel := form.Value["model"]; hasModel {
		t.Fatalf("unexpected model field when empty")
	}
}

func TestValidateOptionsRejectsUnknownEngineOrDevice(t *testing.T) {
	if err := validateOptions(Options{
		ServerEngine: "bogus",
		ServerPath:   "/bin/speech",
		ServerModel:  "/models/a.gguf",
	}); err == nil {
		t.Fatal("expected error for unknown server engine")
	}
	if err := validateOptions(Options{
		ServerEngine: ServerEngineSpeech,
		ServerDevice: "tpu",
		ServerPath:   "/bin/speech",
		ServerModel:  "/models/a.gguf",
	}); err == nil {
		t.Fatal("expected error for unknown server device")
	}
}

func TestSpeechCallServerHandlesModelLimitAndInvalidRequest(t *testing.T) {
	var mode string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch mode {
		case "limit":
			w.Header().Set("X-Speech-Stop", "model_limit")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"text":"partial truncated output"}`))
		case "bad_lang":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"unsupported language ja"}}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"text":"Ease up."}`))
		}
	}))
	defer server.Close()

	s := &session{
		options: Options{
			BaseURL:    server.URL,
			HTTPClient: server.Client(),
			Language:   "en",
		},
		runner: &managedServer{engine: ServerEngineSpeech, vadModel: "/silero.gguf"},
	}

	mode = "limit"
	if _, err := s.callServer(context.Background(), strings.NewReader("wav"), 3, "wav"); !errors.Is(err, errASRModelLimit) {
		t.Fatalf("model_limit err = %v, want errASRModelLimit", err)
	}

	mode = "bad_lang"
	_, err := s.callServer(context.Background(), strings.NewReader("wav"), 3, "wav")
	var invalidErr *asrInvalidRequestError
	if !errors.As(err, &invalidErr) || !strings.Contains(invalidErr.Error(), "unsupported language ja") {
		t.Fatalf("bad_lang err = %v, want asrInvalidRequestError with message", err)
	}

	mode = "ok"
	text, err := s.callServer(context.Background(), strings.NewReader("wav"), 3, "wav")
	if err != nil || text != "Ease up." {
		t.Fatalf("ok result = (%q, %v), want (\"Ease up.\", nil)", text, err)
	}
}
