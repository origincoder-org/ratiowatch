package monitor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

const siteErrorEventGroupKey = "__site__"

type pendingAlert struct {
	event      models.AlertEvents
	candidates []notifier.CandidateSummary
}

// shouldEmitSiteErrorAlert returns true only on the first transition into SiteStatusError so
// repeated failures while already in error stay silent until the site recovers to active.
// (仅在站点由非异常态首次切入采集异常态时返回 true，持续失败期间去重不刷屏，待恢复正常后再失败才重新触发。)
func shouldEmitSiteErrorAlert(prevStatus, nextStatus domain.SiteStatus) bool {
	return prevStatus != domain.SiteStatusError && nextStatus == domain.SiteStatusError
}

// shouldEmitRatioChangedAlert evaluates per-site noise filters (notify_only_increase and min_delta_bps)
// strictly for ratio_changed alerts. Higher-priority alerts (threshold_exceeded, group_missing,
// group_renamed, site_error) never pass through this gate.
// 0x -> non-0x moves always pass min_delta_bps because their basis-point percentage is 0 by convention.
// (仅对 ratio_changed 应用单站降噪规则；超上限、消失、改名与站点异常告警严禁被此门禁压制；0× → 非0× 豁免最小波动门槛。)
func shouldEmitRatioChangedAlert(notifyOnlyIncrease bool, minDeltaBps, baselineMicros, todayMicros, deltaBps int64) bool {
	if todayMicros == baselineMicros {
		return false
	}
	if notifyOnlyIncrease && todayMicros < baselineMicros {
		return false
	}
	if minDeltaBps > 0 {
		isZeroToNonZero := baselineMicros == 0 && todayMicros > 0
		if !isZeroToNonZero && absInt64(deltaBps) < uint64(minDeltaBps) {
			return false
		}
	}
	return true
}

// resolveAlertSkipReason determines whether outbound delivery should be skipped and why.
// Site mute takes precedence so users who explicitly muted a site always see "site muted".
// (判定是否跳过外发及脱敏原因：站点静音优先记录 "site muted"，全局关闭记录 "notify disabled"。)
func resolveAlertSkipReason(siteMuted, notifyEnabled bool) string {
	if siteMuted {
		return "site muted"
	}
	if !notifyEnabled {
		return "notify disabled"
	}
	return ""
}

