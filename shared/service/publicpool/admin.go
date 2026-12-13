package publicpool

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// NormalizeBatchHosts splits a multi-line or comma/semicolon-separated host list into trimmed,
// order-preserving unique raw entries capped at maxBatchSubmitHosts.
// (将管理员贴入的多行/逗号/分号域名清单去重拆分，单批上限 50 条。)
func NormalizeBatchHosts(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';'
	})
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		s := strings.TrimSpace(f)
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, s)
		if len(out) >= maxBatchSubmitHosts {
			break
		}
	}
	return out
}

// AdminListSites returns paginated public sites across all statuses plus aggregate counters for the admin console
// (管理员后台分页筛选公开观察站并返回状态汇总计数)
func (s *Service) AdminListSites(ctx context.Context, in AdminListSitesInput) (*AdminSiteListView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	filter := models.AdminPublicSiteFilter{
		Query: strings.TrimSpace(in.Query),
		Page:  in.Page,
		Size:  in.Size,
	}
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Size <= 0 {
		filter.Size = 20
	}
	if filter.Size > 100 {
		filter.Size = 100
	}

	if in.Status != nil {
		if !in.Status.Valid() {
			return nil, fmt.Errorf("%w: status %d", bizerr.InvalidField("status"), *in.Status)
		}
		filter.Status = in.Status
	}
	if in.Badge != nil {
		if !in.Badge.Valid() {
			return nil, fmt.Errorf("%w: badge %d", bizerr.InvalidField("badge"), *in.Badge)
		}
		filter.Badge = in.Badge
	}
	if rawProto := strings.TrimSpace(in.Protocol); rawProto != "" && rawProto != "all" {
		p, ok := domain.ParseSiteProtocol(rawProto)
		if !ok {
			return nil, fmt.Errorf("%w: protocol %q", bizerr.SiteProtocolInvalid, rawProto)
		}
		filter.Protocol = &p
	}

	sitesModel := models.NewPublicSitesModel(s.db)
	rows, total, err := sitesModel.ListAdmin(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("publicpool admin list sites: %w", err)
	}
	minDays := s.PublicConfig().IndexMinDays
	stats, err := sitesModel.StatsAdmin(ctx, minDays)
	if err != nil {
		return nil, fmt.Errorf("publicpool admin stats sites: %w", err)
	}
	items := make([]PublicSiteSummaryView, 0, len(rows))
	for _, r := range rows {
		items = append(items, toSiteSummaryView(r, minDays))
	}
	return &AdminSiteListView{
		Total:        total,
		Page:         filter.Page,
		PageSize:     filter.Size,
		IndexMinDays: minDays,
		Stats:        stats,
		Items:        items,
	}, nil
}

