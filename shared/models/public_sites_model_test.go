package models

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestPublicModelsColumnMapping(t *testing.T) {
	cases := []struct {
		name      string
		model     any
		wantField map[string]string
	}{
		{
			name:  "public_sites 30d columns use explicit underscored names",
			model: &PublicSites{},
			wantField: map[string]string{
				"Id":                "id",
				"SiteKey":           "site_key",
				"Host":              "host",
				"Protocol":          "protocol",
				"RatioPath":         "ratio_path",
				"Status":            "status",
				"SourceKind":        "source_kind",
				"VerifiedBadge":     "verified_badge",
				"OfficialUrl":       "official_url",
				"ObservedDays":      "observed_days",
				"GroupCount":        "group_count",
				"MinRatioMicros":    "min_ratio_micros",
				"MedianRatioMicros": "median_ratio_micros",
				"MaxRatioMicros":    "max_ratio_micros",
				"Changes30d":        "changes_30d",
				"MaxHikeBps30d":     "max_hike_bps_30d",
				"RenameCount30d":    "rename_count_30d",
				"RemoveCount30d":    "remove_count_30d",
				"LatestGroupsJson":  "latest_groups_json",
				"FailStreak":        "fail_streak",
				"LastOkAt":          "last_ok_at",
				"LastProbeAt":       "last_probe_at",
				"BlockedReason":     "blocked_reason",
				"BlockedBy":         "blocked_by",
				"BlockedAt":         "blocked_at",
			},
		},
		{
			name:  "public_snapshots columns match migration SQL",
			model: &PublicSnapshots{},
			wantField: map[string]string{
				"ShortId":        "short_id",
				"PublicSiteId":   "public_site_id",
				"MinRatioMicros": "min_ratio_micros",
				"MaxRatioMicros": "max_ratio_micros",
				"GroupsJson":     "groups_json",
				"GroupsHash":     "groups_hash",
				"CreatorIpHash":  "creator_ip_hash",
				"ProbedAt":       "probed_at",
			},
		},
		{
			name:  "public_daily_ratios columns match migration SQL",
			model: &PublicDailyRatios{},
			wantField: map[string]string{
				"PublicSiteId":      "public_site_id",
				"BizDate":           "biz_date",
				"DayKey":            "day_key",
				"MinRatioMicros":    "min_ratio_micros",
				"MedianRatioMicros": "median_ratio_micros",
				"MaxRatioMicros":    "max_ratio_micros",
				"GroupsJson":        "groups_json",
				"EventsJson":        "events_json",
				"ChangeCount":       "change_count",
				"MaxHikeBps":        "max_hike_bps",
				"SampledAt":         "sampled_at",
			},
		},
		{
			name:  "public_monthly_reports columns match migration SQL",
			model: &PublicMonthlyReports{},
			wantField: map[string]string{
				"MonthKey":           "month_key",
				"ObservedSiteCount":  "observed_site_count",
				"TotalSnapshotCount": "total_snapshot_count",
				"ZeroHikeSiteCount":  "zero_hike_site_count",
				"HikeEventCount":     "hike_event_count",
				"DropEventCount":     "drop_event_count",
				"RenameEventCount":   "rename_event_count",
				"RemoveEventCount":   "remove_event_count",
				"MaxHikeBps":         "max_hike_bps",
				"MetricsJson":        "metrics_json",
			},
		},
		{
			name:  "public_appeals columns match migration SQL",
			model: &PublicAppeals{},
			wantField: map[string]string{
				"AppealType": "appeal_type",
				"HandledBy":  "handled_by",
				"HandleNote": "handle_note",
				"HandledAt":  "handled_at",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := schema.Parse(tc.model, &sync.Map{}, schema.NamingStrategy{})
			if err != nil {
				t.Fatalf("schema.Parse failed: %v", err)
			}
			for fieldName, wantCol := range tc.wantField {
				f := parsed.LookUpField(fieldName)
				if f == nil {
					t.Fatalf("field %q not found on %T", fieldName, tc.model)
				}
				if f.DBName != wantCol {
					t.Fatalf("%T.%s DBName = %q, want %q", tc.model, fieldName, f.DBName, wantCol)
				}
			}
		})
	}
}
