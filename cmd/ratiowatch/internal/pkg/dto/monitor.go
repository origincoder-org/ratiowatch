// Package dto maps RatioWatch service views and HTTP request types cleanly across the logic boundary.
// (集中维护 RatioWatch 业务视图与 HTTP 请求/响应 DTO 的互转，避免多个 logic 重复拼装。)
package dto

import (
	"time"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/types"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/service/identity"
	"github.com/origincoder-org/ratiowatch/shared/service/monitor"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
)

// UserProfile maps an identity.UserProfile to types.UserProfile (转换用户领域视图为 API DTO)
func UserProfile(in identity.UserProfile) types.UserProfile {
	return types.UserProfile{
		Id:         in.ID,
		Email:      in.Email,
		Nickname:   in.Nickname,
		NotifyLang: string(domain.NormalizeResponseLanguage(string(in.NotifyLang))),
		Role:       in.Role.String(),
		Status:     in.Status.String(),
		CreatedAt:  UnixTime(in.CreatedAt),
	}
}

// Sessions maps identity.SessionView slice to a non-nil types.SessionItem slice
// (批量转换活跃会话视图为非 nil API DTO，绝不包含令牌哈希)
func Sessions(in []identity.SessionView) []types.SessionItem {
	out := make([]types.SessionItem, 0, len(in))
	for _, s := range in {
		out = append(out, types.SessionItem{
			Id:         s.ID,
			Ip:         s.IP,
			UserAgent:  s.UserAgent,
			CreatedAt:  UnixTime(s.CreatedAt),
			LastSeenAt: UnixPtr(s.LastSeenAt),
			ExpiresAt:  UnixTime(s.ExpiresAt),
			IsCurrent:  s.IsCurrent,
		})
	}
	return out
}

// AuthResult maps an identity.AuthResult to types.AuthResp (转换认证结果为注册/登录响应 DTO)
func AuthResult(in identity.AuthResult) *types.AuthResp {
	return &types.AuthResp{
		Token:           in.Token,
		ExpiresAt:       UnixTime(in.ExpiresAt),
		User:            UserProfile(in.User),
		ProxyConfigured: in.ProxyConfigured,
	}
}

// UnixPtr converts an optional timestamp into Unix seconds, returning 0 when nil or zero
// (将可选时间戳转为 Unix 秒，为空或零值时返回 0)
func UnixPtr(t *time.Time) int64 {
	if t == nil || t.IsZero() {
		return 0
	}
	return t.Unix()
}