// AdminBatchSubmitSites validates and probes each seed host individually (SSRF-enforced) and upserts
// successful sites without aborting the batch on per-item failures.
// (管理员批量录入公开种子站：逐条 SSRF 校验并实时探测，单条失败绝不中断整批，逐条返回结果明细。)
func (s *Service) AdminBatchSubmitSites(ctx context.Context, operatorID string, in AdminBatchSubmitInput) (*AdminBatchSubmitResult, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if s.probe == nil {
		return nil, errors.New("publicpool: probe dependency is nil")
	}

	// Flatten & deduplicate incoming host slice (supports either one host per element or newline-packed entries)
	entries := NormalizeBatchHosts(strings.Join(in.Hosts, "\n"))
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: hosts is empty", bizerr.InvalidField("hosts"))
	}

	rawProto := strings.TrimSpace(in.Protocol)
	if _, _, ok := domain.ParsePreviewProtocol(rawProto); !ok {
		return nil, fmt.Errorf("%w: protocol %q", bizerr.SiteProtocolInvalid, rawProto)
	}

	reqID := request.IDFrom(ctx)
	out := &AdminBatchSubmitResult{
		Results: make([]AdminBatchSubmitItem, 0, len(entries)),
	}
	for _, rawEntry := range entries {
		item := AdminBatchSubmitItem{
			Input: rawEntry,
		}
		normHost, err := domain.NormalizeHost(rawEntry)
		if err != nil {
			item.OK = false
			item.Error = bizerr.SiteHostBlocked.WithContext(ctx).Localize()
			item.RefCode = bizerr.RCSiteHostBlocked
			out.FailedCount++
			out.Results = append(out.Results, item)
			continue
		}
		item.Host = normHost

		// Respect soft-blocked sites so batch seeding never silently resurrects a blocked domain
		// (已被软屏蔽的域名不得被批量录入静默恢复)
		blocked, bErr := models.NewPublicSitesModel(s.db).HasBlockedHost(ctx, normHost)
		if bErr != nil {
			item.OK = false
			item.Error = "check blocked status failed"
			item.RefCode = bizerr.RCInternal
			out.FailedCount++
			out.Results = append(out.Results, item)
			continue
		}
		if blocked {
			item.OK = false
			item.Error = bizerr.PublicSiteBlocked.WithContext(ctx).Localize()
			item.RefCode = bizerr.RCPublicSiteBlocked
			out.FailedCount++
			out.Results = append(out.Results, item)
			continue
		}

		// Live SSRF-safe probe strictly outside DB transactions (事务外逐条执行 SSRF 防护实时探测)
		probeRes, probeErr := s.probe.ProbeWithOptions(ctx, probe.ProbeRequest{
			Host:      normHost,
			Protocol:  rawProto,
			RatioPath: strings.TrimSpace(in.RatioPath),
			ProxyMode: domain.ProxyModeAuto,
			Timeout:   s.probeTimeout(),
		})
		if probeErr != nil {
			item.OK = false
			var be *bizerr.BizError
			if errors.As(probeErr, &be) {
				item.Error = be.WithContext(ctx).Localize()
				item.RefCode = be.RefCode
			} else {
				item.Error = bizerr.ProbeFailed.WithContext(ctx).Localize()
				item.RefCode = bizerr.RCProbeFailed
			}
			out.FailedCount++
			out.Results = append(out.Results, item)
			continue
		}

		now := s.now()
		existingBefore, _ := models.NewPublicSitesModel(s.db).FindBySiteKey(ctx, models.BuildPublicSiteKey(probeRes.Host, probeRes.RatioPath))
		var siteID string
		txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			site, upErr := s.upsertSiteAndDailyTx(ctx, tx, probeRes, domain.PublicSourceAdminSubmit, now)
			if upErr != nil {
				return upErr
			}
			siteID = site.Id
			return models.NewAuditLogsModel(tx).RecordTx(ctx, models.AuditLogEntry{
				RequestID:  reqID,
				ActorID:    operatorID,
				Action:     "admin.public_site.submit",
				TargetType: "public_site",
				TargetID:   site.Id,
				Reason:     "admin seed submit",
				Detail: map[string]any{
					"host":        probeRes.Host,
					"protocol":    probeRes.Protocol.String(),
					"ratio_path":  probeRes.RatioPath,
					"group_count": len(probeRes.Groups),
				},
			})
		})
		if txErr != nil {
			item.OK = false
			var be *bizerr.BizError
			if errors.As(txErr, &be) {
				item.Error = be.WithContext(ctx).Localize()
				item.RefCode = be.RefCode
			} else {
				item.Error = "save public site failed"
				item.RefCode = bizerr.RCInternal
			}
			out.FailedCount++
			out.Results = append(out.Results, item)
			continue
		}

		item.OK = true
		item.Protocol = probeRes.Protocol.String()
		item.GroupCount = len(probeRes.Groups)
		item.SiteID = siteID
		if existingBefore == nil {
			item.Action = "created"
			out.CreatedCount++
		} else {
			item.Action = "updated"
			out.UpdatedCount++
		}
		out.Results = append(out.Results, item)

		s.notifyCacheInvalidate(CacheInvalidationEvent{
			Host:   probeRes.Host,
			Reason: "admin_seed_submit",
		})
	}
	return out, nil
}

