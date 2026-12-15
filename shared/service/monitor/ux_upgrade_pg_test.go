package monitor_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/bizerr"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/domain"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/models/modelstest"
	"github.com/origincoder-org/ratiowatch/shared/service/monitor"
	"github.com/origincoder-org/ratiowatch/shared/service/notifier"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"gorm.io/gorm"
)

const testDBURLEnv = "RATIOWATCH_TEST_DB_URL"

type uxPGHarness struct {
	db       *gorm.DB
	store    *models.Store
	notifier *notifier.Service
	monitor  *monitor.Service

	mu              sync.Mutex
	upstreamPayload string
	upstreamStatus  int
	webhookBodies   []string
	webhookURL      string
}

func (h *uxPGHarness) setUpstream(status int, payload string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.upstreamStatus = status
	h.upstreamPayload = payload
}

func (h *uxPGHarness) resetWebhooks() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.webhookBodies = nil
}

func (h *uxPGHarness) webhooks() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, len(h.webhookBodies))
	copy(out, h.webhookBodies)
	return out
}

func openUXPGHarness(t *testing.T) *uxPGHarness {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv(testDBURLEnv))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv(modelstest.DSNEnv))
	}
	if dsn == "" {
		t.Skipf("%s / %s not set", testDBURLEnv, modelstest.DSNEnv)
	}

	db := modelstest.Open(t, dsn, func(db *gorm.DB) []modelstest.Table {
		return []modelstest.Table{
			models.NewSettingsModel(db),
			models.NewSettingsLogsModel(db),
			models.NewAuthUsersModel(db),
			models.NewMonitoredSitesModel(db),
			models.NewFollowedGroupsModel(db),
			models.NewDailyGroupRatiosModel(db),
			models.NewAlertChannelsModel(db),
			models.NewAlertEventsModel(db),
			models.NewAlertDeliveriesModel(db),
			models.NewProbeLogsModel(db),
			models.NewAuditLogsModel(db),
		}
	})
	if err := models.EnsureSchemaGuards(db); err != nil {
		t.Fatalf("EnsureSchemaGuards: %v", err)
	}

	rawKey := make([]byte, 32)
	if _, err := rand.Read(rawKey); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	kr, err := cryptox.NewKeyring("k1", map[string]string{
		"k1": base64.StdEncoding.EncodeToString(rawKey),
	})
	if err != nil {
		t.Fatalf("NewKeyring: %v", err)
	}

	ctx := context.Background()
	store := models.New(models.Deps{
		DB:      db,
		Keyring: kr,
	})
	if err := store.Start(ctx); err != nil {
		t.Fatalf("store.Start: %v", err)
	}
	t.Cleanup(store.Close)

	// Enable outbound delivery in this isolated test schema (在隔离测试 schema 中启用告警外发以验证本地 httptest 推送)
	if err := models.NewSettingsModel(db).InsertOne(ctx, &models.Settings{
		Id:    models.GroupNotify + ".enabled",
		Value: "true",
	}); err != nil {
		t.Fatalf("enable notify.enabled in test schema: %v", err)
	}
	if err := store.Reload(ctx); err != nil {
		t.Fatalf("store.Reload: %v", err)
	}

	h := &uxPGHarness{
		db:             db,
		store:          store,
		upstreamStatus: http.StatusOK,
	}

	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		h.mu.Lock()
		status := h.upstreamStatus
		payload := h.upstreamPayload
		h.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(payload))
	}))
	t.Cleanup(upstreamSrv.Close)

	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.webhookBodies = append(h.webhookBodies, string(body))
		h.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	t.Cleanup(webhookSrv.Close)
	h.webhookURL = webhookSrv.URL + "/wecom"

	// Route test domain HTTP calls directly to the local httptest upstream listener (将测试域名直连本地 httptest 上游)
	upstreamAddr := upstreamSrv.Listener.Addr().String()
	probeClient := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, upstreamAddr)
			},
		},
	}

	probeSvc := probe.New(probe.WithHTTPClientForTest(probeClient, "http"))
	t.Cleanup(probeSvc.Close)
	notifierSvc := notifier.New(kr, notifier.WithHTTPClientForTest(webhookSrv.Client()))
	t.Cleanup(notifierSvc.Close)
	monSvc := monitor.New(monitor.Deps{
		DB:       db,
		Settings: store,
		Probe:    probeSvc,
		Notifier: notifierSvc,
	})
	t.Cleanup(monSvc.Close)

	h.notifier = notifierSvc
	h.monitor = monSvc
	return h
}

func boolPtr(b bool) *bool    { return &b }
func int64Ptr(v int64) *int64 { return &v }
func strPtr(s string) *string { return &s }

