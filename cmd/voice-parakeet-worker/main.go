// Command voice-parakeet-worker is the ASR worker (ADR 0007) speaking the
// ADR 0003 protocol on stdio. Its managed mode owns a parakeet.cpp server;
// external mode accepts any compatible transcription server. Pure Go, no
// Python, no CGo; the model runtime lives in the server process.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/mapledaemon/MagicHandy/internal/voice"
	"github.com/mapledaemon/MagicHandy/internal/voice/parakeetworker"
)

func main() {
	baseURL := flag.String("base-url", "", "externally managed OpenAI-compatible ASR server URL")
	model := flag.String("model", "", "server-side model name (empty uses the server's loaded model)")
	serverEngine := flag.String("server-engine", parakeetworker.ServerEngineParakeet, "managed server dialect: parakeet or speech")
	serverPath := flag.String("server-path", "", "managed ASR server executable (parakeet-server or speech)")
	serverModel := flag.String("server-model", "", "local GGUF model file for a managed ASR server")
	serverVADModel := flag.String("server-vad-model", "", "optional local Silero VAD GGUF for speech.cpp server-side speech gating")
	serverDevice := flag.String("server-device", "auto", "managed speech.cpp compute device: auto, gpu, or cpu")
	serverPort := flag.Int("server-port", parakeetworker.DefaultServerPort, "loopback port for a managed ASR server")
	language := flag.String("language", "", "optional ISO language code hint (empty or auto lets the model decide)")
	threads, _ := strconv.Atoi(os.Getenv("MAGICHANDY_PARAKEET_THREADS"))
	serverThreads := flag.Int("server-threads", threads, "managed CPU thread count (0 uses runner defaults)")
	flag.Parse()

	mode := "external OpenAI-compatible ASR server"
	if *serverPath != "" || *serverModel != "" {
		mode = "managed " + *serverEngine + " server"
	}
	fmt.Fprintf(os.Stderr, "voice-parakeet-worker: started (protocol v%d, %s)\n", voice.ProtocolVersion, mode)
	if *baseURL == "" && *serverPath == "" && *serverModel == "" {
		fmt.Fprintln(os.Stderr, "voice-parakeet-worker: no ASR server is configured; load will explain the required flags")
	}

	err := parakeetworker.Run(os.Stdin, os.Stdout, parakeetworker.Options{
		BaseURL:        *baseURL,
		Model:          *model,
		ServerEngine:   *serverEngine,
		ServerPath:     *serverPath,
		ServerModel:    *serverModel,
		ServerVADModel: *serverVADModel,
		ServerDevice:   *serverDevice,
		ServerPort:     *serverPort,
		ServerThreads:  *serverThreads,
		Language:       *language,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "voice-parakeet-worker: %v\n", err)
		os.Exit(1)
	}
}
