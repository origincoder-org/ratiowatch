package monitor

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/redislock"
	"github.com/origincoder-org/ratiowatch/shared/request"
	"github.com/origincoder-org/ratiowatch/shared/service/notifier"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type pendingAlert struct {
	event      models.AlertEvents
	candidates []notifier.CandidateSummary
}

// ProbeSite runs one live upstream probe outside DB transactions for a site owned by userID,
// atomically records daily ratio overwrites and threshold/change/rename/missing alerts inside one
// transaction, and dispatches outbound notifications strictly after commit scoped to site.UserId.
// (按用户归属在事务外探测上游，单事务内覆盖写入当日快照并判定阈值超限合并防刷、sub2api 改名推送与全协议消失告警，
// 提交后严格按站点所属用户异步投递通知。)
func (s *Service) ProbeSite(ctx context.Context, userID, siteID string, trigger domain.ProbeTrigger) (*ProbeSiteOutput, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, bizerr.Unauthorized
	}
	if !trigger.Valid() {
		trigger = domain.ProbeTriggerManual
	}

	// Enforce tenant ownership before acquiring any distributed lock so cross-user probes return 404 immediately
	// (抢锁前先校验站点归属，跨用户探测直接返回 404 且不争用他人站点锁)
	site, err := models.NewMonitoredSitesModel(s.db).FindOneByUser(ctx, siteID, userID)
	if err != nil {
		return nil, fmt.Errorf("find site %s for probe: %w", siteID, err)
	}
	if site == nil {
		return nil, fmt.Errorf("%w: site %s", bizerr.SiteNotFound, siteID)
	}

	// Coordinate manual probes with the background scheduler using the same per-site Redis lock
	// (手动探测与后台轮询共用单站分布式锁；定时轮询由 scheduler 持有该锁，避免重入死锁)
	if s.rdb != nil && trigger == domain.ProbeTriggerManual {
		dl := redislock.New(s.rdb, ProbeLockKey(siteID), redislock.DefaultTTL)
		lockCtx, cancelLock := context.WithTimeout(ctx, manualLockWait)
		lockErr := dl.Lock(lockCtx)
		cancelLock()
		if lockErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: probe already in progress for site %s", bizerr.Conflict, siteID)
		}
		defer func() {
			unlockCtx, cancelUnlock := context.WithTimeout(context.Background(), unlockTimeout)
			defer cancelUnlock()
			if uErr := dl.Unlock(unlockCtx); uErr != nil {
				logx.WithContext(ctx).Errorf("manual probe release lock site=%s: %v", siteID, uErr)
			}
		}()
	}

	probeCfg := s.probeSettings()
	notifyCfg := s.notifySettings()
	reqID := request.IDFrom(ctx)

	// Outbound HTTP fetch happens strictly outside any DB transaction using the site's proxy_mode
	// (严禁在事务内发起外部 HTTP 请求，并按单站 proxy_mode 路由出站流量)
	res, fetchErr := s.probe.FetchWithProxy(ctx, site.Host, site.Protocol, site.RatioPath, effectiveProxyMode(site.ProxyMode), probeCfg.Timeout)
	probedAt := s.now()

	if res != nil && res.RetryAfter > 0 {
		backoff := res.RetryAfter
		if backoff > maxBackoffCap {
			backoff = maxBackoffCap
		}
		logx.WithContext(ctx).Infof("probe upstream rate limited site=%s host=%s status=%d retry_after=%s", site.Id, site.Host, res.HTTPStatus, backoff)
		if s.rdb != nil {
			bctx, cancelBackoff := context.WithTimeout(context.WithoutCancel(ctx), postHTTPWriteTimeout)
			if rErr := s.rdb.Set(bctx, ProbeBackoffKey(site.Id), probedAt.Add(backoff).Unix(), backoff).Err(); rErr != nil {
				logx.WithContext(ctx).Errorf("set probe backoff site=%s: %v", site.Id, rErr)
			}
			cancelBackoff()
		}
	}

	if fetchErr != nil {
		httpStatus := 0
		var durationMs int64
		if res != nil {
			httpStatus = res.HTTPStatus
			durationMs = res.Duration.Milliseconds()
		}
		safeErr := probe.SafeErrorSummary(fetchErr, httpStatus)
		// Detach from caller cancellation so failure streak and probe_logs are never lost on client disconnect
		// (使用 WithoutCancel 落库失败计数与排查日志，防止客户端断连导致状态与日志丢失)
		writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), postHTTPWriteTimeout)
		defer cancelWrite()

		var failedSite models.MonitoredSites
		txErr := s.db.WithContext(writeCtx).Transaction(func(tx *gorm.DB) error {
			sitesModel := models.NewMonitoredSitesModel(tx)
			probeLogsModel := models.NewProbeLogsModel(tx)

			updated, err := sitesModel.RecordProbeFailure(writeCtx, site.Id, probedAt, safeErr, probeCfg.MaxFailStreak)
			if err != nil {
				if errors.Is(err, models.ErrConflict) {
					return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, site.Id)
				}
				return fmt.Errorf("record probe failure for site %s: %w", site.Id, err)
			}
			if err := probeLogsModel.InsertOne(writeCtx, &models.ProbeLogs{
				RequestId:     reqID,
				SiteId:        site.Id,
				TriggerSource: trigger,
				HttpStatus:    httpStatus,
				Success:       false,
				GroupCount:    0,
				DurationMs:    durationMs,
				ErrorMessage:  safeErr,
			}); err != nil {
				return fmt.Errorf("insert failed probe log for site %s: %w", site.Id, err)
			}
			failedSite = *updated
			return nil
		})
		if txErr != nil {
			return nil, txErr
		}
		logx.WithContext(writeCtx).Infof("probe failed site=%s user=%s host=%s streak=%d status=%s err=%s", site.Id, userID, site.Host, failedSite.FailStreak, failedSite.Status, safeErr)
		return nil, fetchErr
	}

	latestJSON, err := sonic.ConfigStd.MarshalToString(res.Groups)
	if err != nil {
		return nil, fmt.Errorf("marshal latest groups for site %s: %w", site.Id, err)
	}

	bizDate := domain.BizDate(probedAt)
	yesterdayDate := domain.YesterdayBizDate(probedAt)
	fetchedByKey := make(map[string]probe.Group, len(res.Groups))
	for _, g := range res.Groups {
		fetchedByKey[g.GroupKey] = g
	}

	var (
		pendingAlerts []pendingAlert
		channelIDs    []string
		committedSite models.MonitoredSites
	)

	// Detach post-HTTP commit from client cancellation so a completed upstream fetch always finishes persisting
	// (上游探测已成功，事务落库使用 WithoutCancel 防止客户端提前断开导致结果丢弃)
	writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), 2*postHTTPWriteTimeout)
	defer cancelWrite()

	err = s.db.WithContext(writeCtx).Transaction(func(tx *gorm.DB) error {
		sitesModel := models.NewMonitoredSitesModel(tx)
		groupsModel := models.NewFollowedGroupsModel(tx)
		dailyModel := models.NewDailyGroupRatiosModel(tx)
		eventsModel := models.NewAlertEventsModel(tx)
		probeLogsModel := models.NewProbeLogsModel(tx)

		liveSite, err := sitesModel.FindOneByUser(writeCtx, site.Id, userID)
		if err != nil {
			return fmt.Errorf("reload site %s inside probe tx: %w", site.Id, err)
		}
		if liveSite == nil {
			return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, site.Id)
		}
		committedSite = *liveSite
		channelIDs = unmarshalStringSliceJSON(liveSite.ChannelIds)

		if err := sitesModel.RecordProbeSuccess(writeCtx, liveSite.Id, probedAt, latestJSON); err != nil {
			if errors.Is(err, models.ErrConflict) {
				return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, liveSite.Id)
			}
			return fmt.Errorf("record probe success for site %s: %w", liveSite.Id, err)
		}

		if err := probeLogsModel.InsertOne(writeCtx, &models.ProbeLogs{
			RequestId:     reqID,
			SiteId:        liveSite.Id,
			TriggerSource: trigger,
			HttpStatus:    res.HTTPStatus,
			Success:       true,
			GroupCount:    len(res.Groups),
			DurationMs:    res.Duration.Milliseconds(),
		}); err != nil {
			return fmt.Errorf("insert probe log for site %s: %w", liveSite.Id, err)
		}

		// Overwrite today's snapshot for every upstream group while preserving first_ratio_micros and dedup markers
		// (覆盖写今日全部分组快照，保留首采值与防刷记录)
		todayByKey := make(map[string]models.DailyGroupRatios, len(res.Groups))
		for _, g := range res.Groups {
			snap := &models.DailyGroupRatios{
				SnapshotKey:      models.DailyRatioSnapshotKey(liveSite.Id, bizDate, g.GroupKey),
				SiteId:           liveSite.Id,
				BizDate:          bizDate,
				GroupKey:         g.GroupKey,
				GroupName:        g.Name,
				FirstRatioMicros: g.RatioMicros,
				RatioMicros:      g.RatioMicros,
			}
			if err := dailyModel.UpsertTodayOverwrite(writeCtx, snap); err != nil {
				return fmt.Errorf("upsert today ratio site=%s group=%s: %w", liveSite.Id, g.GroupKey, err)
			}
			todayByKey[g.GroupKey] = *snap
		}

		yesterdayRows, err := dailyModel.ListBySiteAndDate(writeCtx, liveSite.Id, yesterdayDate)
		if err != nil {
			return fmt.Errorf("list yesterday ratios site=%s: %w", liveSite.Id, err)
		}
		yesterdayByKey := make(map[string]models.DailyGroupRatios, len(yesterdayRows))
		for _, r := range yesterdayRows {
			yesterdayByKey[r.GroupKey] = r
		}

		followed, err := groupsModel.ListBySiteAndUser(writeCtx, liveSite.Id, liveSite.UserId)
		if err != nil {
			return fmt.Errorf("list followed groups site=%s: %w", liveSite.Id, err)
		}
		followedKeys := make(map[string]struct{}, len(followed))
		for _, fg := range followed {
			followedKeys[fg.GroupKey] = struct{}{}
		}

		for _, fg := range followed {
			fetched, present := fetchedByKey[fg.GroupKey]
			if present {
				if fg.Status == domain.GroupStatusMissing {
					if _, err := groupsModel.MarkActive(writeCtx, fg.Id); err != nil {
						return fmt.Errorf("restore missing group %s to active: %w", fg.Id, err)
					}
					fg.Status = domain.GroupStatusActive
				}

				todayRow := todayByKey[fg.GroupKey]
				baseline := todayRow.FirstRatioMicros
				hasYesterday := false
				if yRow, ok := yesterdayByKey[fg.GroupKey]; ok {
					baseline = yRow.RatioMicros
					hasYesterday = true
				}
				todayRatio := todayRow.RatioMicros
				deltaBps := domain.CalcDeltaBps(baseline, todayRatio)

				// B. sub2api group rename immediate alert: stable group_key matched with a new display name
				// (sub2api 分组改名即时提醒：同 group_key 下游名称变化时落库更新并立刻产生改名提醒事件)
				if liveSite.Protocol == domain.SiteProtocolSub2API && fg.DisplayName != fetched.Name {
					prevName := fg.DisplayName
					if err := groupsModel.UpdateDisplayName(writeCtx, fg.Id, fetched.Name, prevName); err != nil {
						return fmt.Errorf("update renamed sub2api group %s: %w", fg.Id, err)
					}
					fg.PreviousName = prevName
					fg.DisplayName = fetched.Name

					renameEv := models.AlertEvents{
						UserId:               liveSite.UserId,
						RequestId:            reqID,
						SiteId:               liveSite.Id,
						BizDate:              bizDate,
						GroupKey:             fg.GroupKey,
						Kind:                 domain.AlertKindGroupRenamed,
						GroupName:            fg.DisplayName,
						PreviousName:         fg.PreviousName,
						BaselineRatioMicros:  baseline,
						TodayRatioMicros:     todayRatio,
						DeltaBps:             deltaBps,
						HasYesterdayBaseline: hasYesterday,
						CandidatesJson:       "[]",
						TriggeredAt:          probedAt,
					}
					if err := eventsModel.InsertOne(writeCtx, &renameEv); err != nil {
						return fmt.Errorf("insert group_renamed alert event: %w", err)
					}
					pendingAlerts = append(pendingAlerts, pendingAlert{event: renameEv})
				}

				// A. Upper threshold alert with same-pass merge deduplication
				// (分组上限阈值超限告警：即使同轮兼有基线涨跌也合并为这一条并同步更新两项防刷标记，严禁双发刷屏)
				if fg.Status == domain.GroupStatusActive && fg.AlertThresholdMicros != nil && *fg.AlertThresholdMicros > 0 && todayRatio > *fg.AlertThresholdMicros {
					if todayRow.LastThresholdAlertedRatioMicros == nil || *todayRow.LastThresholdAlertedRatioMicros != todayRatio {
						if err := dailyModel.UpdateBothNotifiedRatios(writeCtx, liveSite.Id, bizDate, fg.GroupKey, todayRatio); err != nil {
							return fmt.Errorf("update both notified ratios site=%s group=%s: %w", liveSite.Id, fg.GroupKey, err)
						}
						thresholdVal := *fg.AlertThresholdMicros
						ev := models.AlertEvents{
							UserId:               liveSite.UserId,
							RequestId:            reqID,
							SiteId:               liveSite.Id,
							BizDate:              bizDate,
							GroupKey:             fg.GroupKey,
							Kind:                 domain.AlertKindThresholdExceeded,
							GroupName:            fg.DisplayName,
							PreviousName:         fg.PreviousName,
							BaselineRatioMicros:  baseline,
							TodayRatioMicros:     todayRatio,
							ThresholdRatioMicros: &thresholdVal,
							DeltaBps:             deltaBps,
							HasYesterdayBaseline: hasYesterday,
							CandidatesJson:       "[]",
							TriggeredAt:          probedAt,
						}
						if err := eventsModel.InsertOne(writeCtx, &ev); err != nil {
							return fmt.Errorf("insert threshold_exceeded alert event: %w", err)
						}
						pendingAlerts = append(pendingAlerts, pendingAlert{event: ev})
					}
					continue
				}

				// Reset threshold dedup marker once the ratio returns to or below the cap (or threshold was cleared)
				// (未设阈值或倍率回落至上限及以下时清空超限防刷状态，确保再次冲破上限时可重新告警)
				if todayRow.LastThresholdAlertedRatioMicros != nil {
					if err := dailyModel.ClearLastThresholdAlertedRatio(writeCtx, liveSite.Id, bizDate, fg.GroupKey); err != nil {
						return fmt.Errorf("clear last threshold alerted ratio site=%s group=%s: %w", liveSite.Id, fg.GroupKey, err)
					}
				}

				// Clear last_notified_ratio_micros when the ratio returns to baseline so a later re-deviation alerts again
				// (当日倍率回落至基线时清空上次告警值，使「涨→回落→再涨」可重新告警)
				if todayRatio == baseline {
					if todayRow.LastNotifiedRatioMicros != nil {
						if err := dailyModel.ClearLastNotifiedRatio(writeCtx, liveSite.Id, bizDate, fg.GroupKey); err != nil {
							return fmt.Errorf("clear last notified ratio site=%s group=%s: %w", liveSite.Id, fg.GroupKey, err)
						}
					}
					continue
				}

				// Anti-spam rule: alert only when deviated from baseline AND not yet notified for this exact ratio today
				// (防刷规则：仅当偏离基线且当日尚未以该微倍率告警过时触发告警)
				if todayRow.LastNotifiedRatioMicros == nil || *todayRow.LastNotifiedRatioMicros != todayRatio {
					if err := dailyModel.UpdateLastNotifiedRatio(writeCtx, liveSite.Id, bizDate, fg.GroupKey, todayRatio); err != nil {
						return fmt.Errorf("update last notified ratio site=%s group=%s: %w", liveSite.Id, fg.GroupKey, err)
					}
					ev := models.AlertEvents{
						UserId:               liveSite.UserId,
						RequestId:            reqID,
						SiteId:               liveSite.Id,
						BizDate:              bizDate,
						GroupKey:             fg.GroupKey,
						Kind:                 domain.AlertKindRatioChanged,
						GroupName:            fg.DisplayName,
						PreviousName:         fg.PreviousName,
						BaselineRatioMicros:  baseline,
						TodayRatioMicros:     todayRatio,
						DeltaBps:             deltaBps,
						HasYesterdayBaseline: hasYesterday,
						CandidatesJson:       "[]",
						TriggeredAt:          probedAt,
					}
					if err := eventsModel.InsertOne(writeCtx, &ev); err != nil {
						return fmt.Errorf("insert ratio_changed alert event: %w", err)
					}
					pendingAlerts = append(pendingAlerts, pendingAlert{event: ev})
				}
				continue
			}

			// C. Full-protocol missing/delisted group detection (guarded by len(res.Groups) >= 1 against empty payloads)
			// (全协议分组下架/消失判定，覆盖 sub2api 与 newapi，受 len(res.Groups) >= 1 保护防止空包误杀)
			if len(res.Groups) >= 1 {
				marked, err := groupsModel.MarkMissing(writeCtx, fg.Id)
				if err != nil {
					return fmt.Errorf("mark group %s missing: %w", fg.Id, err)
				}
				if marked {
					cands := computeCandidates(res.Groups, followedKeys)
					candJSON, err := sonic.ConfigStd.MarshalToString(cands)
					if err != nil {
						return fmt.Errorf("marshal missing candidates: %w", err)
					}
					var baseline int64
					hasYesterday := false
					if yRow, ok := yesterdayByKey[fg.GroupKey]; ok {
						baseline = yRow.RatioMicros
						hasYesterday = true
					}
					ev := models.AlertEvents{
						UserId:               liveSite.UserId,
						RequestId:            reqID,
						SiteId:               liveSite.Id,
						BizDate:              bizDate,
						GroupKey:             fg.GroupKey,
						Kind:                 domain.AlertKindGroupMissing,
						GroupName:            fg.DisplayName,
						PreviousName:         fg.PreviousName,
						BaselineRatioMicros:  baseline,
						TodayRatioMicros:     0,
						DeltaBps:             0,
						HasYesterdayBaseline: hasYesterday,
						CandidatesJson:       candJSON,
						TriggeredAt:          probedAt,
					}
					if err := eventsModel.InsertOne(writeCtx, &ev); err != nil {
						return fmt.Errorf("insert group_missing alert event: %w", err)
					}
					summaries := make([]notifier.CandidateSummary, 0, len(cands))
					for _, c := range cands {
						summaries = append(summaries, notifier.CandidateSummary{
							Name:        c.Name,
							RatioMicros: c.RatioMicros,
						})
					}
					pendingAlerts = append(pendingAlerts, pendingAlert{
						event:      ev,
						candidates: summaries,
					})
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	logx.WithContext(writeCtx).Infof("probe succeeded site=%s user=%s host=%s groups=%d alerts=%d", committedSite.Id, committedSite.UserId, committedSite.Host, len(res.Groups), len(pendingAlerts))

	// Clear any stale Retry-After backoff once the upstream recovers (上游恢复后立即清除旧退避键)
	if s.rdb != nil {
		bctx, cancelClear := context.WithTimeout(context.Background(), postHTTPWriteTimeout)
		_ = s.rdb.Del(bctx, ProbeBackoffKey(site.Id)).Err()
		cancelClear()
	}

	// D. Dispatch outbound notifications strictly AFTER transaction commit, scoped to site.UserId
	// (事务提交后再异步投递告警，且仅读取同一 site.UserId 下已启用的绑定渠道，严防跨租户串台)
	if len(pendingAlerts) > 0 && len(channelIDs) > 0 && s.notifier != nil {
		s.dispatchAlertsAsync(reqID, committedSite, channelIDs, pendingAlerts, notifyCfg.Enabled)
	}

	siteView, err := s.loadFollowedSiteView(writeCtx, userID, site.Id)
	if err != nil {
		return nil, err
	}
	return &ProbeSiteOutput{
		Site:            *siteView,
		GroupCount:      len(res.Groups),
		AlertsTriggered: len(pendingAlerts),
		ProbedAt:        probedAt,
	}, nil
}

func (s *Service) dispatchAlertsAsync(
	reqID string,
	site models.MonitoredSites,
	channelIDs []string,
	alerts []pendingAlert,
	notifyEnabled bool,
) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			if p := recover(); p != nil {
				logx.Errorf("alert dispatch goroutine panic site=%s: %v", site.Id, p)
			}
		}()

		baseCtx := context.Background()
		if reqID != "" {
			baseCtx = request.WithID(baseCtx, reqID)
		}
		loadCtx, cancelLoad := context.WithTimeout(baseCtx, postHTTPWriteTimeout)
		channels, err := models.NewAlertChannelsModel(s.db).FindEnabledByIDsAndUser(loadCtx, channelIDs, site.UserId)
		cancelLoad()
		if err != nil {
			logx.WithContext(baseCtx).Errorf("load bound alert channels for site=%s user=%s: %v", site.Id, site.UserId, err)
			return
		}

		// Give each individual delivery its own 15s timeout budget so one slow channel cannot starve others
		// (单条投递独立 15s 超时，不共享整批超时预算，防止慢渠道拖垮其余渠道)
		for _, item := range alerts {
			for _, ch := range channels {
				s.deliverOneAlert(baseCtx, reqID, site, ch, item, notifyEnabled)
			}
		}
	}()
}

