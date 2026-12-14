package monitor

import (
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/domain"
)

func TestNormalizeTodayRatiosPagination(t *testing.T) {
	tests := []struct {
		name     string
		page     int
		pageSize int
		wantPage int
		wantSize int
	}{
		{
			name:     "defaults for zero values",
			page:     0,
			pageSize: 0,
			wantPage: defaultTodayPage,
			wantSize: defaultTodayPageSize,
		},
		{
			name:     "clamps negative inputs to defaults",
			page:     -3,
			pageSize: -10,
			wantPage: defaultTodayPage,
			wantSize: defaultTodayPageSize,
		},
		{
			name:     "clamps pageSize above max",
			page:     2,
			pageSize: 250,
			wantPage: 2,
			wantSize: maxTodayPageSize,
		},
		{
			name:     "preserves valid page and size",
			page:     3,
			pageSize: 50,
			wantPage: 3,
			wantSize: 50,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotPage, gotSize := normalizeTodayRatiosPagination(tc.page, tc.pageSize)
			if gotPage != tc.wantPage || gotSize != tc.wantSize {
				t.Fatalf("normalizeTodayRatiosPagination(%d, %d) = (%d, %d), want (%d, %d)",
					tc.page, tc.pageSize, gotPage, gotSize, tc.wantPage, tc.wantSize)
			}
		})
	}
}

