package db

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cacheRow is one breakdown row: uncached, cache write, cache read, output.
func cacheRow(model string, uncached, write, read, output int) SessionUsageBreakdownEntry {
	return SessionUsageBreakdownEntry{
		Model: model, InputTokens: uncached, OutputTokens: output,
		CacheCreationInputTokens: write, CacheReadInputTokens: read,
	}
}

func TestSummarizeCacheUse(t *testing.T) {
	t.Run("cache writes count as input that missed", func(t *testing.T) {
		use := SummarizeCacheUse([]SessionUsageBreakdownEntry{
			cacheRow("claude", 100, 300, 600, 10),
		})
		require.NotNil(t, use.HitRate)
		assert.InDelta(t, 0.6, *use.HitRate, 1e-9)
	})

	t.Run("a placeholder count never dilutes the rate", func(t *testing.T) {
		// Clodex writes its own input estimate with no output when the
		// upstream sends no usage; the finished replies report the split.
		rows := []SessionUsageBreakdownEntry{
			cacheRow("sol", 78_000, 0, 0, 0),
			cacheRow("sol", 100, 0, 0, 20),
			cacheRow("sol", 100, 0, 800, 20),
		}
		use := SummarizeCacheUse(rows)
		require.NotNil(t, use.HitRate)
		assert.InDelta(t, 0.8, *use.HitRate, 1e-9)
		assert.Equal(t, int64(200), use.UncachedInputTokens)
		assert.Equal(t, 3, use.Rows)
		assert.Equal(t, 1, use.RowsWithoutCacheData)

		assert.Nil(t, rows[0].CacheHitRate, "placeholder row")
		require.NotNil(t, rows[1].CacheHitRate, "a finished reply that missed the cache")
		assert.Zero(t, *rows[1].CacheHitRate)
		require.NotNil(t, rows[2].CacheHitRate)
		assert.InDelta(t, 800.0/900.0, *rows[2].CacheHitRate, 1e-9)
	})

	t.Run("a model without cache data is left out of the total", func(t *testing.T) {
		rows := []SessionUsageBreakdownEntry{
			cacheRow("no-cache-data", 5_000, 0, 0, 50),
			cacheRow("claude", 100, 0, 900, 10),
		}
		use := SummarizeCacheUse(rows)
		require.NotNil(t, use.HitRate)
		assert.InDelta(t, 0.9, *use.HitRate, 1e-9)
		require.Len(t, use.Models, 2)
		assert.Equal(t, "claude", use.Models[0].Model)
		assert.Equal(t, "no-cache-data", use.Models[1].Model)
		assert.Nil(t, use.Models[1].HitRate)
		assert.Equal(t, 1, use.Models[1].RowsWithoutCacheData)
		assert.Nil(t, rows[0].CacheHitRate)
	})

	t.Run("a cold cache that was written is a real zero", func(t *testing.T) {
		use := SummarizeCacheUse([]SessionUsageBreakdownEntry{
			cacheRow("claude", 10, 990, 0, 5),
		})
		require.NotNil(t, use.HitRate)
		assert.Zero(t, *use.HitRate)
	})

	t.Run("no rows", func(t *testing.T) {
		assert.Nil(t, SummarizeCacheUse(nil))
	})
}
