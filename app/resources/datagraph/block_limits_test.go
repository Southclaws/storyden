package datagraph

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBlock_LargeDocumentsMatchInBoundedTime(t *testing.T) {
	sentence := func(i, runes int) string {
		s := strings.Repeat(fmt.Sprintf("%04d words ", i), runes/11+1)
		return s[:runes]
	}
	distinct := func(blocks, runes int) string {
		var sb strings.Builder
		for i := range blocks {
			sb.WriteString("<p>" + sentence(i, runes) + "</p>")
		}
		return sb.String()
	}

	cases := map[string]string{
		"identical_short_blocks":      strings.Repeat("<p>a</p>", 5000),
		"identical_blocks_under_cap":  strings.Repeat("<p>a</p>", 499),
		"distinct_levenshtein_blocks": distinct(499, 158),
		"distinct_trigram_blocks":     distinct(499, 2000),
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			old, err := NewRichText(body)
			require.NoError(t, err)
			prev, err := NewRichTextWithNewBlocks(old)
			require.NoError(t, err)

			start := time.Now()
			next, err := NewRichTextWithChangedBlocks(prev.Content, old)
			require.NoError(t, err)
			elapsed := time.Since(start)
			t.Log(elapsed)

			require.Less(t, elapsed, 10*time.Second)
			require.Equal(t, prev.Content.HTML(), next.Content.HTML())
		})
	}
}
