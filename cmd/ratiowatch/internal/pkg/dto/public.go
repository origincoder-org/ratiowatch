package dto

import (
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
)

// PublicSiteItem maps a publicpool.PublicSiteSummaryView to a public API DTO (转换公开观察站摘要为公开接口 DTO)
func PublicSiteItem(in publicpool.PublicSiteSummaryView) types.PublicSiteItem {
	return types.PublicSiteItem{
		Host:              in.Host,
		Protocol:          in.Protocol.String(),
		RatioPath:         in.RatioPath,
		Status:            in.Status.String(),
		VerifiedBadge:     in.VerifiedBadge.String(),
		OfficialUrl:       in.OfficialURL,
		ObservedDays:      in.ObservedDays,
		GroupCount:        in.GroupCount,
		MinRatioMicros:    in.MinRatioMicros,
		MedianRatioMicros: in.MedianRatioMicros,
		MaxRatioMicros:    in.MaxRatioMicros,
		Changes30d:        in.Changes30d,
		MaxHikeBps30d:     in.MaxHikeBps30d,
		RenameCount30d:    in.RenameCount30d,
		RemoveCount30d:    in.RemoveCount30d,
		Indexable:         in.Indexable,
		LastOkAt:          UnixPtr(in.LastOkAt),
		LastProbeAt:       UnixPtr(in.LastProbeAt),
	}
}

// PublicChangeEvents maps a slice of publicpool.PublicChangeEvent to non-nil DTOs (批量转换客观变更事件)
func PublicChangeEvents(in []publicpool.PublicChangeEvent) []types.PublicChangeEventItem {
	out := make([]types.PublicChangeEventItem, 0, len(in))
	for _, ev := range in {
		out = append(out, types.PublicChangeEventItem{
			Kind:         ev.Kind,
			BizDate:      ev.BizDate,
			GroupKey:     ev.GroupKey,
			GroupName:    ev.GroupName,
			BeforeName:   ev.BeforeName,
			AfterName:    ev.AfterName,
			BeforeMicros: ev.BeforeMicros,
			AfterMicros:  ev.AfterMicros,
			DeltaBps:     ev.DeltaBps,
		})
	}
	return out
}

// PublicDailyPoints maps 30-day transparency points to non-nil DTOs (批量转换日级透明度曲线节点)
func PublicDailyPoints(in []publicpool.PublicDailyPointView) []types.PublicDailyPoint {
	out := make([]types.PublicDailyPoint, 0, len(in))
	for _, pt := range in {
		out = append(out, types.PublicDailyPoint{
			BizDate:           pt.BizDate,
			GroupCount:        pt.GroupCount,
			MinRatioMicros:    pt.MinRatioMicros,
			MedianRatioMicros: pt.MedianRatioMicros,
			MaxRatioMicros:    pt.MaxRatioMicros,
			ChangeCount:       pt.ChangeCount,
			MaxHikeBps:        pt.MaxHikeBps,
			SampledAt:         UnixTime(pt.SampledAt),
			Events:            PublicChangeEvents(pt.Events),
		})
	}
	return out
}

