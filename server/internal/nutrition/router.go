package nutrition

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"time"
)

// Provider is the per-source capability the router consumes.
type Provider interface {
	Source() Source
	Search(ctx context.Context, logger *slog.Logger, query string, hint Hint, max int) ([]NormalizedFood, error)
	LookupBarcode(ctx context.Context, logger *slog.Logger, barcode string) (*NormalizedFood, error)
}

// RouterConfig holds the three provider clients and timeout knobs.
type RouterConfig struct {
	USDA, FS, OFF      Provider
	PerProviderTimeout time.Duration
	OverallBudget      time.Duration
}

// Router executes the routing tables in spec §3.
type Router struct {
	cfg RouterConfig
}

// NewRouter returns a new Router. Defaults: per-provider 1.5s, overall 3.5s.
func NewRouter(cfg RouterConfig) *Router {
	if cfg.PerProviderTimeout == 0 {
		cfg.PerProviderTimeout = 1500 * time.Millisecond
	}
	if cfg.OverallBudget == 0 {
		cfg.OverallBudget = 3500 * time.Millisecond
	}
	return &Router{cfg: cfg}
}

// providersFor returns the ordered provider chain for searchByName based on hint.
// Routing table from spec §3:
//
//	hint=generic or none → USDA, FS, OFF
//	hint=branded        → FS, OFF, USDA
//	hint=restaurant     → FS, USDA (skip OFF)
func (r *Router) providersFor(hint Hint) []Provider {
	switch hint {
	case HintBranded:
		return []Provider{r.cfg.FS, r.cfg.OFF, r.cfg.USDA}
	case HintRestaurant:
		return []Provider{r.cfg.FS, r.cfg.USDA} // skip OFF per spec
	default:
		return []Provider{r.cfg.USDA, r.cfg.FS, r.cfg.OFF}
	}
}

// SearchByName runs the routing chain for hint.
//
// Early-exit logic: if a provider returns enough high-confidence results (≥ max),
// the router stops and returns immediately. Otherwise, it accumulates the best
// set of results seen so far, continues to the next provider to fill gaps, and
// deduplicates by normalized name (case-insensitive, trimmed) before returning.
//
// Per-provider errors are logged and silently skipped; the router never surfaces them.
func (r *Router) SearchByName(ctx context.Context, logger *slog.Logger, query string, hint Hint, max int) (SearchResponse, error) {
	if max <= 0 {
		max = 3
	}
	ctx, cancel := context.WithTimeout(ctx, r.cfg.OverallBudget)
	defer cancel()

	chain := r.providersFor(hint)

	// accumulated holds the best combined set across all providers tried so far.
	accumulated := []NormalizedFood{}
	// seenNames tracks normalized names already in accumulated for dedup.
	seenNames := map[string]struct{}{}
	mix := map[Source]int{}
	degraded := false

	for _, p := range chain {
		if p == nil {
			continue
		}
		if ctx.Err() != nil {
			degraded = true
			break
		}

		results, err := r.callSearch(ctx, logger, p, query, hint, max)
		if err != nil {
			logger.Warn("nutrition: provider error in search; falling through", "provider", p.Source(), "query", query, "error", err)
			continue
		}

		results = rankByQuery(query, results)

		// Merge new results into accumulated (dedup by normalized name).
		added := 0
		for _, f := range results {
			key := normalizeName(f.Name)
			if _, exists := seenNames[key]; exists {
				continue
			}
			seenNames[key] = struct{}{}
			accumulated = append(accumulated, f)
			added++
		}
		if added > 0 {
			mix[p.Source()] += added
		}

		// After merging, sort accumulated by descending score so the best results
		// surface first when we trim or early-exit.
		sort.SliceStable(accumulated, func(i, j int) bool {
			return scoreFor(accumulated[i]) > scoreFor(accumulated[j])
		})

		// Early-exit: if the top `max` results are all high-confidence, stop.
		top := trim(accumulated, max)
		if allHigh(top) {
			return SearchResponse{
				Foods:       top,
				ProviderMix: mix,
				Degraded:    false,
			}, nil
		}

		// If context expired mid-loop (budget exhausted), mark degraded and stop.
		if ctx.Err() != nil {
			degraded = true
			break
		}
	}

	result := trim(accumulated, max)
	if !degraded {
		degraded = len(result) == 0 || !allHigh(result)
	}
	return SearchResponse{
		Foods:       result,
		ProviderMix: mix,
		Degraded:    degraded,
	}, nil
}

