package parakeetworker

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mapledaemon/MagicHandy/internal/processtree"
)

// DefaultServerPort is the loopback port used by a managed parakeet-server
// when callers do not choose one explicitly.
const DefaultServerPort = 8990

const managedServerStderrBytes = 4096
const managedServerStopTimeout = 2 * time.Second

// ServerEngineParakeet runs mudler/parakeet.cpp's parakeet-server executable.
const ServerEngineParakeet = "parakeet"

// ServerEngineSpeech runs nyosegawa/speech.cpp's speech serve command.
const ServerEngineSpeech = "speech"

// DefaultSpeechVADThreshold and DefaultSpeechVADMinSpeechMS match the
// empirically validated Silero VAD settings that eliminate silence/motor
// hallucinations (0/16) without dropping quiet single-word commands.
const (
	DefaultSpeechVADThreshold   = 0.25
	DefaultSpeechVADMinSpeechMS = 100
)

// managedServer owns only the local ASR server process it starts. It never
// reaches into an existing server, which keeps external and managed modes
// distinct and prevents unload from stopping a user-managed service.
type managedServer struct {
	engine    string
	path      string
	model     string
	vadModel  string
	device    string
	port      int
	threads   int
	vadThresh float64
	vadMinMs  int

	mu      sync.Mutex
	command *exec.Cmd
	done    chan error
	stderr  *serverTail
	tree    *processtree.Handle
}

type managedServerConfig struct {
	engine    string
	path      string
	model     string
	vadModel  string
	device    string
	port      int
	threads   int
	vadThresh float64
	vadMinMs  int
}

func newManagedServer(cfg managedServerConfig) *managedServer {
	port := cfg.port
	if port == 0 {
		port = DefaultServerPort
	}
	engine := strings.ToLower(strings.TrimSpace(cfg.engine))
	if engine == "" {
		engine = ServerEngineParakeet
	}
	device := strings.ToLower(strings.TrimSpace(cfg.device))
	if device == "" {
		device = "auto"
	}
	vadThresh := cfg.vadThresh
	if vadThresh <= 0 {
		vadThresh = DefaultSpeechVADThreshold
	}
	vadMinMs := cfg.vadMinMs
	if vadMinMs <= 0 {
		vadMinMs = DefaultSpeechVADMinSpeechMS
	}
	return &managedServer{
		engine:    engine,
		path:      strings.TrimSpace(cfg.path),
		model:     strings.TrimSpace(cfg.model),
		vadModel:  strings.TrimSpace(cfg.vadModel),
		device:    device,
		port:      port,
		threads:   cfg.threads,
		vadThresh: vadThresh,
		vadMinMs:  vadMinMs,
		stderr:    newServerTail(managedServerStderrBytes),
	}
}

func (s *managedServer) BaseURL() string {
	return "http://127.0.0.1:" + strconv.Itoa(s.port)
}

// Start launches parakeet-server once. The worker then waits for its /health
// endpoint; command.Start succeeding alone does not mean model load succeeded.
func (s *managedServer) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runningLocked() {
		return nil
	}
	if info, err := os.Stat(s.path); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("managed ASR server is unavailable: %s", s.path)
	}
	if info, err := os.Stat(s.model); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("managed ASR GGUF model is unavailable: %s", s.model)
	}
	if s.vadModel != "" {
		if info, err := os.Stat(s.vadModel); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("managed ASR VAD model is unavailable: %s", s.vadModel)
		}
	}
	if s.port < 1 || s.port > 65535 {
		return fmt.Errorf("managed ASR port %d is invalid", s.port)
	}
	if err := loopbackPortAvailable(s.port); err != nil {
		return fmt.Errorf("managed ASR port %d is unavailable: %w", s.port, err)
	}
	// A new process gets a fresh diagnostic tail so a retry cannot report stale
	// output from an earlier failed launch.
	s.stderr = newServerTail(managedServerStderrBytes)

	args := s.buildArgs()
	// #nosec G204 -- runner and model paths are explicit local user settings.
	// Arguments are passed directly, never through a shell.
	command := exec.Command(s.path, args...)
	command.Dir = filepath.Dir(s.path)
	command.Stdout = s.stderr
	command.Stderr = s.stderr
	processtree.Configure(command)
	if err := command.Start(); err != nil {
		return fmt.Errorf("start managed ASR server: %w", err)
	}
	tree, err := processtree.Attach(command)
	if err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		return fmt.Errorf("contain managed ASR server process tree: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- errors.Join(command.Wait(), tree.Close())
	}()
	s.command = command
	s.done = done
	s.tree = tree
	return nil
}

// Stop terminates the child process this instance owns. parakeet-server has no
// authenticated shutdown endpoint, so a direct process stop is both local and
// bounded. A pre-existing external server is never represented here.
func (s *managedServer) Stop() error {
	s.mu.Lock()
	command := s.command
	done := s.done
	tree := s.tree
	s.command = nil
	s.done = nil
	s.tree = nil
	s.mu.Unlock()

	if command == nil {
		return nil
	}
	var stopErr error
	if err := tree.Close(); err != nil {
		stopErr = err
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(managedServerStopTimeout):
			stopErr = errors.Join(stopErr, fmt.Errorf("managed %s server did not exit after termination", s.engine))
		}
	}
	return stopErr
}

func (s *managedServer) buildArgs() []string {
	if s.engine == ServerEngineSpeech {
		args := []string{"serve", s.model}
		if s.vadModel != "" {
			args = append(args, s.vadModel)
		}
		args = append(args,
			"--host", "127.0.0.1",
			"--port", strconv.Itoa(s.port),
			"--device", s.device,
		)
		if s.threads > 0 {
			args = append(args, "--threads", strconv.Itoa(s.threads))
		}
		if s.vadModel != "" {
			args = append(args,
				"--vad.threshold", strconv.FormatFloat(s.vadThresh, 'f', -1, 64),
				"--vad.min-speech-duration-ms", strconv.Itoa(s.vadMinMs),
			)
		}
		return args
	}
	args := []string{
		"--model", s.model,
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(s.port),
	}
	if s.threads > 0 {
		args = append(args, "--threads", strconv.Itoa(s.threads))
	}
	return args
}

func (s *managedServer) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runningLocked()
}

func (s *managedServer) runningLocked() bool {
	if s.command == nil {
		return false
	}
	select {
	case err := <-s.done:
		s.command = nil
		s.done = nil
		s.tree = nil
		if err != nil {
			s.stderr.WriteString(err.Error())
		}
		return false
	default:
		return true
	}
}

func (s *managedServer) failureMessage(cause error) error {
	if stderr := s.stderr.String(); stderr != "" {
		return fmt.Errorf("%w: %s", cause, stderr)
	}
	return cause
}

func loopbackPortAvailable(port int) error {
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return listener.Close()
}

// serverTail is a bounded stderr/stdout buffer used only to make a managed-load
// error actionable. The runner command carries no credentials, and the buffer
// is never added to traces or ordinary diagnostics.
type serverTail struct {
	mu    sync.Mutex
	limit int
	data  []byte
}

func newServerTail(limit int) *serverTail {
	return &serverTail{limit: limit}
}

func (b *serverTail) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, data...)
	if len(b.data) > b.limit {
		b.data = b.data[len(b.data)-b.limit:]
	}
	return len(data), nil
}

func (b *serverTail) WriteString(value string) {
	_, _ = b.Write([]byte(value))
}

func (b *serverTail) String() string {
	if b == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.data))
}
