package repository

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestUsageLogInsertModesExpandOneAuthoritativeColumnList(t *testing.T) {
	log := &domain.UsageLog{
		UserID: 1, APIKeyID: 2, AccountID: 3, RequestID: "req-columns", Model: "gpt-5",
		CreatedAt: time.Now().UTC(),
	}
	prepared := prepareUsageLogInsert(log)
	key := usageLogBatchKey(log.RequestID, log.APIKeyID)
	batchQuery, _ := buildUsageLogBatchInsertQuery([]string{key}, map[string]usageLogInsertPrepared{key: prepared})
	bestEffortQuery, _ := buildUsageLogBestEffortInsertQuery([]usageLogInsertPrepared{prepared})

	for name, query := range map[string]string{"batch": batchQuery, "best_effort": bestEffortQuery} {
		t.Run(name, func(t *testing.T) {
			require.NotContains(t, query, usageLogInsertColumnsMarker)
			// CTE 输入、INSERT 目标列和 SELECT 投影必须同序且完整。
			columns := strings.Join(strings.Fields(usageLogInsertColumns), " ")
			require.Equal(t, 3, strings.Count(strings.Join(strings.Fields(query), " "), columns))
			require.Contains(t, query, "first_output_stages")
			require.GreaterOrEqual(t, strings.Count(query, "created_at"), 2)
		})
	}
}

func TestUsageLogInsertPlaceholderCountMatchesColumns(t *testing.T) {
	columnCount := strings.Count(usageLogInsertColumns, ",") + 1
	require.Equal(t, len(usageLogInsertArgTypes), columnCount)

	for _, tc := range []struct {
		name       string
		query      string
		wantReturn bool
	}{
		{name: "single_returning", query: buildUsageLogSingleRowInsertQuery(true), wantReturn: true},
		{name: "single_no_result", query: buildUsageLogSingleRowInsertQuery(false), wantReturn: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NotContains(t, tc.query, usageLogInsertColumnsMarker)
			if tc.wantReturn {
				require.Contains(t, tc.query, "RETURNING id, created_at")
			} else {
				require.NotContains(t, tc.query, "RETURNING id, created_at")
			}
			maxPlaceholder := 0
			for _, field := range strings.Fields(tc.query) {
				token := strings.Trim(field, "(),")
				if !strings.HasPrefix(token, "$") {
					continue
				}
				n, err := strconv.Atoi(strings.TrimPrefix(token, "$"))
				require.NoError(t, err)
				if n > maxPlaceholder {
					maxPlaceholder = n
				}
			}
			require.Equal(t, columnCount, maxPlaceholder)
		})
	}
}
