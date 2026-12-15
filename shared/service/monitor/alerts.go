package monitor

import (
	"context"
	"fmt"
	"strings"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
)

// ListAlerts returns paginated alert history strictly scoped to userID, hydrating deliveries,
// site host/remark (unscoped), and channel name/kind/masked_target (unscoped) in batched queries
// with zero N+1 lookups.
// (按用户维度分页只读查询告警历史，并一次批量关联投递记录及 Unscoped 站点/渠道元数据，彻底避免 N+1。)
func (s *Service) ListAlerts(ctx context.Context, userID string, q ListAlertsQuery) (*ListAlertsOutput, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}

	var kindPtr *domain.AlertKind
	rawKind := strings.TrimSpace(q.Kind)
	if rawKind != "" && rawKind != "all" {
		parsed, ok := domain.ParseAlertKind(rawKind)
		if !ok {
			return nil, fmt.Errorf("%w: unsupported alert kind %q", bizerr.InvalidField("kind"), rawKind)
		}
		kindPtr = &parsed
	}

	var statusPtr *domain.DeliveryStatus
	rawStatus := strings.TrimSpace(q.DeliveryStatus)
	if rawStatus != "" && rawStatus != "all" {
		parsed, ok := domain.ParseDeliveryStatus(rawStatus)
		if !ok {
			return nil, fmt.Errorf("%w: unsupported delivery_status %q", bizerr.InvalidField("delivery_status"), rawStatus)
		}
		statusPtr = &parsed
	}

	page, pageSize := normalizeTodayRatiosPagination(q.Page, q.PageSize)

	events, total, err := models.NewAlertEventsModel(s.db).ListByUserPage(ctx, userID, models.AlertEventsUserQuery{
		SiteID:         strings.TrimSpace(q.SiteID),
		Kind:           kindPtr,
		DeliveryStatus: statusPtr,
		Page:           page,
		PageSize:       pageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("list user alert events: %w", err)
	}
	if len(events) == 0 {
		return &ListAlertsOutput{
			Items:    []AlertEventView{},
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		}, nil
	}

	eventIDs := make([]string, 0, len(events))
	siteIDs := make([]string, 0, len(events))
	for _, ev := range events {
		eventIDs = append(eventIDs, ev.Id)
		siteIDs = append(siteIDs, ev.SiteId)
	}
	siteIDs = dedupeStrings(siteIDs)

	deliveries, err := models.NewAlertDeliveriesModel(s.db).ListByEventIDsAndUser(ctx, eventIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list batched alert deliveries: %w", err)
	}

	channelIDs := make([]string, 0, len(deliveries))
	for _, d := range deliveries {
		channelIDs = append(channelIDs, d.ChannelId)
	}
	channelIDs = dedupeStrings(channelIDs)

	channels, err := models.NewAlertChannelsModel(s.db).ListByIDsAndUserUnscoped(ctx, channelIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list unscoped alert channels: %w", err)
	}
	sites, err := models.NewMonitoredSitesModel(s.db).ListByIDsAndUserUnscoped(ctx, siteIDs, userID)
	if err != nil {
		return nil, fmt.Errorf("list unscoped monitored sites: %w", err)
	}

	return &ListAlertsOutput{
		Items:    assembleAlertEventViews(events, deliveries, sites, channels),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// assembleAlertEventViews joins pre-fetched events, deliveries, unscoped sites, and unscoped channels
// in memory with zero additional DB round-trips.
// (在内存中装配告警事件、投递明细与含软删记录的站点/渠道展示信息，保证零额外查库且切片永不为 nil。)
func assembleAlertEventViews(
	events []models.AlertEvents,
	deliveries []models.AlertDeliveries,
	sites []models.MonitoredSites,
	channels []models.AlertChannels,
) []AlertEventView {
	siteByID := make(map[string]models.MonitoredSites, len(sites))
	for _, st := range sites {
		siteByID[st.Id] = st
	}
	channelByID := make(map[string]models.AlertChannels, len(channels))
	for _, ch := range channels {
		channelByID[ch.Id] = ch
	}

	deliveriesByEvent := make(map[string][]AlertDeliveryView, len(events))
	for _, d := range deliveries {
		if d.AlertEventId == nil || *d.AlertEventId == "" {
			continue
		}
		evID := *d.AlertEventId
		chName := ""
		maskedTarget := ""
		chDeleted := false
		chKind := d.ChannelKind
		if ch, ok := channelByID[d.ChannelId]; ok {
			chName = ch.Name
			maskedTarget = ch.MaskedTarget
			chDeleted = ch.DeletedAt.Valid
			if !chKind.Valid() {
				chKind = ch.Kind
			}
		}
		deliveriesByEvent[evID] = append(deliveriesByEvent[evID], AlertDeliveryView{
			ID:             d.Id,
			ChannelID:      d.ChannelId,
			ChannelKind:    chKind,
			ChannelName:    chName,
			MaskedTarget:   maskedTarget,
			ChannelDeleted: chDeleted,
			Status:         d.Status,
			Attempts:       d.Attempts,
			SentAt:         d.SentAt,
			LastError:      d.LastError,
			CreatedAt:      d.CreatedAt,
		})
	}

	out := make([]AlertEventView, 0, len(events))
	for _, ev := range events {
		st := siteByID[ev.SiteId]
		threshold := int64(0)
		if ev.ThresholdRatioMicros != nil {
			threshold = *ev.ThresholdRatioMicros
		}
		dels := deliveriesByEvent[ev.Id]
		if dels == nil {
			dels = []AlertDeliveryView{}
		}
		out = append(out, AlertEventView{
			ID:                   ev.Id,
			SiteID:               ev.SiteId,
			SiteHost:             st.Host,
			SiteRemark:           st.Remark,
			SiteProtocol:         st.Protocol,
			BizDate:              ev.BizDate,
			GroupKey:             ev.GroupKey,
			Kind:                 ev.Kind,
			GroupName:            ev.GroupName,
			PreviousName:         ev.PreviousName,
			BaselineRatioMicros:  ev.BaselineRatioMicros,
			TodayRatioMicros:     ev.TodayRatioMicros,
			ThresholdRatioMicros: threshold,
			DeltaBps:             ev.DeltaBps,
			HasYesterdayBaseline: ev.HasYesterdayBaseline,
			TriggeredAt:          ev.TriggeredAt,
			Deliveries:           dels,
		})
	}
	return out
}

// ListFollowProbes verifies that siteID belongs to userID (returning 404 SiteNotFound for foreign or missing sites)
// and returns paginated read-only probe logs filtered optionally by success.
// (先校验站点归属，跨用户或不存在返回 404 SiteNotFound；通过后分页只读查询该站探测日志。)
func (s *Service) ListFollowProbes(ctx context.Context, userID, siteID string, q ListFollowProbesQuery) (*ListFollowProbesOutput, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}
	siteID = strings.TrimSpace(siteID)

	var successPtr *bool
	switch strings.ToLower(strings.TrimSpace(q.Success)) {
	case "", "all":
	case "true":
		v := true
		successPtr = &v
	case "false":
		v := false
		successPtr = &v
	default:
		return nil, fmt.Errorf("%w: unsupported success filter %q", bizerr.InvalidField("success"), q.Success)
	}

	site, err := models.NewMonitoredSitesModel(s.db).FindOneByUser(ctx, siteID, userID)
	if err != nil {
		return nil, fmt.Errorf("find site %s for probe logs: %w", siteID, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: site %s", bizerr.SiteNotFound, siteID)
	}

	page, pageSize := normalizeTodayRatiosPagination(q.Page, q.PageSize)
	rows, total, err := models.NewProbeLogsModel(s.db).ListBySitePage(ctx, site.Id, models.ProbeLogsSiteQuery{
		Success:  successPtr,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("list probe logs for site %s: %w", site.Id, err)
	}

	items := make([]ProbeLogView, 0, len(rows))
	for _, row := range rows {
		items = append(items, ProbeLogView{
			ID:            row.Id,
			SiteID:        row.SiteId,
			TriggerSource: row.TriggerSource,
			HTTPStatus:    row.HttpStatus,
			Success:       row.Success,
			GroupCount:    row.GroupCount,
			DurationMs:    row.DurationMs,
			ErrorMessage:  row.ErrorMessage,
			CreatedAt:     row.CreatedAt,
		})
	}

	return &ListFollowProbesOutput{
		SiteID:     site.Id,
		SiteHost:   site.Host,
		SiteRemark: site.Remark,
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
	}, nil
}