func (s *Service) deliverOneAlert(
	baseCtx context.Context,
	reqID string,
	site models.MonitoredSites,
	ch models.AlertChannels,
	item pendingAlert,
	notifyEnabled bool,
) {
	ctx, cancel := context.WithTimeout(baseCtx, perDeliveryTimeout)
	defer cancel()

	deliveriesModel := models.NewAlertDeliveriesModel(s.db)
	eventID := item.event.Id
	dispatchKey := models.AlertEventDispatchKey(eventID, ch.Id)

	if !notifyEnabled {
		row := &models.AlertDeliveries{
			UserId:       site.UserId,
			RequestId:    reqID,
			DispatchKey:  dispatchKey,
			AlertEventId: &eventID,
			ChannelId:    ch.Id,
			ChannelKind:  ch.Kind,
			IsTest:       false,
			Status:       domain.DeliveryStatusSkipped,
			Attempts:     0,
			LastError:    "notify disabled",
		}
		if _, err := deliveriesModel.InsertDedup(ctx, row); err != nil {
			logx.WithContext(ctx).Errorf("insert skipped delivery event=%s channel=%s: %v", eventID, ch.Id, err)
		}
		return
	}

	row := &models.AlertDeliveries{
		UserId:       site.UserId,
		RequestId:    reqID,
		DispatchKey:  dispatchKey,
		AlertEventId: &eventID,
		ChannelId:    ch.Id,
		ChannelKind:  ch.Kind,
		IsTest:       false,
		Status:       domain.DeliveryStatusPending,
		Attempts:     0,
	}
	inserted, err := deliveriesModel.InsertDedup(ctx, row)
	if err != nil {
		logx.WithContext(ctx).Errorf("insert pending delivery event=%s channel=%s: %v", eventID, ch.Id, err)
		return
	}
	if !inserted {
		return
	}

	sendErr := s.notifier.SendAlert(ctx, ch, site, item.event, item.candidates)

	writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(baseCtx), postHTTPWriteTimeout)
	defer cancelWrite()
	if sendErr != nil {
		safeErr := notifier.SafeErrorSummary(sendErr)
		if uErr := deliveriesModel.UpdateOutcome(writeCtx, row.Id, domain.DeliveryStatusFailed, 1, nil, safeErr); uErr != nil {
			logx.WithContext(writeCtx).Errorf("update failed delivery %s: %v", row.Id, uErr)
		}
		return
	}
	sentAt := s.now()
	if uErr := deliveriesModel.UpdateOutcome(writeCtx, row.Id, domain.DeliveryStatusSent, 1, &sentAt, ""); uErr != nil {
		logx.WithContext(writeCtx).Errorf("update sent delivery %s: %v", row.Id, uErr)
	}
}

// computeCandidates returns upstream groups present in latest that are not currently followed on the site
// (筛出最近一次探测存在但未被该站活跃关注的候选新分组)
func computeCandidates(latest []probe.Group, followedKeys map[string]struct{}) []probe.Group {
	out := make([]probe.Group, 0)
	for _, g := range latest {
		if _, followed := followedKeys[g.GroupKey]; !followed {
			out = append(out, g)
		}
	}
	return out
}