// UnixTime converts a timestamp into Unix seconds, returning 0 when zero (将时间戳转为 Unix 秒，零值返回 0)
func UnixTime(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// PreviewGroups maps probe groups to non-nil PreviewGroupItem DTOs (转换上游分组列表为非 nil DTO)
func PreviewGroups(in []probe.Group) []types.PreviewGroupItem {
	out := make([]types.PreviewGroupItem, 0, len(in))
	for _, g := range in {
		var upID int64
		if g.UpstreamGroupID != nil {
			upID = *g.UpstreamGroupID
		}
		out = append(out, types.PreviewGroupItem{
			GroupKey:        g.GroupKey,
			UpstreamGroupId: upID,
			Name:            g.Name,
			RatioMicros:     g.RatioMicros,
		})
	}
	return out
}

// FollowedSite maps a monitor.FollowedSiteView to types.FollowedSiteItem (转换关注站点视图为 API DTO)
func FollowedSite(in monitor.FollowedSiteView) types.FollowedSiteItem {
	groups := make([]types.FollowedGroupBrief, 0, len(in.FollowedGroups))
	for _, fg := range in.FollowedGroups {
		var upID int64
		if fg.UpstreamGroupID != nil {
			upID = *fg.UpstreamGroupID
		}
		groups = append(groups, types.FollowedGroupBrief{
			Id:                   fg.ID,
			GroupKey:             fg.GroupKey,
			UpstreamGroupId:      upID,
			DisplayName:          fg.DisplayName,
			PreviousName:         fg.PreviousName,
			Status:               fg.Status.String(),
			TodayRatioMicros:     fg.TodayRatioMicros,
			BaselineRatioMicros:  fg.BaselineRatioMicros,
			DeltaBps:             fg.DeltaBps,
			Direction:            fg.Direction,
			HasYesterdayBaseline: fg.HasYesterdayBaseline,
			AlertThresholdMicros: fg.AlertThresholdMicros,
			ThresholdExceeded:    fg.ThresholdExceeded,
		})
	}

	channelIDs := in.ChannelIDs
	if channelIDs == nil {
		channelIDs = []string{}
	}

	return types.FollowedSiteItem{
		Id:                 in.ID,
		Host:               in.Host,
		Protocol:           in.Protocol.String(),
		RatioPath:          in.RatioPath,
		IsCustomPath:       in.IsCustomPath,
		ProxyMode:          in.ProxyMode.String(),
		Status:             in.Status.String(),
		FailStreak:         in.FailStreak,
		LastOkAt:           UnixPtr(in.LastOkAt),
		LastProbeAt:        UnixPtr(in.LastProbeAt),
		LastError:          in.LastError,
		ChannelIds:         channelIDs,
		FollowedGroups:     groups,
		LatestGroups:       PreviewGroups(in.LatestGroups),
		RepDeltaBps:        in.RepDeltaBps,
		RepDirection:       in.RepDirection,
		MissingCount:       in.MissingCount,
		Remark:             in.Remark,
		Muted:              in.Muted,
		NotifyOnlyIncrease: in.NotifyOnlyIncrease,
		MinDeltaBps:        in.MinDeltaBps,
		AggregateAlerts:    in.AggregateAlerts,
	}
}

// FollowedSites maps a slice of monitor.FollowedSiteView to a non-nil DTO slice (批量转换关注站点列表)
func FollowedSites(in []monitor.FollowedSiteView) []types.FollowedSiteItem {
	out := make([]types.FollowedSiteItem, 0, len(in))
	for _, s := range in {
		out = append(out, FollowedSite(s))
	}
	return out
}

// FollowGroupInputs maps HTTP group inputs to monitor inputs, preserving nil so PATCH can tell omitted from empty
// (转换分组勾选入参并保留 nil 语义，使 PATCH 区分「未传」与「传空数组」)
func FollowGroupInputs(in []types.FollowGroupInput) []monitor.FollowGroupInput {
	if in == nil {
		return nil
	}
	out := make([]monitor.FollowGroupInput, 0, len(in))
	for _, g := range in {
		var upID *int64
		if g.UpstreamGroupId > 0 {
			v := g.UpstreamGroupId
			upID = &v
		}
		var thresholdPtr *int64
		if g.AlertThresholdMicros != nil {
			v := *g.AlertThresholdMicros
			thresholdPtr = &v
		}
		out = append(out, monitor.FollowGroupInput{
			GroupKey:             g.GroupKey,
			UpstreamGroupID:      upID,
			DisplayName:          g.DisplayName,
			AlertThresholdMicros: thresholdPtr,
		})
	}
	return out
}

// GroupRebindInputs maps HTTP rebind inputs to monitor inputs (转换一键改绑入参)
func GroupRebindInputs(in []types.GroupRebindInput) []monitor.GroupRebindInput {
	if len(in) == 0 {
		return nil
	}
	out := make([]monitor.GroupRebindInput, 0, len(in))
	for _, r := range in {
		out = append(out, monitor.GroupRebindInput{
			FromGroupKey:  r.FromGroupKey,
			ToGroupKey:    r.ToGroupKey,
			ToDisplayName: r.ToDisplayName,
		})
	}
	return out
}

// RatioTrendPoints maps monitor.RatioTrendPointView slice to a non-nil API DTO slice
// (将分组倍率曲线点切片转换为非 nil DTO)
func RatioTrendPoints(in []monitor.RatioTrendPointView) []types.RatioTrendPoint {
	out := make([]types.RatioTrendPoint, 0, len(in))
	for _, p := range in {
		out = append(out, types.RatioTrendPoint{
			BizDate:     p.BizDate,
			RatioMicros: p.RatioMicros,
			DeltaBps:    p.DeltaBps,
			Direction:   p.Direction,
		})
	}
	return out
}

// TodayRatioItems maps monitor.TodayRatioItem slice to a non-nil API DTO slice (转换今日对比清单明细)
func TodayRatioItems(in []monitor.TodayRatioItem) []types.TodayRatioItem {
	out := make([]types.TodayRatioItem, 0, len(in))
	for _, item := range in {
		out = append(out, types.TodayRatioItem{
			SiteId:               item.SiteID,
			SiteHost:             item.SiteHost,
			SiteRemark:           item.SiteRemark,
			SiteMuted:            item.SiteMuted,
			Protocol:             item.Protocol.String(),
			RatioPath:            item.RatioPath,
			IsCustomPath:         item.IsCustomPath,
			GroupId:              item.GroupID,
			GroupKey:             item.GroupKey,
			DisplayName:          item.DisplayName,
			PreviousName:         item.PreviousName,
			GroupStatus:          item.GroupStatus.String(),
			BaselineRatioMicros:  item.BaselineRatioMicros,
			TodayRatioMicros:     item.TodayRatioMicros,
			DeltaBps:             item.DeltaBps,
			Direction:            item.Direction,
			HasYesterdayBaseline: item.HasYesterdayBaseline,
			AlertThresholdMicros: item.AlertThresholdMicros,
			ThresholdExceeded:    item.ThresholdExceeded,
			UpdatedAt:            UnixTime(item.UpdatedAt),
			Candidates:           PreviewGroups(item.Candidates),
			RecentPoints:         RatioTrendPoints(item.RecentPoints),
		})
	}
	return out
}

// RatioHistory maps monitor.RatioHistoryView to types.RatioHistoryResp (转换分组 N 天波动曲线视图为 API 响应)
func RatioHistory(in monitor.RatioHistoryView) *types.RatioHistoryResp {
	return &types.RatioHistoryResp{
		SiteId:               in.SiteID,
		SiteHost:             in.SiteHost,
		Protocol:             in.Protocol.String(),
		GroupKey:             in.GroupKey,
		DisplayName:          in.DisplayName,
		PreviousName:         in.PreviousName,
		GroupStatus:          in.GroupStatus.String(),
		Days:                 int64(in.Days),
		StartDate:            in.StartDate,
		EndDate:              in.EndDate,
		LatestRatioMicros:    in.LatestRatioMicros,
		MinRatioMicros:       in.MinRatioMicros,
		MaxRatioMicros:       in.MaxRatioMicros,
		PeriodDeltaBps:       in.PeriodDeltaBps,
		PeriodDirection:      in.PeriodDirection,
		AlertThresholdMicros: in.AlertThresholdMicros,
		ThresholdExceeded:    in.ThresholdExceeded,
		Points:               RatioTrendPoints(in.Points),
	}
}

// Channel maps monitor.ChannelView to types.ChannelItem (转换脱敏报警渠道视图为 API DTO)
func Channel(in monitor.ChannelView) types.ChannelItem {
	return types.ChannelItem{
		Id:                 in.ID,
		Kind:               in.Kind.String(),
		Name:               in.Name,
		MaskedTarget:       in.MaskedTarget,
		HasSecret:          in.HasSecret,
		Enabled:            in.Enabled,
		LastTestAt:         UnixPtr(in.LastTestAt),
		LastTestError:      in.LastTestError,
		LastDeliveryAt:     UnixPtr(in.LastDeliveryAt),
		LastDeliveryStatus: in.LastDeliveryStatus,
		LastDeliveryError:  in.LastDeliveryError,
		CreatedAt:          UnixTime(in.CreatedAt),
		UpdatedAt:          UnixTime(in.UpdatedAt),
	}
}

// Channels maps a slice of monitor.ChannelView to a non-nil API DTO slice (批量转换报警渠道列表)
func Channels(in []monitor.ChannelView) []types.ChannelItem {
	out := make([]types.ChannelItem, 0, len(in))
	for _, ch := range in {
		out = append(out, Channel(ch))
	}
	return out
}

// AlertEvents maps monitor.AlertEventView slice to a non-nil API DTO slice (批量转换告警历史与投递明细列表)
func AlertEvents(in []monitor.AlertEventView) []types.AlertEventItem {
	out := make([]types.AlertEventItem, 0, len(in))
	for _, ev := range in {
		deliveries := make([]types.AlertDeliveryItem, 0, len(ev.Deliveries))
		for _, d := range ev.Deliveries {
			deliveries = append(deliveries, types.AlertDeliveryItem{
				Id:             d.ID,
				ChannelId:      d.ChannelID,
				ChannelKind:    d.ChannelKind.String(),
				ChannelName:    d.ChannelName,
				MaskedTarget:   d.MaskedTarget,
				ChannelDeleted: d.ChannelDeleted,
				Status:         d.Status.String(),
				Attempts:       d.Attempts,
				SentAt:         UnixPtr(d.SentAt),
				LastError:      d.LastError,
				CreatedAt:      UnixTime(d.CreatedAt),
			})
		}
		siteProto := ""
		if ev.SiteProtocol.Valid() {
			siteProto = ev.SiteProtocol.String()
		}
		out = append(out, types.AlertEventItem{
			Id:                   ev.ID,
			SiteId:               ev.SiteID,
			SiteHost:             ev.SiteHost,
			SiteRemark:           ev.SiteRemark,
			SiteProtocol:         siteProto,
			BizDate:              ev.BizDate,
			GroupKey:             ev.GroupKey,
			Kind:                 ev.Kind.String(),
			GroupName:            ev.GroupName,
			PreviousName:         ev.PreviousName,
			BaselineRatioMicros:  ev.BaselineRatioMicros,
			TodayRatioMicros:     ev.TodayRatioMicros,
			ThresholdRatioMicros: ev.ThresholdRatioMicros,
			DeltaBps:             ev.DeltaBps,
			HasYesterdayBaseline: ev.HasYesterdayBaseline,
			TriggeredAt:          UnixTime(ev.TriggeredAt),
			Deliveries:           deliveries,
		})
	}
	return out
}

// ProbeLogs maps monitor.ProbeLogView slice to a non-nil API DTO slice (批量转换单站探测日志列表)
func ProbeLogs(in []monitor.ProbeLogView) []types.ProbeLogItem {
	out := make([]types.ProbeLogItem, 0, len(in))
	for _, row := range in {
		out = append(out, types.ProbeLogItem{
			Id:            row.ID,
			SiteId:        row.SiteID,
			TriggerSource: row.TriggerSource.String(),
			HttpStatus:    row.HTTPStatus,
			Success:       row.Success,
			GroupCount:    row.GroupCount,
			DurationMs:    row.DurationMs,
			ErrorMessage:  row.ErrorMessage,
			CreatedAt:     UnixTime(row.CreatedAt),
		})
	}
	return out
}