func TestUXUpgradeNoiseAggregationMuteAlertsProbesAndHealth_PG(t *testing.T) {
	h := openUXPGHarness(t)
	ctx := context.Background()

	// Create two users: userA prefers English notifications, userB is another tenant for isolation checks
	// (创建两个租户用户：userA 偏好英文推送，userB 用于校验跨租户隔离)
	emailA := "ux-a@example.com"
	userA := &models.AuthUsers{
		Email:      &emailA,
		Name:       "UserA",
		NotifyLang: string(domain.ResponseEnglish),
		Role:       domain.UserRoleUser,
		Status:     domain.UserActive,
	}
	if err := models.NewAuthUsersModel(h.db).InsertOne(ctx, userA); err != nil {
		t.Fatalf("insert userA: %v", err)
	}
	emailB := "ux-b@example.com"
	userB := &models.AuthUsers{
		Email:      &emailB,
		Name:       "UserB",
		NotifyLang: string(domain.ResponseChinese),
		Role:       domain.UserRoleUser,
		Status:     domain.UserActive,
	}
	if err := models.NewAuthUsersModel(h.db).InsertOne(ctx, userB); err != nil {
		t.Fatalf("insert userB: %v", err)
	}

	// Create a WeCom channel for userA (为用户 A 创建报警渠道)
	ch, err := h.monitor.CreateChannel(ctx, userA.Id, monitor.CreateChannelInput{
		Kind:       domain.ChannelKindWecom.String(),
		Name:       "Ops WeCom",
		WebhookURL: h.webhookURL,
		Enabled:    true,
	})
	if err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}

	// Verify TestChannel honors userA's notify_lang=en (验证渠道测试按用户语言发送英文模板)
	h.resetWebhooks()
	if _, err := h.monitor.TestChannel(ctx, userA.Id, ch.ID); err != nil {
		t.Fatalf("TestChannel: %v", err)
	}
	if bodies := h.webhooks(); len(bodies) != 1 || !strings.Contains(bodies[0], "Alert Channel Test Succeeded") {
		t.Fatalf("expected 1 English test webhook, got %v", bodies)
	}

	// Step 1: Create site with aggregate_alerts=false first to verify GORM does not overwrite false with default:true
	// (验证 ReviveOrInsert 能准确落库 aggregate_alerts=false，不被 GORM default:true 吞掉)
	h.setUpstream(http.StatusOK, `{"success":true,"group_ratio":{"claude-max":1.0,"gpt-4o":1.0}}`)
	site, err := h.monitor.CreateFollow(ctx, userA.Id, monitor.CreateFollowInput{
		Host:               "relay.example.com",
		Protocol:           domain.SiteProtocolNewAPI.String(),
		Groups:             []monitor.FollowGroupInput{{GroupKey: "name:claude-max", AlertThresholdMicros: int64Ptr(1_040_000)}, {GroupKey: "name:gpt-4o"}},
		ChannelIDs:         []string{ch.ID},
		Remark:             "  Primary Relay  ",
		Muted:              boolPtr(false),
		NotifyOnlyIncrease: boolPtr(true),
		MinDeltaBps:        int64Ptr(500), // 5%
		AggregateAlerts:    boolPtr(false),
	})
	if err != nil {
		t.Fatalf("CreateFollow: %v", err)
	}
	if site.Remark != "Primary Relay" || site.Muted || !site.NotifyOnlyIncrease || site.MinDeltaBps != 500 || site.AggregateAlerts {
		t.Fatalf("unexpected site config after CreateFollow: %+v", site)
	}

	// Step 2: Noise filter + threshold_exceeded priority + no-overwrite last_notified_ratio_micros
	// - gpt-4o drops 1.0 -> 0.8 (filtered by notify_only_increase)
	// - claude-max rises 1.0 -> 1.045 (+450 bps < 500 bps, BUT > threshold 1.04x -> MUST STILL EMIT threshold_exceeded!)
	// (验证：下跌被 notify_only_increase 压制；超上限即使幅度小于 min_delta_bps 也绝不被压制！)
	h.resetWebhooks()
	h.setUpstream(http.StatusOK, `{"success":true,"group_ratio":{"claude-max":1.045,"gpt-4o":0.8}}`)
	p1, err := h.monitor.ProbeSite(ctx, userA.Id, site.ID, domain.ProbeTriggerSchedule)
	if err != nil {
		t.Fatalf("ProbeSite #1: %v", err)
	}
	h.monitor.WaitDeliveries()
	if p1.AlertsTriggered != 1 {
		t.Fatalf("ProbeSite #1 AlertsTriggered = %d, want 1 (threshold_exceeded only)", p1.AlertsTriggered)
	}
	if bodies := h.webhooks(); len(bodies) != 1 || !strings.Contains(bodies[0], "Group Ratio Exceeded Threshold") || !strings.Contains(bodies[0], "Primary Relay") {
		t.Fatalf("expected 1 English threshold_exceeded alert with remark, got %v", bodies)
	}

	// Verify gpt-4o small hike (+300 bps < 500) is suppressed AND does NOT overwrite last_notified_ratio_micros
	// (验证微小上调被 min_delta_bps 过滤且不覆写 last_notified_ratio_micros)
	h.resetWebhooks()
	h.setUpstream(http.StatusOK, `{"success":true,"group_ratio":{"claude-max":1.045,"gpt-4o":1.03}}`)
	p2, err := h.monitor.ProbeSite(ctx, userA.Id, site.ID, domain.ProbeTriggerSchedule)
	if err != nil {
		t.Fatalf("ProbeSite #2: %v", err)
	}
	h.monitor.WaitDeliveries()
	if p2.AlertsTriggered != 0 {
		t.Fatalf("ProbeSite #2 AlertsTriggered = %d, want 0", p2.AlertsTriggered)
	}
	todayDate := domain.BizDate(time.Now())
	gptRow, err := models.NewDailyGroupRatiosModel(h.db).FindBySiteDateKey(ctx, site.ID, todayDate, "name:gpt-4o")
	if err != nil || gptRow == nil {
		t.Fatalf("FindBySiteDateKey gpt-4o: (%+v, %v)", gptRow, err)
	}
	if gptRow.LastNotifiedRatioMicros != nil {
		t.Fatalf("suppressed ratio_changed must NOT overwrite last_notified_ratio_micros, got %d", *gptRow.LastNotifiedRatioMicros)
	}

	// Step 3: Enable aggregate_alerts=true, trigger >=2 alerts in one round -> 2 events, strictly 1 English aggregated push, 2 sent deliveries
	// (开启同轮聚合后同轮 2 条告警：落库 2 条事件、仅发 1 次英文汇总推送、落盘 2 条 sent 投递记录)
	updatedSite, err := h.monitor.UpdateFollow(ctx, userA.Id, site.ID, monitor.UpdateFollowInput{
		AggregateAlerts: boolPtr(true),
		MinDeltaBps:     int64Ptr(0),
	})
	if err != nil || !updatedSite.AggregateAlerts || updatedSite.MinDeltaBps != 0 {
		t.Fatalf("UpdateFollow enable aggregation failed: (%+v, %v)", updatedSite, err)
	}

	h.resetWebhooks()
	h.setUpstream(http.StatusOK, `{"success":true,"group_ratio":{"claude-max":1.30,"gpt-4o":1.20}}`)
	p3, err := h.monitor.ProbeSite(ctx, userA.Id, site.ID, domain.ProbeTriggerSchedule)
	if err != nil {
		t.Fatalf("ProbeSite #3: %v", err)
	}
	h.monitor.WaitDeliveries()
	if p3.AlertsTriggered != 2 {
		t.Fatalf("ProbeSite #3 AlertsTriggered = %d, want 2", p3.AlertsTriggered)
	}
	if bodies := h.webhooks(); len(bodies) != 1 || !strings.Contains(bodies[0], "Site Alert Summary (2 alerts)") || !strings.Contains(bodies[0], "Primary Relay") {
		t.Fatalf("expected strictly 1 English aggregated webhook, got count=%d bodies=%v", len(bodies), bodies)
	}

	// Step 4: Mute site -> alert_events still persisted, 0 outbound HTTP calls, alert_deliveries status=skipped ("site muted")
	// (开启站点静音：事件照常落库，不发外网请求，投递状态记 skipped 且原因为 "site muted")
	if _, err := h.monitor.UpdateFollow(ctx, userA.Id, site.ID, monitor.UpdateFollowInput{
		Muted:  boolPtr(true),
		Remark: strPtr("Muted Relay"),
	}); err != nil {
		t.Fatalf("UpdateFollow mute: %v", err)
	}
	h.resetWebhooks()
	h.setUpstream(http.StatusOK, `{"success":true,"group_ratio":{"claude-max":1.30,"gpt-4o":1.50}}`)
	p4, err := h.monitor.ProbeSite(ctx, userA.Id, site.ID, domain.ProbeTriggerSchedule)
	if err != nil {
		t.Fatalf("ProbeSite #4 muted: %v", err)
	}
	h.monitor.WaitDeliveries()
	if p4.AlertsTriggered != 1 {
		t.Fatalf("muted site should still persist alert_events, got AlertsTriggered=%d", p4.AlertsTriggered)
	}
	if bodies := h.webhooks(); len(bodies) != 0 {
		t.Fatalf("muted site must not send outbound HTTP, got %d requests", len(bodies))
	}

	// Trigger one failed probe so probe logs have both success=true and success=false rows (制造一次失败探测以验证日志筛选)
	h.setUpstream(http.StatusBadGateway, `bad gateway`)
	_, _ = h.monitor.ProbeSite(ctx, userA.Id, site.ID, domain.ProbeTriggerSchedule)

	// Step 5: Verify ListChannels returns latest real delivery health (skipped from muted round, NOT test alert)
	// (校验渠道列表通过 DISTINCT ON 聚合返回最近真实投递健康态)
	channels, err := h.monitor.ListChannels(ctx, userA.Id)
	if err != nil || len(channels) != 1 {
		t.Fatalf("ListChannels = (%+v, %v), want 1 channel", channels, err)
	}
	if channels[0].LastDeliveryStatus != domain.DeliveryStatusSkipped.String() || channels[0].LastDeliveryError != "site muted" || channels[0].LastDeliveryAt == nil {
		t.Fatalf("unexpected channel health: %+v", channels[0])
	}

	// Soft-delete channel and verify ListAlerts still displays historical channel name & deleted flag
	// (软删渠道后校验告警历史仍能回显历史渠道名、类型与脱敏目标)
	if err := h.monitor.DeleteChannel(ctx, userA.Id, ch.ID); err != nil {
		t.Fatalf("DeleteChannel: %v", err)
	}

	alertsAll, err := h.monitor.ListAlerts(ctx, userA.Id, monitor.ListAlertsQuery{
		SiteID: site.ID,
		Page:   1,
	})
	if err != nil {
		t.Fatalf("ListAlerts all: %v", err)
	}
	if alertsAll.Total != 4 || len(alertsAll.Items) != 4 {
		t.Fatalf("ListAlerts total=%d len=%d, want 4", alertsAll.Total, len(alertsAll.Items))
	}
	if len(alertsAll.Items[0].Deliveries) != 1 ||
		alertsAll.Items[0].Deliveries[0].Status != domain.DeliveryStatusSkipped ||
		alertsAll.Items[0].Deliveries[0].LastError != "site muted" ||
		alertsAll.Items[0].Deliveries[0].ChannelName != "Ops WeCom" ||
		!alertsAll.Items[0].Deliveries[0].ChannelDeleted {
		t.Fatalf("unexpected newest alert delivery: %+v", alertsAll.Items[0])
	}

	// Filter ListAlerts by delivery_status=sent -> should return the 3 sent events (1 threshold + 2 aggregated)
	alertsSent, err := h.monitor.ListAlerts(ctx, userA.Id, monitor.ListAlertsQuery{
		DeliveryStatus: domain.DeliveryStatusSent.String(),
	})
	if err != nil || alertsSent.Total != 3 {
		t.Fatalf("ListAlerts(sent) = (total=%d, err=%v), want 3", alertsSent.Total, err)
	}

	// Cross-user isolation on ListAlerts & ListFollowProbes (校验跨租户隔离)
	alertsUserB, err := h.monitor.ListAlerts(ctx, userB.Id, monitor.ListAlertsQuery{SiteID: site.ID})
	if err != nil || alertsUserB.Total != 0 {
		t.Fatalf("userB ListAlerts = (total=%d, err=%v), want 0", alertsUserB.Total, err)
	}
	if _, err := h.monitor.ListFollowProbes(ctx, userB.Id, site.ID, monitor.ListFollowProbesQuery{}); !errors.Is(err, bizerr.SiteNotFound) {
		t.Fatalf("userB ListFollowProbes = %v, want SiteNotFound (404)", err)
	}

	probesFail, err := h.monitor.ListFollowProbes(ctx, userA.Id, site.ID, monitor.ListFollowProbesQuery{
		Success: "false",
	})
	if err != nil || probesFail.Total != 1 || len(probesFail.Items) != 1 || probesFail.Items[0].Success {
		t.Fatalf("ListFollowProbes(false) = (%+v, %v), want 1 failed probe", probesFail, err)
	}
	probesOK, err := h.monitor.ListFollowProbes(ctx, userA.Id, site.ID, monitor.ListFollowProbesQuery{
		Success: "true",
	})
	if err != nil || probesOK.Total != 5 {
		t.Fatalf("ListFollowProbes(true) = (total=%d, err=%v), want 5 successful probes", probesOK.Total, err)
	}
}
