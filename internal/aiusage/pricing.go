package aiusage

import (
	"strings"

	"dev-dashboard/internal/types"
)

// ModelRate holds API-equivalent USD per 1M tokens and effort metadata for quota weighting.
type ModelRate struct {
	Family         string
	Effort         string
	EffortLabel    string
	Label          string
	IsLocal        bool
	InputRatePerM  float64
	CacheRatePerM  float64
	OutputRatePerM float64
	EffortFactor   float64 // relative output/reasoning token multiplier vs "medium" (1.0)
}

// ParseModel resolves a raw model identifier from Antigravity or Local AI stacks into family, effort, and rates.
func ParseModel(raw string) ModelRate {
	norm := strings.ToLower(strings.TrimSpace(raw))
	effort, effortLabel, effortFactor := detectEffort(norm)

	switch {
	case norm == "system-compaction":
		return ModelRate{
			Family:         "Context Compaction",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "Context Compaction",
			InputRatePerM:  0.75,
			CacheRatePerM:  0.075,
			OutputRatePerM: 3.75,
			EffortFactor:   1.0,
		}
	case norm == "antigravity-legacy":
		return ModelRate{
			Family:         "Antigravity Legacy",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "Antigravity Legacy",
			InputRatePerM:  1.50,
			CacheRatePerM:  0.075,
			OutputRatePerM: 7.50,
			EffortFactor:   1.0,
		}
	// Cloud Gemini 4 / 3.x / 2.5
	case strings.Contains(norm, "carbon"):
		return ModelRate{
			Family:         "Gemini 4 Carbon",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 4 Carbon", effortLabel),
			InputRatePerM:  4.00,
			CacheRatePerM:  0.20,
			OutputRatePerM: 20.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "neon"):
		return ModelRate{
			Family:         "Gemini 4 Neon",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 4 Neon", effortLabel),
			InputRatePerM:  3.00,
			CacheRatePerM:  0.15,
			OutputRatePerM: 15.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "hydrogen"):
		// Covers both gemini-4-hydrogen-* and gemini-4-hydrogen-tiered-high
		return ModelRate{
			Family:         "Gemini 4 Hydrogen",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 4 Hydrogen", effortLabel),
			InputRatePerM:  1.50,
			CacheRatePerM:  0.075,
			OutputRatePerM: 7.50,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "helium"):
		return ModelRate{
			Family:         "Gemini 4 Helium",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 4 Helium", effortLabel),
			InputRatePerM:  1.00,
			CacheRatePerM:  0.05,
			OutputRatePerM: 5.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "3.8-flash"):
		// Official 2026 intro pricing
		return ModelRate{
			Family:         "Gemini 3.8 Flash",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 3.8 Flash", effortLabel),
			InputRatePerM:  0.75,
			CacheRatePerM:  0.075,
			OutputRatePerM: 3.75,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "3.1-pro"):
		return ModelRate{
			Family:         "Gemini 3.1 Pro",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 3.1 Pro", effortLabel),
			InputRatePerM:  2.00,
			CacheRatePerM:  0.20,
			OutputRatePerM: 12.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "2.5-pro"):
		return ModelRate{
			Family:         "Gemini 2.5 Pro",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 2.5 Pro", effortLabel),
			InputRatePerM:  1.25,
			CacheRatePerM:  0.125,
			OutputRatePerM: 10.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "2.5-flash") || strings.Contains(norm, "flash-lite"):
		return ModelRate{
			Family:         "Gemini 2.5 Flash",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini 2.5 Flash", effortLabel),
			InputRatePerM:  0.30,
			CacheRatePerM:  0.03,
			OutputRatePerM: 2.50,
			EffortFactor:   effortFactor,
		}
	// Local AI Stack (C:\dev\local-ai-stack / OpenCode) — benchmarked against equivalent cloud API pricing
	case strings.Contains(norm, "qwen4-35b-vision") || norm == "vision":
		return ModelRate{
			Family:         "Qwen4 35B Vision (Local)",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "Qwen4 35B Vision (Local)",
			IsLocal:        true,
			InputRatePerM:  0.80,
			CacheRatePerM:  0.08,
			OutputRatePerM: 3.20,
			EffortFactor:   1.0,
		}
	case strings.Contains(norm, "qwen4-35b") || norm == "smart":
		return ModelRate{
			Family:         "Qwen4 35B (Local)",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "Qwen4 35B (Local)",
			IsLocal:        true,
			InputRatePerM:  0.80,
			CacheRatePerM:  0.08,
			OutputRatePerM: 3.20,
			EffortFactor:   1.0,
		}
	case strings.Contains(norm, "qwen3-coder-30b") || norm == "coder":
		return ModelRate{
			Family:         "Qwen3 Coder 30B (Local)",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "Qwen3 Coder 30B (Local)",
			IsLocal:        true,
			InputRatePerM:  0.60,
			CacheRatePerM:  0.06,
			OutputRatePerM: 2.40,
			EffortFactor:   1.0,
		}
	case strings.Contains(norm, "gemma4-26b") || strings.Contains(norm, "gemma-4-26b") || norm == "balanced":
		return ModelRate{
			Family:         "Gemma 4 26B (Local)",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "Gemma 4 26B (Local)",
			IsLocal:        true,
			InputRatePerM:  0.50,
			CacheRatePerM:  0.05,
			OutputRatePerM: 2.00,
			EffortFactor:   1.0,
		}
	case strings.Contains(norm, "deepseek-r1-8b") || norm == "reasoner":
		return ModelRate{
			Family:         "DeepSeek R1 8B (Local)",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "DeepSeek R1 8B (Local)",
			IsLocal:        true,
			InputRatePerM:  0.55,
			CacheRatePerM:  0.055,
			OutputRatePerM: 2.19,
			EffortFactor:   1.0,
		}
	case strings.Contains(norm, "qwen3.5-9b") || norm == "fast":
		return ModelRate{
			Family:         "Qwen 3.5 9B (Local)",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "Qwen 3.5 9B (Local)",
			IsLocal:        true,
			InputRatePerM:  0.30,
			CacheRatePerM:  0.03,
			OutputRatePerM: 1.20,
			EffortFactor:   1.0,
		}
	case strings.Contains(norm, "deepseek"):
		return ModelRate{
			Family:         "DeepSeek Flash (OpenCode)",
			Effort:         "default",
			EffortLabel:    "Default",
			Label:          "DeepSeek Flash (OpenCode)",
			IsLocal:        true,
			InputRatePerM:  0.55,
			CacheRatePerM:  0.055,
			OutputRatePerM: 2.19,
			EffortFactor:   1.0,
		}
	// Partner cloud models
	case strings.Contains(norm, "claude") && strings.Contains(norm, "opus"):
		return ModelRate{
			Family:         "Claude Opus",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Claude Opus", effortLabel),
			InputRatePerM:  5.00,
			CacheRatePerM:  0.50,
			OutputRatePerM: 25.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "claude") && strings.Contains(norm, "haiku"):
		return ModelRate{
			Family:         "Claude Haiku",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Claude Haiku", effortLabel),
			InputRatePerM:  1.00,
			CacheRatePerM:  0.10,
			OutputRatePerM: 5.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "claude"):
		return ModelRate{
			Family:         "Claude Sonnet",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Claude Sonnet", effortLabel),
			InputRatePerM:  3.00,
			CacheRatePerM:  0.30,
			OutputRatePerM: 15.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "gpt"):
		return ModelRate{
			Family:         "GPT",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("GPT", effortLabel),
			InputRatePerM:  2.50,
			CacheRatePerM:  0.25,
			OutputRatePerM: 10.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "flash"):
		return ModelRate{
			Family:         "Gemini Flash",
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel("Gemini Flash", effortLabel),
			InputRatePerM:  0.30,
			CacheRatePerM:  0.03,
			OutputRatePerM: 2.50,
			EffortFactor:   effortFactor,
		}
	default:
		label := strings.TrimSpace(raw)
		if label == "" {
			label = "Antigravity Legacy"
		}
		return ModelRate{
			Family:         label,
			Effort:         effort,
			EffortLabel:    effortLabelOrDefault(effortLabel),
			Label:          formatModelLabel(label, effortLabel),
			InputRatePerM:  1.50,
			CacheRatePerM:  0.075,
			OutputRatePerM: 7.50,
			EffortFactor:   effortFactor,
		}
	}
}