// AdminUpdateSite edits badge/official_url or conditionally soft-blocks (status=30) / restores (status=10)
// a public site in one transaction with audit_logs, then immediately fires cache invalidation.
// (管理员编辑公开站徽章/官方链接或执行软屏蔽/恢复：同事务写 audit_logs，提交后立即失效 OG 图与 Sitemap 缓存。)
func (s *Service) AdminUpdateSite(ctx context.Context, operatorID, siteID string, in AdminUpdateSiteInput) (*PublicSiteSummaryView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	site, err := models.NewPublicSitesModel(s.db).FindOne(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("publicpool admin find site %s: %w", siteID, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: site %s", bizerr.PublicSiteNotFound, siteID)
	}

	if in.VerifiedBadge != nil && !in.VerifiedBadge.Valid() {
		return nil, fmt.Errorf("%w: badge %d", bizerr.InvalidField("verified_badge"), *in.VerifiedBadge)
	}

	var normOfficialURL *string
	if in.OfficialURL != nil {
		norm, uErr := domain.NormalizeOfficialURL(*in.OfficialURL)
		if uErr != nil {
			return nil, fmt.Errorf("%w: invalid official_url", bizerr.InvalidField("official_url"))
		}
		normOfficialURL = &norm
	}

	statusAction := ""
	reason := strings.TrimSpace(in.BlockedReason)
	if in.Status != nil {
		switch *in.Status {
		case domain.PublicSiteStatusBlocked:
			statusAction = "block"
			if reason == "" {
				return nil, fmt.Errorf("%w: blocked_reason is required", bizerr.ReasonRequired)
			}
			if utf8.RuneCountInString(reason) > maxBlockReasonRunes {
				return nil, fmt.Errorf("%w: blocked_reason too long", bizerr.InvalidFieldTooLong("blocked_reason", "500"))
			}
		case domain.PublicSiteStatusActive:
			statusAction = "restore"
		default:
			return nil, fmt.Errorf("%w: unsupported status transition %d", bizerr.InvalidField("status"), *in.Status)
		}
	}

	now := s.now()
	reqID := request.IDFrom(ctx)

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		sitesModel := models.NewPublicSitesModel(tx)
		if in.VerifiedBadge != nil || normOfficialURL != nil {
			if err := sitesModel.UpdateAdminMeta(ctx, site.Id, in.VerifiedBadge, normOfficialURL); err != nil {
				if errors.Is(err, models.ErrConflict) {
					return bizerr.PublicSiteNotFound
				}
				return fmt.Errorf("publicpool update site meta %s: %w", site.Id, err)
			}
		}

		actionName := "admin.public_site.update"
		switch statusAction {
		case "block":
			actionName = "admin.public_site.block"
			if err := sitesModel.BlockSite(ctx, site.Id, reason, operatorID, now); err != nil {
				if errors.Is(err, models.ErrConflict) {
					return fmt.Errorf("%w: site %s already blocked", bizerr.Conflict, site.Id)
				}
				return fmt.Errorf("publicpool block site %s: %w", site.Id, err)
			}
		case "restore":
			actionName = "admin.public_site.restore"
			if err := sitesModel.RestoreSite(ctx, site.Id); err != nil {
				if errors.Is(err, models.ErrConflict) {
					return fmt.Errorf("%w: site %s already active", bizerr.Conflict, site.Id)
				}
				return fmt.Errorf("publicpool restore site %s: %w", site.Id, err)
			}
		}

		detail := map[string]any{
			"host":          site.Host,
			"status_action": statusAction,
		}
		if in.VerifiedBadge != nil {
			detail["verified_badge"] = in.VerifiedBadge.String()
		}
		if normOfficialURL != nil {
			detail["official_url"] = *normOfficialURL
		}
		return models.NewAuditLogsModel(tx).RecordTx(ctx, models.AuditLogEntry{
			RequestID:  reqID,
			ActorID:    operatorID,
			Action:     actionName,
			TargetType: "public_site",
			TargetID:   site.Id,
			Reason:     reason,
			Detail:     detail,
		})
	})
	if txErr != nil {
		return nil, txErr
	}

	s.notifyCacheInvalidate(CacheInvalidationEvent{
		Host:   site.Host,
		Reason: "admin_site_updated:" + statusAction,
	})
	logx.WithContext(ctx).Infof("admin updated public site id=%s host=%s action=%s operator=%s", site.Id, site.Host, statusAction, operatorID)

	updated, err := models.NewPublicSitesModel(s.db).FindOne(ctx, site.Id)
	if err != nil {
		return nil, fmt.Errorf("publicpool reload updated site %s: %w", site.Id, err)
	}
	if updated == nil {
		return nil, bizerr.PublicSiteNotFound
	}
	view := toSiteSummaryView(*updated, s.PublicConfig().IndexMinDays)
	return &view, nil
}