func TestFilterSortAndPaginateTodayRatios(t *testing.T) {
	baseTime := time.Date(2026, 12, 13, 0, 10, 0, 0, domain.CST)
	sample := []TodayRatioItem{
		{
			SiteID:            "s1",
			SiteHost:          "alpha.example.io",
			SiteRemark:        "主力中转站",
			Protocol:          domain.SiteProtocolSub2API,
			IsCustomPath:      false,
			GroupID:           "g1",
			GroupKey:          "claude-max",
			DisplayName:       "claude-max",
			PreviousName:      "claude-pro",
			GroupStatus:       domain.GroupStatusActive,
			TodayRatioMicros:  2_500_000,
			DeltaBps:          5000,
			Direction:         domain.DeltaDirectionUp,
			ThresholdExceeded: true,
			UpdatedAt:         baseTime.Add(3 * time.Minute),
		},
		{
			SiteID:           "s2",
			SiteHost:         "beta.example.ai",
			SiteRemark:       "Backup Beta",
			Protocol:         domain.SiteProtocolNewAPI,
			IsCustomPath:     false,
			GroupID:          "g2",
			GroupKey:         "svip-claude",
			DisplayName:      "svip-claude",
			GroupStatus:      domain.GroupStatusMissing,
			TodayRatioMicros: 0,
			Direction:        domain.DeltaDirectionFlat,
			UpdatedAt:        baseTime.Add(1 * time.Minute),
		},
		{
			SiteID:           "s3",
			SiteHost:         "gamma.example.dev",
			Protocol:         domain.SiteProtocolSub2API,
			IsCustomPath:     true,
			RatioPath:        "/api/v2/custom-plaza",
			GroupID:          "g3",
			GroupKey:         "gemini-pro",
			DisplayName:      "gemini-pro",
			GroupStatus:      domain.GroupStatusActive,
			TodayRatioMicros: 850_000,
			DeltaBps:         -1500,
			Direction:        domain.DeltaDirectionDown,
			UpdatedAt:        baseTime.Add(2 * time.Minute),
		},
		{
			SiteID:           "s4",
			SiteHost:         "delta.example.org",
			Protocol:         domain.SiteProtocolNewAPI,
			IsCustomPath:     false,
			GroupID:          "g4",
			GroupKey:         "openai-flat",
			DisplayName:      "openai-flat",
			GroupStatus:      domain.GroupStatusActive,
			TodayRatioMicros: 1_000_000,
			DeltaBps:         0,
			Direction:        domain.DeltaDirectionFlat,
			UpdatedAt:        baseTime,
		},
	}

	tests := []struct {
		name       string
		query      string
		filter     string
		sortBy     string
		sortDir    string
		page       int
		pageSize   int
		wantCounts TodayRatioCounts
		wantTotal  int64
		wantPage   int
		wantSize   int
		wantIDs    []string
	}{
		{
			name:     "empty query and changed filter with pagination",
			query:    "",
			filter:   FilterChanged,
			page:     1,
			pageSize: 2,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 3,
			wantPage:  1,
			wantSize:  2,
			wantIDs:   []string{"g2", "g1"},
		},
		{
			name:     "second page preserves full counts and total",
			query:    "",
			filter:   FilterChanged,
			page:     2,
			pageSize: 2,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 3,
			wantPage:  2,
			wantSize:  2,
			wantIDs:   []string{"g3"},
		},
		{
			name:     "out of range page returns non-nil empty slice",
			query:    "",
			filter:   FilterAll,
			page:     5,
			pageSize: 2,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 4,
			wantPage:  5,
			wantSize:  2,
			wantIDs:   []string{},
		},
		{
			name:     "case-insensitive host search",
			query:    "  ALPHA.EXAMPLE ",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  1,
				Up:       1,
				Down:     0,
				All:      1,
				Exceeded: 1,
				Missing:  0,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g1"},
		},
		{
			name:     "matches site remark Chinese and English case-insensitively",
			query:    "主力中转",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  1,
				Up:       1,
				Down:     0,
				All:      1,
				Exceeded: 1,
				Missing:  0,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g1"},
		},
		{
			name:     "matches site remark English",
			query:    "backup BETA",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  1,
				Up:       0,
				Down:     0,
				All:      1,
				Exceeded: 0,
				Missing:  1,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g2"},
		},
		{
			name:     "matches previous name",
			query:    "Claude-Pro",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  1,
				Up:       1,
				Down:     0,
				All:      1,
				Exceeded: 1,
				Missing:  0,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g1"},
		},
		{
			name:     "matches sub2api protocol name",
			query:    "sub2api",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  2,
				Up:       1,
				Down:     1,
				All:      2,
				Exceeded: 1,
				Missing:  0,
			},
			wantTotal: 2,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g1", "g3"},
		},
		{
			name:     "matches New API display protocol with space",
			query:    "New API",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  1,
				Up:       0,
				Down:     0,
				All:      2,
				Exceeded: 0,
				Missing:  1,
			},
			wantTotal: 2,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g2", "g4"},
		},
		{
			name:     "matches custom path by English keyword",
			query:    "CUSTOM",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  1,
				Up:       0,
				Down:     1,
				All:      1,
				Exceeded: 0,
				Missing:  0,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g3"},
		},
		{
			name:     "matches custom path by Chinese keyword",
			query:    "自定义",
			filter:   FilterAll,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  1,
				Up:       0,
				Down:     1,
				All:      1,
				Exceeded: 0,
				Missing:  0,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g3"},
		},
		{
			name:     "exceeded filter returns only threshold exceeded rows",
			query:    "",
			filter:   FilterExceeded,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g1"},
		},
		{
			name:     "missing filter returns only missing rows",
			query:    "",
			filter:   FilterMissing,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g2"},
		},
		{
			name:     "sort by today_ratio desc before pagination",
			query:    "",
			filter:   FilterAll,
			sortBy:   SortByTodayRatio,
			sortDir:  SortDirDesc,
			page:     1,
			pageSize: 2,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 4,
			wantPage:  1,
			wantSize:  2,
			wantIDs:   []string{"g1", "g4"},
		},
		{
			name:     "sort by today_ratio desc page 2 consistent order",
			query:    "",
			filter:   FilterAll,
			sortBy:   SortByTodayRatio,
			sortDir:  SortDirDesc,
			page:     2,
			pageSize: 2,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 4,
			wantPage:  2,
			wantSize:  2,
			wantIDs:   []string{"g3", "g2"},
		},
		{
			name:     "sort by delta_bps asc places negative drop first",
			query:    "",
			filter:   FilterAll,
			sortBy:   SortByDeltaBps,
			sortDir:  SortDirAsc,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 4,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g3", "g2", "g4", "g1"},
		},
		{
			name:     "sort by site asc alphabetical",
			query:    "",
			filter:   FilterAll,
			sortBy:   SortBySite,
			sortDir:  SortDirAsc,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 4,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g1", "g2", "g4", "g3"},
		},
		{
			name:     "sort by group desc alphabetical",
			query:    "",
			filter:   FilterAll,
			sortBy:   SortByGroup,
			sortDir:  SortDirDesc,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 4,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g2", "g4", "g3", "g1"},
		},
		{
			name:     "sort by updated_at asc oldest first",
			query:    "",
			filter:   FilterAll,
			sortBy:   SortByUpdatedAt,
			sortDir:  SortDirAsc,
			page:     1,
			pageSize: 20,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 4,
			wantPage:  1,
			wantSize:  20,
			wantIDs:   []string{"g4", "g2", "g3", "g1"},
		},
		{
			name:     "normalizes invalid page and oversized pageSize",
			query:    "",
			filter:   "",
			page:     0,
			pageSize: 999,
			wantCounts: TodayRatioCounts{
				Changed:  3,
				Up:       1,
				Down:     1,
				All:      4,
				Exceeded: 1,
				Missing:  1,
			},
			wantTotal: 3,
			wantPage:  1,
			wantSize:  100,
			wantIDs:   []string{"g2", "g1", "g3"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			counts, items, total, page, pageSize := filterSortAndPaginateTodayRatios(
				sample, tc.query, tc.filter, tc.sortBy, tc.sortDir, tc.page, tc.pageSize,
			)
			if counts != tc.wantCounts {
				t.Fatalf("counts = %+v, want %+v", counts, tc.wantCounts)
			}
			if total != tc.wantTotal || page != tc.wantPage || pageSize != tc.wantSize {
				t.Fatalf("meta = (total=%d, page=%d, size=%d), want (%d, %d, %d)",
					total, page, pageSize, tc.wantTotal, tc.wantPage, tc.wantSize)
			}
			if items == nil {
				t.Fatalf("items is nil, want non-nil slice")
			}
			if len(items) != len(tc.wantIDs) {
				t.Fatalf("len(items) = %d, want %d", len(items), len(tc.wantIDs))
			}
			for i, wantID := range tc.wantIDs {
				if items[i].GroupID != wantID {
					t.Fatalf("items[%d].GroupID = %q, want %q", i, items[i].GroupID, wantID)
				}
			}
		})
	}
}