func detectEffort(norm string) (code, label string, factor float64) {
	switch {
	case strings.Contains(norm, "xhigh") || strings.Contains(norm, "extra"):
		return "xhigh", "XHigh", 2.1
	case strings.Contains(norm, "high"):
		return "high", "High", 1.45
	case strings.Contains(norm, "medium") || strings.Contains(norm, "med"):
		return "medium", "Medium", 1.0
	case strings.Contains(norm, "low"):
		return "low", "Low", 0.65
	default:
		return "default", "", 1.0
	}
}

func effortLabelOrDefault(label string) string {
	if label == "" {
		return "Default"
	}
	return label
}

func formatModelLabel(family, effortLabel string) string {
	if effortLabel == "" {
		return family
	}
	return family + " (" + effortLabel + ")"
}

// EstimateCostUSD calculates API-equivalent USD quota weight for a turn's token counts.
func EstimateCostUSD(model string, inputTokens, cacheReadTokens, outputTokens int64) float64 {
	r := ParseModel(model)
	return (float64(inputTokens)*r.InputRatePerM +
		float64(cacheReadTokens)*r.CacheRatePerM +
		float64(outputTokens)*r.OutputRatePerM) / 1_000_000.0
}

// CatalogModelOptions returns standard target model+effort options for the What-If Simulator.
func CatalogModelOptions() []types.AIModelOption {
	ids := []string{
		"gemini-3.8-flash-high",
		"gemini-4-helium-medium",
		"gemini-4-helium-high",
		"gemini-4-hydrogen-medium",
		"gemini-4-hydrogen-high",
		"gemini-4-neon-low",
		"gemini-4-neon-medium",
		"gemini-4-neon-high",
		"gemini-4-neon-xhigh",
		"gemini-4-carbon-medium",
		"gemini-4-carbon-high",
	}
	out := make([]types.AIModelOption, 0, len(ids))
	for _, id := range ids {
		r := ParseModel(id)
		out = append(out, types.AIModelOption{
			ID:             id,
			Label:          r.Label,
			Family:         r.Family,
			Effort:         r.Effort,
			InputRatePerM:  r.InputRatePerM,
			CacheRatePerM:  r.CacheRatePerM,
			OutputRatePerM: r.OutputRatePerM,
			EffortFactor:   r.EffortFactor,
		})
	}
	return out
}