// AdminListAppeals returns paginated public appeals optionally filtered by status
// (管理员后台分页查询异议/下架/官方自证申诉队列)
func (s *Service) AdminListAppeals(ctx context.Context, in AdminListAppealsInput) (*AdminAppealListView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	page := in.Page
	if page <= 0 {
		page = 1
	}
	size := in.Size
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	if in.Status != nil && !in.Status.Valid() {
		return nil, fmt.Errorf("%w: status %d", bizerr.InvalidField("status"), *in.Status)
	}

	appealsModel := models.NewPublicAppealsModel(s.db)
	rows, total, err := appealsModel.ListByStatus(ctx, in.Status, page, size)
	if err != nil {
		return nil, fmt.Errorf("publicpool admin list appeals: %w", err)
	}
	pendingCount, err := appealsModel.CountPending(ctx)
	if err != nil {
		return nil, fmt.Errorf("publicpool admin count pending appeals: %w", err)
	}
	items := make([]PublicAppealView, 0, len(rows))
	for _, r := range rows {
		items = append(items, toAppealView(r))
	}
	return &AdminAppealListView{
		Total:        total,
		PendingCount: pendingCount,
		Page:         page,
		Size:         size,
		Items:        items,
	}, nil
}

// AdminHandleAppeal resolves a pending appeal (Accepted=20 or Rejected=30) with a mandatory handle_note.
// When BlockSite is true alongside Accepted, it updates both public_appeals.status=20 and public_sites.status=30
// atomically in one transaction along with audit_logs, then immediately invalidates caches.
// (管理员处理待审申诉单：必填处理备注；「采纳并屏蔽」在同一事务内联动置 public_appeals.status=20 与 public_sites.status=30 并写审计，提交后立即失效缓存。)
func (s *Service) AdminHandleAppeal(ctx context.Context, operatorID, appealID string, in AdminHandleAppealInput) (*PublicAppealView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if in.Status != domain.PublicAppealStatusAccepted && in.Status != domain.PublicAppealStatusRejected {
		return nil, fmt.Errorf("%w: invalid target status %d", bizerr.InvalidField("status"), in.Status)
	}
	blockSite := in.BlockSite && in.Status == domain.PublicAppealStatusAccepted

	note := strings.TrimSpace(in.HandleNote)
	if note == "" {
		return nil, fmt.Errorf("%w: handle_note is required", bizerr.ReasonRequired)
	}
	if utf8.RuneCountInString(note) > maxHandleNoteRunes {
		return nil, fmt.Errorf("%w: handle_note exceeds limit", bizerr.InvalidFieldTooLong("handle_note", "1000"))
	}

	appeal, err := models.NewPublicAppealsModel(s.db).FindOne(ctx, appealID)
	if err != nil {
		return nil, fmt.Errorf("publicpool find appeal %s: %w", appealID, err)
	}
	if appeal == nil {
		return nil, fmt.Errorf("%w: appeal %s", bizerr.PublicAppealNotFound, appealID)
	}

	now := s.now()
	reqID := request.IDFrom(ctx)
	var (
		updated      *models.PublicAppeals
		blockedCount int64
	)

	decisionName := in.Status.String()
	if blockSite {
		decisionName = "accept_and_block"
	}

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		handled, hErr := models.NewPublicAppealsModel(tx).HandlePending(ctx, appeal.Id, in.Status, operatorID, note, now)
		if hErr != nil {
			if errors.Is(hErr, models.ErrConflict) {
				return fmt.Errorf("%w: appeal %s already handled", bizerr.Conflict, appeal.Id)
			}
			return fmt.Errorf("publicpool handle appeal %s: %w", appeal.Id, hErr)
		}
		updated = handled

		if blockSite {
			n, bErr := models.NewPublicSitesModel(tx).BlockByHost(ctx, appeal.Host, note, operatorID, now)
			if bErr != nil {
				return fmt.Errorf("publicpool block host %s on appeal %s: %w", appeal.Host, appeal.Id, bErr)
			}
			blockedCount = n
		}

		return models.NewAuditLogsModel(tx).RecordTx(ctx, models.AuditLogEntry{
			RequestID:  reqID,
			ActorID:    operatorID,
			Action:     "admin.public_appeal." + decisionName,
			TargetType: "public_appeal",
			TargetID:   appeal.Id,
			Reason:     note,
			Detail: map[string]any{
				"host":          appeal.Host,
				"decision":      decisionName,
				"blocked_sites": blockedCount,
			},
		})
	})
	if txErr != nil {
		return nil, txErr
	}

	if blockSite {
		s.notifyCacheInvalidate(CacheInvalidationEvent{
			Host:   appeal.Host,
			Reason: "appeal_accept_and_block",
		})
	}
	logx.WithContext(ctx).Infof("admin handled appeal id=%s host=%s decision=%s blocked_sites=%d operator=%s", appeal.Id, appeal.Host, decisionName, blockedCount, operatorID)

	view := toAppealView(*updated)
	return &view, nil
}

