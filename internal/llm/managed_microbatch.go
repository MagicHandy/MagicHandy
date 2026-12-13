package llm

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	gemma12BProfile = "gemma-4-12b-heretic-q4km"
	smallMicrobatch = 512 // Pinned runner default.
	largeMicrobatch = 1024
	// Measured 512 -> 1024 growth plus room for other GPU clients between
	// the probe and allocation. The catalog already includes the default KV.
	microbatchHeadroomMiB = 1280
)

// UsesGemma12BProfile recognizes the digest suffix assigned by managedModelID.
// Import names can change. The runner also checks the full stored digest
// before applying any vocabulary-specific sampling options.
func UsesGemma12BProfile(modelID string) bool {
	model, ok := FindCatalogModel(gemma12BProfile)
	return ok && strings.HasSuffix(modelID, "-"+model.SHA256[:12])
}

func managedMicrobatch(modelMiB, freeMiB int) int {
	if modelMiB > 0 && freeMiB >= modelMiB+microbatchHeadroomMiB {
		return largeMicrobatch
	}
	return smallMicrobatch
}

func freeNVIDIAMemoryMiB(ctx context.Context) int {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=memory.free", "--format=csv,noheader,nounits") // #nosec G204 -- fixed diagnostic command.
	configureManagedLlamaProcess(command)
	output, err := command.Output()
	if err != nil {
		return 0
	}
	return parseFreeVRAM(string(output))
}

func parseFreeVRAM(output string) int {
	// Multiple devices can have different placement and visibility in the
	// runner. Neither the sum nor the largest card is a safe estimate.
	free, err := strconv.Atoi(strings.TrimSpace(output))
	if err != nil || free < 0 {
		return 0
	}
	return free
}

// Only retry a failed cold start, never a generation. The process must have
// exited and been reaped. Unload clears the batch even after an early exit.
func (p *ManagedLlamaCPPProvider) retrySmallBatch(ctx context.Context, client *LlamaCPPProvider) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.stopping || ctx.Err() != nil {
		return false, nil
	}
	if p.client != client {
		// A concurrent loader already started a replacement.
		return p.runningLocked(), nil
	}
	if p.process != nil || p.microbatch != largeMicrobatch || !p.loadReport.memoryFailure() {
		return false, nil
	}
	p.microbatch = 0
	if err := p.startLocked(smallMicrobatch); err != nil {
		return false, err
	}
	return true, nil
}