// AdminPublicSiteItem maps a PublicSiteSummaryView to the admin API DTO using persisted numeric enums
// (转换为管理员后台公开观察站 DTO，保留持久化整型枚举)
func AdminPublicSiteItem(in publicpool.PublicSiteSummaryView) types.AdminPublicSiteItem {
	return types.AdminPublicSiteItem{
		Id:                in.ID,
		Host:              in.Host,
		Protocol:          in.Protocol.String(),
		RatioPath:         in.RatioPath,
		Status:            int16(in.Status),
		SourceKind:        int16(in.SourceKind),
		VerifiedBadge:     int16(in.VerifiedBadge),
		OfficialUrl:       in.OfficialURL,
		ObservedDays:      in.ObservedDays,
		Indexable:         in.Indexable,
		GroupCount:        in.GroupCount,
		MinRatioMicros:    in.MinRatioMicros,
		MedianRatioMicros: in.MedianRatioMicros,
		MaxRatioMicros:    in.MaxRatioMicros,
		Changes30d:        in.Changes30d,
		MaxHikeBps30d:     in.MaxHikeBps30d,
		RenameCount30d:    in.RenameCount30d,
		RemoveCount30d:    in.RemoveCount30d,
		FailStreak:        in.FailStreak,
		LastOkAt:          UnixPtr(in.LastOkAt),
		LastProbeAt:       UnixPtr(in.LastProbeAt),
		BlockedReason:     in.BlockedReason,
		BlockedBy:         in.BlockedBy,
		BlockedAt:         UnixPtr(in.BlockedAt),
		CreatedAt:         UnixTime(in.CreatedAt),
		UpdatedAt:         UnixTime(in.UpdatedAt),
	}
}

// AdminPublicAppealItem maps a PublicAppealView to the admin appeal DTO (转换申诉单为管理员 DTO)
func AdminPublicAppealItem(in publicpool.PublicAppealView) types.AdminPublicAppealItem {
	return types.AdminPublicAppealItem{
		Id:         in.ID,
		Host:       in.Host,
		AppealType: int16(in.AppealType),
		Reason:     in.Reason,
		Contact:    in.Contact,
		Status:     int16(in.Status),
		HandledBy:  in.HandledBy,
		HandleNote: in.HandleNote,
		HandledAt:  UnixPtr(in.HandledAt),
		CreatedAt:  UnixTime(in.CreatedAt),
		UpdatedAt:  UnixTime(in.UpdatedAt),
	}
}

// AdminPublicReportItem maps a PublicMonthlyReportView to the admin report DTO (转换月报为管理员 DTO)
func AdminPublicReportItem(in publicpool.PublicMonthlyReportView) types.AdminPublicReportItem {
	return types.AdminPublicReportItem{
		Id:                 in.ID,
		MonthKey:           in.MonthKey,
		Status:             int16(in.Status),
		ObservedSiteCount:  in.ObservedSiteCount,
		TotalSnapshotCount: in.TotalSnapshotCount,
		ZeroHikeSiteCount:  in.ZeroHikeSiteCount,
		HikeEventCount:     in.HikeEventCount,
		DropEventCount:     in.DropEventCount,
		RenameEventCount:   in.RenameEventCount,
		RemoveEventCount:   in.RemoveEventCount,
		MaxHikeBps:         in.MaxHikeBps,
		SummaryZh:          in.SummaryZh,
		SummaryEn:          in.SummaryEn,
		MetricsJson:        in.MetricsJSON,
		PublishedAt:        UnixPtr(in.PublishedAt),
		CreatedAt:          UnixTime(in.CreatedAt),
		UpdatedAt:          UnixTime(in.UpdatedAt),
	}
}

// AdminSettingGroup maps a sanitized models.AdminSettingGroupView to the admin settings DTO
// (转换系统设置脱敏分组视图为管理员 DTO；Secret 字段 Value 恒为空串)
func AdminSettingGroup(in models.AdminSettingGroupView) types.AdminSettingGroup {
	fields := make([]types.AdminSettingField, 0, len(in.Fields))
	for _, f := range in.Fields {
		val := f.Value
		if f.Secret {
			val = ""
		}
		fields = append(fields, types.AdminSettingField{
			Id:           f.ID,
			Key:          f.Key,
			Label:        f.Label,
			Hint:         f.Hint,
			Type:         f.Type.String(),
			Secret:       f.Secret,
			Required:     f.Required,
			Immutable:    f.Immutable,
			DefaultValue: f.DefaultValue,
			Value:        val,
			IsSet:        f.IsSet,
			MaskedValue:  f.SecretHint,
		})
	}
	return types.AdminSettingGroup{
		Name:       in.Name,
		Label:      in.Label,
		Configured: in.Configured,
		Fields:     fields,
	}
}