// AdminListReports returns all monthly reports (draft + published) newest first
// (管理员后台查询全部月度观察报告列表)
func (s *Service) AdminListReports(ctx context.Context) ([]PublicMonthlyReportView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	rows, err := models.NewPublicMonthlyReportsModel(s.db).ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("publicpool admin list reports: %w", err)
	}
	out := make([]PublicMonthlyReportView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toMonthlyReportView(r))
	}
	return out, nil
}

// AdminGenerateReport aggregates public_daily_ratios and public_snapshots for a CST calendar month (YYYY-MM),
// upserts the monthly report draft, and records an audit log entry.
// (按北京时间自然月聚合当月公开留痕与快照，生成或刷新月报草稿并记入审计日志。)
func (s *Service) AdminGenerateReport(ctx context.Context, operatorID, monthKey string) (*PublicMonthlyReportView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	monthKey = strings.TrimSpace(monthKey)
	if !domain.ValidMonthKey(monthKey) {
		return nil, fmt.Errorf("%w: invalid month %q", bizerr.InvalidField("month"), monthKey)
	}

	monthStartCST, err := time.ParseInLocation("2006-01", monthKey, domain.CST)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid month %q", bizerr.InvalidField("month"), monthKey)
	}
	monthEndCST := monthStartCST.AddDate(0, 1, 0)
	startDate := monthStartCST.Format(domain.BizDateLayout)
	endDate := monthEndCST.AddDate(0, 0, -1).Format(domain.BizDateLayout)

	dailyRows, err := models.NewPublicDailyRatiosModel(s.db).ListByDateRange(ctx, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("publicpool load monthly daily ratios %s: %w", monthKey, err)
	}
	siteIDs := make([]string, 0, len(dailyRows))
	seenSiteIDs := make(map[string]struct{}, len(dailyRows))
	for _, r := range dailyRows {
		if r.PublicSiteId == "" {
			continue
		}
		if _, ok := seenSiteIDs[r.PublicSiteId]; ok {
			continue
		}
		seenSiteIDs[r.PublicSiteId] = struct{}{}
		siteIDs = append(siteIDs, r.PublicSiteId)
	}
	siteProtocols, err := models.NewPublicSitesModel(s.db).FindProtocolsByIDs(ctx, siteIDs)
	if err != nil {
		return nil, fmt.Errorf("publicpool load monthly site protocols %s: %w", monthKey, err)
	}
	snapshotCount, err := models.NewPublicSnapshotsModel(s.db).CountInRange(ctx, monthStartCST, monthEndCST)
	if err != nil {
		return nil, fmt.Errorf("publicpool count monthly snapshots %s: %w", monthKey, err)
	}

	agg := AggregateMonthlyReport(monthKey, dailyRows, int(snapshotCount), siteProtocols)
	metricsJSON, err := sonic.ConfigStd.MarshalToString(agg.Metrics)
	if err != nil {
		return nil, fmt.Errorf("publicpool marshal monthly metrics: %w", err)
	}

	reqID := request.IDFrom(ctx)
	var saved *models.PublicMonthlyReports
	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, upErr := models.NewPublicMonthlyReportsModel(tx).UpsertDraft(ctx, &models.PublicMonthlyReports{
			MonthKey:           monthKey,
			Status:             domain.PublicReportStatusDraft,
			ObservedSiteCount:  agg.ObservedSiteCount,
			TotalSnapshotCount: agg.TotalSnapshotCount,
			ZeroHikeSiteCount:  agg.ZeroHikeSiteCount,
			HikeEventCount:     agg.HikeEventCount,
			DropEventCount:     agg.DropEventCount,
			RenameEventCount:   agg.RenameEventCount,
			RemoveEventCount:   agg.RemoveEventCount,
			MaxHikeBps:         agg.MaxHikeBps,
			SummaryZh:          agg.SummaryZh,
			SummaryEn:          agg.SummaryEn,
			MetricsJson:        metricsJSON,
		})
		if upErr != nil {
			return fmt.Errorf("publicpool upsert monthly report %s: %w", monthKey, upErr)
		}
		saved = row
		return models.NewAuditLogsModel(tx).RecordTx(ctx, models.AuditLogEntry{
			RequestID:  reqID,
			ActorID:    operatorID,
			Action:     "admin.public_report.generate",
			TargetType: "public_monthly_report",
			TargetID:   monthKey,
			Reason:     "generate monthly observation draft",
			Detail: map[string]any{
				"observed_site_count":  agg.ObservedSiteCount,
				"sub2api_site_count":   agg.Sub2APISiteCount,
				"newapi_site_count":    agg.NewAPISiteCount,
				"total_snapshot_count": agg.TotalSnapshotCount,
				"hike_event_count":     agg.HikeEventCount,
			},
		})
	})
	if txErr != nil {
		return nil, txErr
	}

	if saved.Status.IsPublished() {
		s.notifyCacheInvalidate(CacheInvalidationEvent{
			MonthKey: monthKey,
			Reason:   "report_refreshed",
		})
	}
	view := toMonthlyReportView(*saved)
	return &view, nil
}