// shouldAggregateAlerts returns true when per-site round aggregation is enabled and at least 2 alerts exist
// (单站开启同轮聚合且本轮待外发告警数 >= 2 时合并为 1 条摘要推送)
func shouldAggregateAlerts(aggregateEnabled bool, count int) bool {
	return aggregateEnabled && count >= 2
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

	// Rate limit manual probes (per-site 15s cooldown + per-user 10/min) after ownership check
	// (校验站点归属后对手动探测执行单站 15 秒冷却与每用户 10 次/分钟限频)
	if trigger == domain.ProbeTriggerManual {
		if err := s.checkManualProbeLimit(ctx, userID, siteID); err != nil {
			return nil, err
		}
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

		var (
			failedSite     models.MonitoredSites
			siteErrorAlert *pendingAlert
			siteChannelIDs []string
		)
		txErr := s.db.WithContext(writeCtx).Transaction(func(tx *gorm.DB) error {
			sitesModel := models.NewMonitoredSitesModel(tx)
			probeLogsModel := models.NewProbeLogsModel(tx)
			eventsModel := models.NewAlertEventsModel(tx)

			// Lock the site row so concurrent failures cannot emit duplicate site_error alerts
			// (先加行锁读取失败前状态，防止并发失败时重复发送站点异常告警)
			liveSite, err := sitesModel.FindOneByUserForUpdate(writeCtx, site.Id, userID)
			if err != nil {
				return fmt.Errorf("lock site %s before probe failure: %w", site.Id, err)
			}
			if liveSite == nil {
				return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, site.Id)
			}
			prevStatus := liveSite.Status

			updated, err := sitesModel.RecordProbeFailure(writeCtx, liveSite.Id, probedAt, safeErr, probeCfg.MaxFailStreak)
			if err != nil {
				if errors.Is(err, models.ErrConflict) {
					return fmt.Errorf("%w: site %s", bizerr.SiteNotFound, liveSite.Id)
				}
				return fmt.Errorf("record probe failure for site %s: %w", liveSite.Id, err)
			}
			if err := probeLogsModel.InsertOne(writeCtx, &models.ProbeLogs{
				RequestId:     reqID,
				SiteId:        liveSite.Id,
				TriggerSource: trigger,
				HttpStatus:    httpStatus,
				Success:       false,
				GroupCount:    0,
				DurationMs:    durationMs,
				ErrorMessage:  safeErr,
			}); err != nil {
				return fmt.Errorf("insert failed probe log for site %s: %w", liveSite.Id, err)
			}

			// Emit one deduplicated site_error alert on the transition into SiteStatusError
			// (站点首次连续失败进入异常状态时产生 1 条去重告警，恢复正常前不再重复推送)
			if shouldEmitSiteErrorAlert(prevStatus, updated.Status) {
				errEv := models.AlertEvents{
					UserId:         updated.UserId,
					RequestId:      reqID,
					SiteId:         updated.Id,
					BizDate:        domain.BizDate(probedAt),
					GroupKey:       siteErrorEventGroupKey,
					Kind:           domain.AlertKindSiteError,
					GroupName:      updated.Host,
					CandidatesJson: "[]",
					TriggeredAt:    probedAt,
				}
				if err := eventsModel.InsertOne(writeCtx, &errEv); err != nil {
					return fmt.Errorf("insert site_error alert event for site %s: %w", updated.Id, err)
				}
				siteErrorAlert = &pendingAlert{event: errEv}
				siteChannelIDs = unmarshalStringSliceJSON(updated.ChannelIds)
			}

			failedSite = *updated
			return nil
		})
		if txErr != nil {
			return nil, txErr
		}
		logx.WithContext(writeCtx).Infof("probe failed site=%s user=%s host=%s streak=%d status=%s site_error_alert=%v err=%s", site.Id, userID, site.Host, failedSite.FailStreak, failedSite.Status, siteErrorAlert != nil, safeErr)
		if siteErrorAlert != nil && len(siteChannelIDs) > 0 && s.notifier != nil {
			s.dispatchAlertsAsync(reqID, failedSite, siteChannelIDs, []pendingAlert{*siteErrorAlert}, notifyCfg.Enabled)
		}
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

				// Per-site noise filters apply ONLY to ratio_changed; when suppressed, do NOT overwrite
				// last_notified_ratio_micros so accumulated small hikes still alert once crossing min_delta_bps
				// (单站降噪仅作用于 ratio_changed，过滤时不覆写 last_notified_ratio_micros，防止多次微调累积后被吞)
				if !shouldEmitRatioChangedAlert(liveSite.NotifyOnlyIncrease, liveSite.MinDeltaBps, baseline, todayRatio, deltaBps) {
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

		baseCtx := s.bgCtx
		if baseCtx == nil {
			baseCtx = context.Background()
		}
		if reqID != "" {
			baseCtx = request.WithID(baseCtx, reqID)
		}
		loadCtx, cancelLoad := context.WithTimeout(baseCtx, postHTTPWriteTimeout)
		channels, err := models.NewAlertChannelsModel(s.db).FindEnabledByIDsAndUser(loadCtx, channelIDs, site.UserId)
		if err != nil {
			cancelLoad()
			logx.WithContext(baseCtx).Errorf("load bound alert channels for site=%s user=%s: %v", site.Id, site.UserId, err)
			return
		}
		if len(channels) == 0 {
			cancelLoad()
			return
		}

		if skipReason := resolveAlertSkipReason(site.Muted, notifyEnabled); skipReason != "" {
			cancelLoad()
			for _, item := range alerts {
				for _, ch := range channels {
					s.deliverSkippedAlert(baseCtx, reqID, site, ch, item, skipReason)
				}
			}
			return
		}

		notifyLang := s.loadUserNotifyLang(loadCtx, site.UserId)
		cancelLoad()

		// When aggregate_alerts is enabled and >=2 alerts occurred in one probe round for this site,
		// send 1 aggregated summary per channel while persisting individual alert_deliveries rows per event
		// (开启单站同轮聚合且本轮 >=2 条告警时，按渠道发 1 次汇总消息并为每条事件独立落盘投递记录)
		if shouldAggregateAlerts(site.AggregateAlerts, len(alerts)) {
			for _, ch := range channels {
				s.deliverAggregatedAlerts(baseCtx, reqID, site, ch, alerts, notifyLang)
			}
			return
		}

		// Give each individual delivery its own 15s timeout budget so one slow channel cannot starve others
		// (单条投递独立 15s 超时，不共享整批超时预算，防止慢渠道拖垮其余渠道)
		for _, item := range alerts {
			for _, ch := range channels {
				s.deliverOneAlert(baseCtx, reqID, site, ch, item, notifyLang)
			}
		}
	}()
}

