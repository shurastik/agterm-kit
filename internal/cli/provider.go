package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/shurastik/agterm-kit/internal/config"
)

// providerTimeout bounds the provider check: a server that does not answer
// quickly is as good as down.
const providerTimeout = 5 * time.Second

// ollamaModels lists the models the Ollama server at endpoint has pulled
// (GET /api/tags).
func ollamaModels(ctx context.Context, endpoint string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, providerTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(endpoint, "/")+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /api/tags: %s", resp.Status)
	}
	var tags struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return nil, fmt.Errorf("GET /api/tags: %v", err)
	}
	var out []string
	for _, m := range tags.Models {
		for _, n := range []string{m.Name, m.Model} {
			if n != "" && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return out, nil
}

// withTag names model the way the server lists it: a model without a tag is
// its :latest.
func withTag(model string) string {
	if strings.LastIndex(model, ":") > strings.LastIndex(model, "/") {
		return model
	}
	return model + ":latest"
}

// checkProvider verifies, before anything is created, that the provider server
// of a role's worker answers and has its model. A worker with no provider is
// not checked.
func (e *Env) checkProvider(ctx context.Context, role string, w config.Worker) error {
	if w.Provider == "" {
		return nil
	}
	models, err := e.ProviderModels(ctx, w.Endpoint)
	if err != nil {
		return fmt.Errorf("%s: provider %s does not answer at %s: %v (start it, or point OLLAMA_HOST at a running server)", role, w.Provider, w.Endpoint, err)
	}
	if !slices.Contains(models, withTag(w.Model)) {
		return fmt.Errorf("%s: model %q is not on %s at %s; run: ollama pull %s", role, w.Model, w.Provider, w.Endpoint, w.Model)
	}
	return nil
}