// AdminUpdateReportStatus conditionally publishes (10 -> 20) or unpublishes (20 -> 10) a monthly report
// (条件更新月报状态：发布上线或撤回草稿，同事务写审计并立即失效 Sitemap 缓存)
func (s *Service) AdminUpdateReportStatus(ctx context.Context, operatorID, monthKey string, targetStatus domain.PublicReportStatus) (*PublicMonthlyReportView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	monthKey = strings.TrimSpace(monthKey)
	if !domain.ValidMonthKey(monthKey) {
		return nil, fmt.Errorf("%w: invalid month %q", bizerr.PublicReportNotFound, monthKey)
	}
	if !targetStatus.Valid() {
		return nil, fmt.Errorf("%w: status %d", bizerr.InvalidField("status"), targetStatus)
	}

	existing, err := models.NewPublicMonthlyReportsModel(s.db).FindByMonthKey(ctx, monthKey)
	if err != nil {
		return nil, fmt.Errorf("publicpool find report %s: %w", monthKey, err)
	}
	if existing == nil {
		return nil, fmt.Errorf("%w: month %s", bizerr.PublicReportNotFound, monthKey)
	}
	if existing.Status == targetStatus {
		view := toMonthlyReportView(*existing)
		return &view, nil
	}

	now := s.now()
	var pubAt *time.Time
	if targetStatus == domain.PublicReportStatusPublished {
		pubAt = &now
	}
	reqID := request.IDFrom(ctx)
	var updated *models.PublicMonthlyReports

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, uErr := models.NewPublicMonthlyReportsModel(tx).UpdateStatus(ctx, monthKey, existing.Status, targetStatus, pubAt)
		if uErr != nil {
			if errors.Is(uErr, models.ErrConflict) {
				return fmt.Errorf("%w: report %s status changed concurrently", bizerr.Conflict, monthKey)
			}
			return fmt.Errorf("publicpool update report status %s: %w", monthKey, uErr)
		}
		updated = row
		return models.NewAuditLogsModel(tx).RecordTx(ctx, models.AuditLogEntry{
			RequestID:  reqID,
			ActorID:    operatorID,
			Action:     "admin.public_report.status",
			TargetType: "public_monthly_report",
			TargetID:   monthKey,
			Reason:     fmt.Sprintf("%s -> %s", existing.Status.String(), targetStatus.String()),
			Detail: map[string]any{
				"from": existing.Status.String(),
				"to":   targetStatus.String(),
			},
		})
	})
	if txErr != nil {
		return nil, txErr
	}

	s.notifyCacheInvalidate(CacheInvalidationEvent{
		MonthKey: monthKey,
		Reason:   "report_status_" + targetStatus.String(),
	})
	logx.WithContext(ctx).Infof("admin updated monthly report month=%s status=%s operator=%s", monthKey, targetStatus.String(), operatorID)

	view := toMonthlyReportView(*updated)
	return &view, nil
}