// LookupByBarcode walks OFF → FS → USDA, returning the first high-confidence hit.
// Per-provider errors are logged and silently skipped.
func (r *Router) LookupByBarcode(ctx context.Context, logger *slog.Logger, barcode string) (BarcodeResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, r.cfg.OverallBudget)
	defer cancel()

	tried := []Source{}
	var best *NormalizedFood
	for _, p := range []Provider{r.cfg.OFF, r.cfg.FS, r.cfg.USDA} {
		if p == nil {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		tried = append(tried, p.Source())
		result, err := r.callBarcode(ctx, logger, p, barcode)
		if err != nil {
			logger.Warn("nutrition: provider error in barcode; falling through", "provider", p.Source(), "barcode", barcode, "error", err)
			continue
		}
		if result == nil {
			continue
		}
		if result.Confidence == ConfidenceHigh {
			return BarcodeResponse{Food: result, ProvidersTried: tried, Degraded: false}, nil
		}
		if best == nil || scoreFor(*result) > scoreFor(*best) {
			best = result
		}
	}
	// If we reached this point a high-confidence hit was not found; either best
	// is nil or it's medium/low confidence.
	return BarcodeResponse{
		Food:           best,
		ProvidersTried: tried,
		Degraded:       true,
	}, nil
}

func (r *Router) callSearch(ctx context.Context, logger *slog.Logger, p Provider, query string, hint Hint, max int) ([]NormalizedFood, error) {
	cctx, cancel := context.WithTimeout(ctx, r.cfg.PerProviderTimeout)
	defer cancel()
	return p.Search(cctx, logger, query, hint, max)
}

func (r *Router) callBarcode(ctx context.Context, logger *slog.Logger, p Provider, barcode string) (*NormalizedFood, error) {
	cctx, cancel := context.WithTimeout(ctx, r.cfg.PerProviderTimeout)
	defer cancel()
	return p.LookupBarcode(cctx, logger, barcode)
}

// normalizeName returns a canonical form of a food name for dedup purposes:
// lower-cased and trimmed.
func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// rankByQuery re-weights each result's MatchScore by averaging it with a
// crude query-similarity signal (1.0 for substring match, 0.5 for token
// overlap, 0.0 otherwise). Results with high macro completeness but no
// name overlap are deprioritized so a relevant name match can outrank a
// generic "complete" entry.
func rankByQuery(query string, results []NormalizedFood) []NormalizedFood {
	out := make([]NormalizedFood, len(results))
	copy(out, results)
	q := strings.ToLower(query)
	for i := range out {
		nameSim := 0.0
		name := strings.ToLower(out[i].Name)
		if strings.Contains(name, q) {
			nameSim = 1.0
		} else if anyTokenOverlap(name, q) {
			nameSim = 0.5
		}
		out[i].MatchScore = (out[i].MatchScore + nameSim) / 2
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].MatchScore > out[j].MatchScore
	})
	return out
}

func anyTokenOverlap(a, b string) bool {
	at := strings.Fields(a)
	bt := strings.Fields(b)
	set := map[string]struct{}{}
	for _, tok := range at {
		set[tok] = struct{}{}
	}
	for _, tok := range bt {
		if _, ok := set[tok]; ok {
			return true
		}
	}
	return false
}

// scoreFor computes a scalar score for a food result.
// high=2+match_score, medium=1+match_score, low=match_score.
func scoreFor(f NormalizedFood) float64 {
	switch f.Confidence {
	case ConfidenceHigh:
		return 2 + f.MatchScore
	case ConfidenceMedium:
		return 1 + f.MatchScore
	default:
		return f.MatchScore
	}
}

// allHigh reports whether all results in rs are high-confidence (and rs is non-empty).
func allHigh(rs []NormalizedFood) bool {
	for _, r := range rs {
		if r.Confidence != ConfidenceHigh {
			return false
		}
	}
	return len(rs) > 0
}

// trim returns at most max elements from rs.
func trim(rs []NormalizedFood, max int) []NormalizedFood {
	if len(rs) > max {
		return rs[:max]
	}
	return rs
}