func (s *Service) deliverSkippedAlert(
	baseCtx context.Context,
	reqID string,
	site models.MonitoredSites,
	ch models.AlertChannels,
	item pendingAlert,
	skipReason string,
) {
	deliveriesModel := models.NewAlertDeliveriesModel(s.db)
	eventID := item.event.Id
	skipCtx, cancelSkip := context.WithTimeout(context.WithoutCancel(baseCtx), postHTTPWriteTimeout)
	defer cancelSkip()
	row := &models.AlertDeliveries{
		UserId:       site.UserId,
		RequestId:    reqID,
		DispatchKey:  models.AlertEventDispatchKey(eventID, ch.Id),
		AlertEventId: &eventID,
		ChannelId:    ch.Id,
		ChannelKind:  ch.Kind,
		IsTest:       false,
		Status:       domain.DeliveryStatusSkipped,
		Attempts:     0,
		LastError:    skipReason,
	}
	if _, err := deliveriesModel.InsertDedup(skipCtx, row); err != nil {
		logx.WithContext(skipCtx).Errorf("insert skipped delivery event=%s channel=%s reason=%s: %v", eventID, ch.Id, skipReason, err)
	}
}

func (s *Service) deliverOneAlert(
	baseCtx context.Context,
	reqID string,
	site models.MonitoredSites,
	ch models.AlertChannels,
	item pendingAlert,
	lang domain.ResponseLanguage,
) {
	deliveriesModel := models.NewAlertDeliveriesModel(s.db)
	eventID := item.event.Id
	dispatchKey := models.AlertEventDispatchKey(eventID, ch.Id)

	initCtx, cancelInit := context.WithTimeout(context.WithoutCancel(baseCtx), postHTTPWriteTimeout)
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
	inserted, err := deliveriesModel.InsertDedup(initCtx, row)
	cancelInit()
	if err != nil {
		logx.WithContext(baseCtx).Errorf("insert pending delivery event=%s channel=%s: %v", eventID, ch.Id, err)
		return
	}
	if !inserted {
		return
	}

	// Retry transient outbound delivery failures (network/timeout/429/5xx) with bounded backoff
	// strictly outside DB transactions and without holding per-site probe locks.
	// (在事务外且不持单站探测锁的情况下，对瞬时外发失败执行有上限的退避重试，最多 3 次。)
	attempts, sendErr := sendAlertWithRetry(baseCtx, s.deliveryBackoffs, perDeliveryTimeout, func(attemptCtx context.Context) error {
		return s.notifier.SendAlertWithLang(attemptCtx, ch, site, item.event, item.candidates, lang)
	})

	writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(baseCtx), postHTTPWriteTimeout)
	defer cancelWrite()
	if sendErr != nil {
		safeErr := notifier.SafeErrorSummary(sendErr)
		logx.WithContext(writeCtx).Errorf(
			"alert delivery permanently failed delivery=%s event=%s kind=%s site=%s channel=%s attempts=%d err=%s",
			row.Id,
			eventID,
			item.event.Kind,
			site.Id,
			ch.Id,
			attempts,
			safeErr,
		)
		if uErr := deliveriesModel.UpdateOutcome(writeCtx, row.Id, domain.DeliveryStatusFailed, attempts, nil, safeErr); uErr != nil {
			logx.WithContext(writeCtx).Errorf("update failed delivery %s: %v", row.Id, uErr)
		}
		return
	}
	sentAt := s.now()
	if attempts > 1 {
		logx.WithContext(writeCtx).Infof("alert delivery recovered on retry delivery=%s event=%s site=%s channel=%s attempts=%d", row.Id, eventID, site.Id, ch.Id, attempts)
	}
	if uErr := deliveriesModel.UpdateOutcome(writeCtx, row.Id, domain.DeliveryStatusSent, attempts, &sentAt, ""); uErr != nil {
		logx.WithContext(writeCtx).Errorf("update sent delivery %s: %v", row.Id, uErr)
	}
}

type queuedAggregateDelivery struct {
	item pendingAlert
	row  models.AlertDeliveries
}

