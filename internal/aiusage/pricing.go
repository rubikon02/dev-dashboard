package aiusage

import (
	"strings"

	"dev-dashboard/internal/types"
)

// ModelRate holds API-equivalent USD per 1M tokens and effort metadata for quota weighting.
type ModelRate struct {
	Family         string
	Effort         string
	Label          string
	InputRatePerM  float64
	CacheRatePerM  float64
	OutputRatePerM float64
	EffortFactor   float64 // relative output/reasoning token multiplier vs "medium" (1.0)
}

// ParseModel resolves a raw model identifier from Antigravity or Gemini CLI into family, effort, and rates.
func ParseModel(raw string) ModelRate {
	norm := strings.ToLower(strings.TrimSpace(raw))
	effort, effortLabel, effortFactor := detectEffort(norm)

	switch {
	case strings.Contains(norm, "carbon"):
		return ModelRate{
			Family:         "Gemini 4 Carbon",
			Effort:         effort,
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
			Label:          formatModelLabel("Gemini 4 Neon", effortLabel),
			InputRatePerM:  3.00,
			CacheRatePerM:  0.15,
			OutputRatePerM: 15.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "hydrogen"):
		return ModelRate{
			Family:         "Gemini 4 Hydrogen",
			Effort:         effort,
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
			Label:          formatModelLabel("Gemini 4 Helium", effortLabel),
			InputRatePerM:  1.00,
			CacheRatePerM:  0.05,
			OutputRatePerM: 5.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "3.8-flash") || strings.Contains(norm, "flash"):
		fam := "Gemini Flash"
		if strings.Contains(norm, "3.8") {
			fam = "Gemini 3.8 Flash"
		} else if strings.Contains(norm, "2.5") {
			fam = "Gemini 2.5 Flash"
		}
		return ModelRate{
			Family:         fam,
			Effort:         effort,
			Label:          formatModelLabel(fam, effortLabel),
			InputRatePerM:  0.50,
			CacheRatePerM:  0.025,
			OutputRatePerM: 3.00,
			EffortFactor:   effortFactor,
		}
	case strings.Contains(norm, "2.5-pro") || strings.Contains(norm, "pro"):
		fam := "Gemini 2.5 Pro"
		if !strings.Contains(norm, "2.5") && raw != "" {
			fam = raw
		}
		return ModelRate{
			Family:         fam,
			Effort:         effort,
			Label:          formatModelLabel(fam, effortLabel),
			InputRatePerM:  1.25,
			CacheRatePerM:  0.125,
			OutputRatePerM: 10.00,
			EffortFactor:   effortFactor,
		}
	default:
		label := raw
		if label == "" {
			label = "Unknown Model"
		}
		return ModelRate{
			Family:         label,
			Effort:         effort,
			Label:          label,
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
		"gemini-3.8-flash-medium",
		"gemini-3.8-flash-high",
		"gemini-4-hydrogen-low",
		"gemini-4-hydrogen-medium",
		"gemini-4-hydrogen-high",
		"gemini-4-neon-low",
		"gemini-4-neon-medium",
		"gemini-4-neon-high",
		"gemini-4-neon-xhigh",
		"gemini-4-carbon-medium",
		"gemini-4-carbon-high",
		"gemini-2.5-pro",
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
