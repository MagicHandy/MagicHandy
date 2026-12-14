package httpapi

import (
	"bytes"
	"errors"
	"net/http"
	"testing"
)

func TestReadRecording(t *testing.T) {
	data := []byte("a recording")
	for _, size := range []int64{-1, 0, int64(len(data))} {
		got, err := readRecording(bytes.NewReader(data), size)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("size %d: %v", size, err)
		}
	}
	for _, size := range []int64{3, 99} {
		if _, err := readRecording(bytes.NewReader(data), size); err == nil {
			t.Fatal("accepted incorrect length")
		}
	}
	var large *http.MaxBytesError
	if _, err := readRecording(bytes.NewReader(data), maxVoiceAudioBytes+1); !errors.As(err, &large) {
		t.Fatal("oversized Content-Length")
	}
}

func BenchmarkReadRecording(b *testing.B) {
	data := make([]byte, 44+30*32000)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		if _, err := readRecording(bytes.NewReader(data), int64(len(data))); err != nil {
			b.Fatal(err)
		}
	}
}