func (s *Service) deliverAggregatedAlerts(
	baseCtx context.Context,
	reqID string,
	site models.MonitoredSites,
	ch models.AlertChannels,
	alerts []pendingAlert,
	lang domain.ResponseLanguage,
) {
	deliveriesModel := models.NewAlertDeliveriesModel(s.db)
	queued := make([]queuedAggregateDelivery, 0, len(alerts))

	initCtx, cancelInit := context.WithTimeout(context.WithoutCancel(baseCtx), postHTTPWriteTimeout)
	for _, item := range alerts {
		eventID := item.event.Id
		row := models.AlertDeliveries{
			UserId:       site.UserId,
			RequestId:    reqID,
			DispatchKey:  models.AlertEventDispatchKey(eventID, ch.Id),
			AlertEventId: &eventID,
			ChannelId:    ch.Id,
			ChannelKind:  ch.Kind,
			IsTest:       false,
			Status:       domain.DeliveryStatusPending,
			Attempts:     0,
		}
		inserted, err := deliveriesModel.InsertDedup(initCtx, &row)
		if err != nil {
			logx.WithContext(baseCtx).Errorf("insert pending aggregated delivery event=%s channel=%s: %v", eventID, ch.Id, err)
			continue
		}
		if inserted {
			queued = append(queued, queuedAggregateDelivery{
				item: item,
				row:  row,
			})
		}
	}
	cancelInit()

	if len(queued) == 0 {
		return
	}

	payloadItems := make([]notifier.AlertPayloadItem, 0, len(queued))
	for _, q := range queued {
		payloadItems = append(payloadItems, notifier.AlertPayloadItem{
			Event:      q.item.event,
			Candidates: q.item.candidates,
		})
	}

	attempts, sendErr := sendAlertWithRetry(baseCtx, s.deliveryBackoffs, perDeliveryTimeout, func(attemptCtx context.Context) error {
		if len(payloadItems) == 1 {
			return s.notifier.SendAlertWithLang(attemptCtx, ch, site, payloadItems[0].Event, payloadItems[0].Candidates, lang)
		}
		return s.notifier.SendAggregatedAlertsWithLang(attemptCtx, ch, site, payloadItems, lang)
	})

	writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(baseCtx), postHTTPWriteTimeout)
	defer cancelWrite()

	if sendErr != nil {
		safeErr := notifier.SafeErrorSummary(sendErr)
		logx.WithContext(writeCtx).Errorf(
			"aggregated alert delivery permanently failed site=%s channel=%s count=%d attempts=%d err=%s",
			site.Id,
			ch.Id,
			len(queued),
			attempts,
			safeErr,
		)
		for _, q := range queued {
			if uErr := deliveriesModel.UpdateOutcome(writeCtx, q.row.Id, domain.DeliveryStatusFailed, attempts, nil, safeErr); uErr != nil {
				logx.WithContext(writeCtx).Errorf("update failed aggregated delivery %s: %v", q.row.Id, uErr)
			}
		}
		return
	}

	sentAt := s.now()
	if attempts > 1 {
		logx.WithContext(writeCtx).Infof("aggregated alert delivery recovered on retry site=%s channel=%s count=%d attempts=%d", site.Id, ch.Id, len(queued), attempts)
	}
	for _, q := range queued {
		if uErr := deliveriesModel.UpdateOutcome(writeCtx, q.row.Id, domain.DeliveryStatusSent, attempts, &sentAt, ""); uErr != nil {
			logx.WithContext(writeCtx).Errorf("update sent aggregated delivery %s: %v", q.row.Id, uErr)
		}
	}
}

// sendAlertWithRetry executes sendFn up to 1+len(backoffs) times, sleeping backoffs[i] between
// retryable failures while honoring ctx cancellation.
// (执行带上限的退避重试：仅在瞬时可重试错误时按退避间隔重试，受 ctx 取消控制并返回精确尝试次数。)
func sendAlertWithRetry(
	ctx context.Context,
	backoffs []time.Duration,
	attemptTimeout time.Duration,
	sendFn func(attemptCtx context.Context) error,
) (int, error) {
	if attemptTimeout <= 0 {
		attemptTimeout = perDeliveryTimeout
	}
	var (
		attempts int
		lastErr  error
	)
	for i := 0; i <= len(backoffs); i++ {
		if ctx.Err() != nil {
			if lastErr != nil {
				return attempts, lastErr
			}
			return attempts, ctx.Err()
		}
		attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		lastErr = sendFn(attemptCtx)
		cancel()
		attempts++
		if lastErr == nil {
			return attempts, nil
		}
		if !notifier.IsRetryableDeliveryError(lastErr) || i == len(backoffs) {
			return attempts, lastErr
		}
		wait := backoffs[i]
		if wait <= 0 {
			continue
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return attempts, lastErr
		case <-timer.C:
		}
	}
	return attempts, lastErr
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
