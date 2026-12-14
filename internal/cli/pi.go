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

type piModel struct {
	ID            string `json:"id"`
	Reasoning     bool   `json:"reasoning"`
	ContextWindow int64  `json:"contextWindow,omitempty"`
}

type piProvider struct {
	BaseURL string    `json:"baseUrl"`
	API     string    `json:"api"`
	APIKey  string    `json:"apiKey"`
	Models  []piModel `json:"models"`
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

// piConfig writes the configuration directory of a pi applier run, the only one
// pi reads: the Ollama provider with the run's endpoint and model, the settings
// and agk's status extension. With a max_context N the model's window is N and
// pi's compaction reserve and kept tail are N/4 each, so pi compacts at 3N/4:
// its own defaults do not scale with a small window.
func piConfig(dir, exe string, w config.Worker) error {
	endpoint := w.Endpoint
	if endpoint == "" {
		endpoint = config.DefaultOllamaEndpoint
	}
	models := map[string]any{"providers": map[string]piProvider{config.Ollama: {
		BaseURL: endpoint + "/v1",
		API:     "openai-completions",
		APIKey:  "ollama", // Ollama ignores it; pi needs one to offer the model
		Models:  []piModel{{ID: w.Model, Reasoning: true, ContextWindow: w.MaxContext}},
	}}}
	quarter := w.MaxContext / 4
	settings := piSettings{
		DefaultProvider: config.Ollama,
		DefaultModel:    w.Model,
		Compaction:      piCompaction{Enabled: true, ReserveTokens: quarter, KeepRecentTokens: quarter},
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
	return fsx.ReplaceFile(filepath.Join(dir, harness.PiStatusFile), []byte(assets.PiStatusExtension(exe)), 0o644)
}