// MonthlyReportAggregate holds pure-computed metrics for a calendar month
// (单月客观统计聚合结果)
type MonthlyReportAggregate struct {
	ObservedSiteCount  int
	Sub2APISiteCount   int
	NewAPISiteCount    int
	TotalSnapshotCount int
	ZeroHikeSiteCount  int
	HikeEventCount     int
	DropEventCount     int
	RenameEventCount   int
	RemoveEventCount   int
	MaxHikeBps         int64
	SummaryZh          string
	SummaryEn          string
	Metrics            map[string]any
}

// AggregateMonthlyReport computes neutral, reproducible monthly observation statistics from daily rows
// and observed site protocols, guaranteeing sub2api_site_count + newapi_site_count == observed_site_count.
// (从当月日级留痕与站点协议映射纯计算客观月度观察指标与双语摘要，保证各协议站数之和恒等于当月观测站数。)
func AggregateMonthlyReport(
	monthKey string,
	rows []models.PublicDailyRatios,
	snapshotCount int,
	siteProtocols map[string]domain.SiteProtocol,
) MonthlyReportAggregate {
	siteHasHike := make(map[string]bool)
	dayEventCounts := make(map[string]int)

	var (
		sub2apiSites int
		newapiSites  int
		hikeEvents   int
		dropEvents   int
		renameEvents int
		removeEvents int
		maxHikeBps   int64
	)

	for _, r := range rows {
		proto, ok := siteProtocols[r.PublicSiteId]
		if !ok || !proto.Valid() {
			continue
		}
		if _, seen := siteHasHike[r.PublicSiteId]; !seen {
			siteHasHike[r.PublicSiteId] = false
			switch proto {
			case domain.SiteProtocolSub2API:
				sub2apiSites++
			case domain.SiteProtocolNewAPI:
				newapiSites++
			}
		}
		if r.MaxHikeBps > maxHikeBps {
			maxHikeBps = r.MaxHikeBps
		}
		evs := parseEventsJSON(r.EventsJson)
		for _, ev := range evs {
			switch ev.Kind {
			case "ratio_hike":
				hikeEvents++
				siteHasHike[r.PublicSiteId] = true
				dayEventCounts[r.BizDate]++
			case "ratio_drop":
				dropEvents++
				dayEventCounts[r.BizDate]++
			case "group_renamed":
				renameEvents++
				dayEventCounts[r.BizDate]++
			case "group_removed":
				removeEvents++
				dayEventCounts[r.BizDate]++
			}
		}
	}

	observedSites := len(siteHasHike)
	zeroHikeSites := 0
	for _, hiked := range siteHasHike {
		if !hiked {
			zeroHikeSites++
		}
	}

	summaryZh := fmt.Sprintf(
		"%s 公开观察池共持续观测 %d 个中转站、沉淀 %d 次免 Key 公开查价快照。其中 %d 个站点当月零涨价；全池共记录 %d 次涨价、%d 次降价、%d 次分组改名与 %d 次分组下架，单次最大涨幅 %s。",
		monthKey, observedSites, snapshotCount, zeroHikeSites, hikeEvents, dropEvents, renameEvents, removeEvents, domain.FormatDeltaBps(maxHikeBps),
	)
	summaryEn := fmt.Sprintf(
		"In %s, the RatioWatch public observation pool tracked %s and archived %s. %s recorded zero price hikes; total objective events: %s, %s, %s, and %s (largest hike: %s).",
		monthKey,
		pluralEN(observedSites, "relay", "relays"),
		pluralEN(snapshotCount, "no-API-key ratio snapshot", "no-API-key ratio snapshots"),
		pluralEN(zeroHikeSites, "relay", "relays"),
		pluralEN(hikeEvents, "hike", "hikes"),
		pluralEN(dropEvents, "drop", "drops"),
		pluralEN(renameEvents, "rename", "renames"),
		pluralEN(removeEvents, "removal", "removals"),
		domain.FormatDeltaBps(maxHikeBps),
	)

	return MonthlyReportAggregate{
		ObservedSiteCount:  observedSites,
		Sub2APISiteCount:   sub2apiSites,
		NewAPISiteCount:    newapiSites,
		TotalSnapshotCount: snapshotCount,
		ZeroHikeSiteCount:  zeroHikeSites,
		HikeEventCount:     hikeEvents,
		DropEventCount:     dropEvents,
		RenameEventCount:   renameEvents,
		RemoveEventCount:   removeEvents,
		MaxHikeBps:         maxHikeBps,
		SummaryZh:          summaryZh,
		SummaryEn:          summaryEn,
		Metrics: map[string]any{
			"month":                monthKey,
			"observed_site_count":  observedSites,
			"sub2api_site_count":   sub2apiSites,
			"newapi_site_count":    newapiSites,
			"total_snapshot_count": snapshotCount,
			"zero_hike_site_count": zeroHikeSites,
			"hike_event_count":     hikeEvents,
			"drop_event_count":     dropEvents,
			"rename_event_count":   renameEvents,
			"remove_event_count":   removeEvents,
			"max_hike_bps":         maxHikeBps,
			"daily_event_counts":   dayEventCounts,
		},
	}
}

func pluralEN(n int, singular, plural string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}
