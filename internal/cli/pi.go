package cli

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/shurastik/agterm-kit/assets"
	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/fsx"
	"github.com/shurastik/agterm-kit/internal/harness"
)

// piDirName is the pi configuration directory inside an apply run.
const piDirName = "pi"

// piMaxKeptTail caps the recent tail, in tokens, a pi applier with a
// max_context keeps verbatim after a compaction.
const piMaxKeptTail = 8192

type piModel struct {
	ID            string `json:"id"`
	Reasoning     bool   `json:"reasoning"`
	ContextWindow int64  `json:"contextWindow,omitempty"`
	MaxTokens     int64  `json:"maxTokens"`
}

type piCompat struct {
	MaxTokensField string `json:"maxTokensField"`
}

type piProvider struct {
	BaseURL string    `json:"baseUrl"`
	API     string    `json:"api"`
	APIKey  string    `json:"apiKey"`
	Models  []piModel `json:"models"`
	Compat  piCompat  `json:"compat"`
}

type piCompaction struct {
	Enabled          bool  `json:"enabled"`
	ReserveTokens    int64 `json:"reserveTokens,omitempty"`
	KeepRecentTokens int64 `json:"keepRecentTokens,omitempty"`
}

type piSettings struct {
	DefaultProvider string       `json:"defaultProvider"`
	DefaultModel    string       `json:"defaultModel"`
	Compaction      piCompaction `json:"compaction"`
	Packages        []string     `json:"packages"`
}

// piConfig writes the configuration directory dir of the pi applier run in
// runDir, the only one pi reads: the Ollama provider with the run's endpoint
// and model, the settings and agk's extension (status and compaction reports). With a max_context N the model's window is N,
// pi's compaction reserve is N/4, so pi compacts at 3N/4 (its own defaults do
// not scale with a small window), and the kept recent tail is the smaller of
// N/4 and piMaxKeptTail, so a compaction leaves room before the next trigger.
// The model's maxTokens is the generation cap (see piGenerationCap) and the
// provider's compat maps it to the wire field Ollama reads.
func piConfig(dir, runDir, exe string, w config.Worker) error {
	endpoint := w.Endpoint
	if endpoint == "" {
		endpoint = config.DefaultOllamaEndpoint
	}
	models := map[string]any{"providers": map[string]piProvider{config.Ollama: {
		BaseURL: endpoint + "/v1",
		API:     "openai-completions",
		APIKey:  "ollama", // Ollama ignores it; pi needs one to offer the model
		Models:  []piModel{{ID: w.Model, Reasoning: true, ContextWindow: w.MaxContext, MaxTokens: piGenerationCap(w.MaxContext)}},
		Compat:  piCompat{MaxTokensField: "max_tokens"},
	}}}
	quarter := w.MaxContext / 4
	settings := piSettings{
		DefaultProvider: config.Ollama,
		DefaultModel:    w.Model,
		Compaction:      piCompaction{Enabled: true, ReserveTokens: quarter, KeepRecentTokens: min(quarter, piMaxKeptTail)},
		Packages:        []string{},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, v := range map[string]any{"models.json": models, "settings.json": settings} {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		if err := fsx.ReplaceFile(filepath.Join(dir, name), append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	return fsx.ReplaceFile(filepath.Join(dir, harness.PiStatusFile), []byte(assets.PiStatusExtension(exe, runDir, w.GenerationTimeout)), 0o644)
}

// piGenerationCap is the generation cap for the whole session: a quarter of
// the context window, or 32768 with no max_context, rounded down.
func piGenerationCap(maxContext int64) int64 {
	if maxContext <= 0 {
		return 32768
	}
	return maxContext / 4
}
