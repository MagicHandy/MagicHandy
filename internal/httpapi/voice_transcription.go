package httpapi

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/mapledaemon/MagicHandy/internal/config"
	"github.com/mapledaemon/MagicHandy/internal/voice"
)

func (s *Server) handleVoiceTranscription(w http.ResponseWriter, r *http.Request) {
	if !s.requireController(w, r) {
		return
	}
	stopSequence, err := s.requestStopSequence(r)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}

	audio, format, err := readTranscriptionUpload(w, r)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, errors.New("recorded audio exceeds 32 MiB"))
		} else {
			writeError(w, http.StatusBadRequest, err)
		}
		return
	}
	if len(audio) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("recorded audio is required"))
		return
	}
	switch format {
	case "webm", "ogg", "wav":
		// Supported by MediaRecorder or the silent worker test.
	default:
		writeError(w, http.StatusBadRequest, errors.New("recorded audio format must be webm, ogg, or wav"))
		return
	}
	settings, _ := s.store.Snapshot()
	if settings.Voice.ASRProvider == config.VoiceASRProviderLocal && len(audio) > 24<<20 {
		writeError(w, http.StatusRequestEntityTooLarge, errors.New("recorded audio exceeds the 24 MiB local speech recognition limit"))
		return
	}
	if settings.Voice.ASRProvider == config.VoiceASRProviderParakeet || settings.Voice.ASRProvider == config.VoiceASRProviderLocal {
		if format != "wav" || !hasCanonicalASRWAV(audio) {
			writeError(w, http.StatusBadRequest, errors.New("local speech recognition requires a WAV recording (16 kHz mono); refresh the MagicHandy page and record again"))
			return
		}
	}
	if r.Context().Err() != nil || s.stopSequence.Load() != stopSequence {
		writeError(w, http.StatusConflict, errors.New("recorded audio was invalidated by Emergency Stop"))
		return
	}
	pending, err := s.voice.SubmitTranscription(audio, format, s.voiceDataDir)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": s.clientRuntimeError(r, err)})
		return
	}
	if r.Context().Err() != nil || s.stopSequence.Load() != stopSequence {
		s.voice.Worker(voice.RoleASR).Cancel(pending)
		writeError(w, http.StatusConflict, errors.New("recorded audio was invalidated by Emergency Stop"))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"request": s.clientVoiceRequest(r, pending.Snapshot())})
}

// Raw WAV is the normal path. Retain the bounded JSON contract for older
// clients and custom workers. Both formats use the same admission checks.
func readTranscriptionUpload(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	contentType, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	if format, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(contentType)), "audio/"); ok {
		body := http.MaxBytesReader(w, r.Body, maxVoiceAudioBytes)
		defer func() { _ = body.Close() }()
		audio, err := readRecording(body, r.ContentLength)
		if err != nil {
			return nil, "", fmt.Errorf("read recorded audio: %w", err)
		}
		return audio, format, nil
	}
	var body struct {
		AudioB64    string `json:"audio_b64"`
		AudioFormat string `json:"audio_format"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceRequestBytes)
	if err := decodeVoiceTranscriptionJSON(r, &body); err != nil {
		return nil, "", err
	}
	if len(body.AudioB64) > maxVoiceAudioBase64Bytes {
		return nil, "", &http.MaxBytesError{Limit: maxVoiceAudioBytes}
	}
	audio, err := base64.StdEncoding.DecodeString(body.AudioB64)
	if err != nil {
		return nil, "", errors.New("recorded audio is not valid base64")
	}
	if len(audio) > maxVoiceAudioBytes {
		return nil, "", &http.MaxBytesError{Limit: maxVoiceAudioBytes}
	}
	return audio, strings.ToLower(strings.TrimSpace(body.AudioFormat)), nil
}

// Browser WAV uploads carry a known length (30 seconds fits in 1 MiB).
// Reserve once for that common case. Keep MaxBytesReader authoritative
// for streamed and large custom uploads, regardless of the declared size.
func readRecording(body io.Reader, size int64) ([]byte, error) {
	if size > maxVoiceAudioBytes {
		return nil, &http.MaxBytesError{Limit: maxVoiceAudioBytes}
	}
	if size <= 0 || size > 1<<20 {
		return io.ReadAll(body)
	}
	data := make([]byte, size+1)
	n, err := io.ReadFull(body, data)
	if int64(n) == size && errors.Is(err, io.ErrUnexpectedEOF) {
		return data[:n], nil
	}
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	return nil, errors.New("recording length does not match Content-Length")
}

func hasCanonicalASRWAV(audio []byte) bool {
	decodedSize := len(audio)
	if decodedSize <= 44 || (decodedSize-44)%2 != 0 || uint64(decodedSize) > uint64(^uint32(0)) {
		return false
	}
	return string(audio[0:4]) == "RIFF" &&
		binary.LittleEndian.Uint32(audio[4:8]) == uint32(decodedSize-8) &&
		string(audio[8:12]) == "WAVE" && string(audio[12:16]) == "fmt " &&
		binary.LittleEndian.Uint32(audio[16:20]) == 16 &&
		binary.LittleEndian.Uint16(audio[20:22]) == 1 &&
		binary.LittleEndian.Uint16(audio[22:24]) == 1 &&
		binary.LittleEndian.Uint32(audio[24:28]) == 16000 &&
		binary.LittleEndian.Uint32(audio[28:32]) == 32000 &&
		binary.LittleEndian.Uint16(audio[32:34]) == 2 &&
		binary.LittleEndian.Uint16(audio[34:36]) == 16 &&
		string(audio[36:40]) == "data" &&
		binary.LittleEndian.Uint32(audio[40:44]) == uint32(decodedSize-44)
}

func decodeVoiceTranscriptionJSON(r *http.Request, target any) error {
	defer func() { _ = r.Body.Close() }()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode JSON request: %w", err)
	}
	var extra struct{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("decode JSON request: multiple JSON values are not allowed")
	}
	return nil
}
