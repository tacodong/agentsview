package db

import (
	"cmp"
	"slices"
)

// SessionCacheUse is how much of a session's prompt input the provider
// served from its prompt cache. The token counts and rate cover only the
// rows whose provider reported cache use; see SummarizeCacheUse.
type SessionCacheUse struct {
	CacheUseTotals
	// Models splits the totals by model, most prompt tokens first, then
	// models without cache data by name.
	Models []SessionModelCacheUse `json:"models"`
}

// SessionModelCacheUse is one model's share of a SessionCacheUse.
type SessionModelCacheUse struct {
	Model string `json:"model"`
	CacheUseTotals
}

// CacheUseTotals sums prompt input by how the provider's cache served it.
type CacheUseTotals struct {
	// HitRate is CacheReadTokens as a share of all prompt input, from 0 to
	// 1. It is absent when no row reported cache use.
	HitRate             *float64 `json:"hit_rate,omitempty"`
	UncachedInputTokens int64    `json:"uncached_input_tokens"`
	CacheWriteTokens    int64    `json:"cache_write_tokens"`
	CacheReadTokens     int64    `json:"cache_read_tokens"`
	Rows                int      `json:"rows"`
	// RowsWithoutCacheData counts the rows the figures above leave out.
	RowsWithoutCacheData int `json:"rows_without_cache_data"`
}

// CacheHitRate returns the share of prompt input served from cache. The
// three counts must not overlap, which is how every parser stores them. ok
// is false when neither cache counter is above zero: providers that never
// report cache use record the same zeros as a prompt that missed.
func CacheHitRate[T int | int64](uncached, cacheWrite, cacheRead T) (rate float64, ok bool) {
	if cacheWrite <= 0 && cacheRead <= 0 {
		return 0, false
	}
	return float64(cacheRead) / float64(uncached+cacheWrite+cacheRead), true
}

// rowLacksCacheData reports whether a row's prompt counts cannot say how the
// cache was used. A finished reply always has output, so a row with neither
// output nor cache counters holds input counted before the provider reported
// usage, such as Clodex's local estimate.
func rowLacksCacheData(entry SessionUsageBreakdownEntry) bool {
	cached := entry.CacheCreationInputTokens + entry.CacheReadInputTokens
	return entry.InputTokens+cached == 0 || (entry.OutputTokens == 0 && cached == 0)
}

// SummarizeCacheUse sums cache use over breakdown rows and sets each row's
// CacheHitRate. A model whose rows never carry a cache counter has no cache
// data, so its rows are left out rather than counted as misses. It returns
// nil when there are no rows.
func SummarizeCacheUse(entries []SessionUsageBreakdownEntry) *SessionCacheUse {
	if len(entries) == 0 {
		return nil
	}
	reportsCache := make(map[string]bool)
	for _, entry := range entries {
		if entry.CacheCreationInputTokens > 0 || entry.CacheReadInputTokens > 0 {
			reportsCache[entry.Model] = true
		}
	}
	out := &SessionCacheUse{}
	byModel := make(map[string]*CacheUseTotals)
	for i := range entries {
		entry := &entries[i]
		model := byModel[entry.Model]
		if model == nil {
			model = &CacheUseTotals{}
			byModel[entry.Model] = model
		}
		counted := reportsCache[entry.Model] && !rowLacksCacheData(*entry)
		out.add(*entry, counted)
		model.add(*entry, counted)
		entry.CacheHitRate = nil
		if counted {
			// The model reports cache use, so zeros here are a real miss.
			rate, _ := CacheHitRate(entry.InputTokens,
				entry.CacheCreationInputTokens, entry.CacheReadInputTokens)
			entry.CacheHitRate = &rate
		}
	}
	out.setRate()
	out.Models = make([]SessionModelCacheUse, 0, len(byModel))
	for name, totals := range byModel {
		totals.setRate()
		out.Models = append(out.Models, SessionModelCacheUse{Model: name, CacheUseTotals: *totals})
	}
	slices.SortFunc(out.Models, func(a, b SessionModelCacheUse) int {
		return cmp.Or(cmp.Compare(b.promptTokens(), a.promptTokens()), cmp.Compare(a.Model, b.Model))
	})
	return out
}

func (t *CacheUseTotals) add(entry SessionUsageBreakdownEntry, counted bool) {
	t.Rows++
	if !counted {
		t.RowsWithoutCacheData++
		return
	}
	t.UncachedInputTokens += int64(entry.InputTokens)
	t.CacheWriteTokens += int64(entry.CacheCreationInputTokens)
	t.CacheReadTokens += int64(entry.CacheReadInputTokens)
}

func (t *CacheUseTotals) setRate() {
	if rate, ok := CacheHitRate(t.UncachedInputTokens, t.CacheWriteTokens, t.CacheReadTokens); ok {
		t.HitRate = &rate
	}
}

func (t CacheUseTotals) promptTokens() int64 {
	return t.UncachedInputTokens + t.CacheWriteTokens + t.CacheReadTokens
}
