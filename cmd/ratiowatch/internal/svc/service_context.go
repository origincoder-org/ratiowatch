package svc

import (
	"context"
	"fmt"
	"time"

	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/config"
	"github.com/origincoder-org/ratiowatch/cmd/ratiowatch/internal/middleware"
	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/origincoder-org/ratiowatch/shared/models"
	"github.com/origincoder-org/ratiowatch/shared/redisdb"
	"github.com/origincoder-org/ratiowatch/shared/service/identity"
	"github.com/origincoder-org/ratiowatch/shared/service/monitor"
	"github.com/origincoder-org/ratiowatch/shared/service/notifier"
	"github.com/origincoder-org/ratiowatch/shared/service/probe"
	"github.com/origincoder-org/ratiowatch/shared/service/publicpool"
	"github.com/origincoder-org/ratiowatch/shared/service/publicscheduler"
	"github.com/origincoder-org/ratiowatch/shared/service/scheduler"
	"github.com/origincoder-org/ratiowatch/shared/service/turnstile"
	"github.com/origincoder-org/ratiowatch/shared/sqldb"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/httpx"
	"gorm.io/gorm"
)

// startTimeout bounds loading the first settings snapshot; failing to read the database stops the boot
// (加载首个设置快照的超时；读不了库就不启动)
const startTimeout = 30 * time.Second

type ServiceContext struct {
	Config config.Config

	Db       *gorm.DB
	Rdb      redis.UniversalClient
	Keyring  *cryptox.Keyring
	Settings *models.Store

	AuthUsers            models.AuthUsersModel
	AuthSessions         models.AuthSessionsModel
	MonitoredSites       models.MonitoredSitesModel
	FollowedGroups       models.FollowedGroupsModel
	DailyGroupRatios     models.DailyGroupRatiosModel
	AlertChannels        models.AlertChannelsModel
	AlertEvents          models.AlertEventsModel
	AlertDeliveries      models.AlertDeliveriesModel
	ProbeLogs            models.ProbeLogsModel
	PublicSites          models.PublicSitesModel
	PublicSnapshots      models.PublicSnapshotsModel
	PublicDailyRatios    models.PublicDailyRatiosModel
	PublicMonthlyReports models.PublicMonthlyReportsModel
	PublicAppeals        models.PublicAppealsModel
	AuditLogs            models.AuditLogsModel
	SettingsLogs         models.SettingsLogsModel

	Turnstile       *turnstile.Service
	Identity        *identity.Service
	Probe           *probe.Service
	Notifier        *notifier.Service
	Monitor         *monitor.Service
	Scheduler       *scheduler.Service
	PublicPool      *publicpool.Service
	PublicScheduler *publicscheduler.Service

	GzipMiddleware  rest.Middleware
	AuthMiddleware  rest.Middleware
	AdminMiddleware rest.Middleware
}

// NewServiceContext assembles in three stages: models, then services, then middlewares; any failure stops the boot
// (三段式装配：模型、service、中间件；任何一步失败都不启动)
func NewServiceContext(c config.Config) *ServiceContext {
	httpx.SetValidator(requestValidator{v: newValidator()})

	s := &ServiceContext{
		Config: c,
	}
	logx.Must(s.InitModels())
	logx.Must(s.InitServices())
	s.InitMiddlewares()
	return s
}

// InitModels opens the database and Redis, builds the models and creates the tables; the only place model fields are written
// (打开数据库和 Redis、构造模型并建表；模型字段只在这里赋值)
func (s *ServiceContext) InitModels() error {
	c := s.Config
	if err := c.Validate(); err != nil {
		return fmt.Errorf("validate config: %w", err)
	}
	var err error
	if s.Keyring, err = cryptox.NewKeyring(c.Secrets.Current, c.Secrets.Keys); err != nil {
		return fmt.Errorf("key ring: %w", err)
	}
	if s.Db, err = sqldb.Open(c.Database); err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	if s.Rdb, err = redisdb.New(c.Redis); err != nil {
		return fmt.Errorf("open redis: %w", err)
	}

	s.AuthUsers = models.NewAuthUsersModel(s.Db)
	s.AuthSessions = models.NewAuthSessionsModel(s.Db)
	s.MonitoredSites = models.NewMonitoredSitesModel(s.Db)
	s.FollowedGroups = models.NewFollowedGroupsModel(s.Db)
	s.DailyGroupRatios = models.NewDailyGroupRatiosModel(s.Db)
	s.AlertChannels = models.NewAlertChannelsModel(s.Db)
	s.AlertEvents = models.NewAlertEventsModel(s.Db)
	s.AlertDeliveries = models.NewAlertDeliveriesModel(s.Db)
	s.ProbeLogs = models.NewProbeLogsModel(s.Db)
	s.PublicSites = models.NewPublicSitesModel(s.Db)
	s.PublicSnapshots = models.NewPublicSnapshotsModel(s.Db)
	s.PublicDailyRatios = models.NewPublicDailyRatiosModel(s.Db)
	s.PublicMonthlyReports = models.NewPublicMonthlyReportsModel(s.Db)
	s.PublicAppeals = models.NewPublicAppealsModel(s.Db)
	s.AuditLogs = models.NewAuditLogsModel(s.Db)
	s.SettingsLogs = models.NewSettingsLogsModel(s.Db)

	if !c.Database.AutoMigrate {
		return nil
	}
	// Every model must be listed here, or its table is never created (每个模型都要登记在这里，否则不会建表)
	tables := []interface{ CreateTable() error }{
		models.NewSettingsModel(s.Db),
		s.AuthUsers,
		s.AuthSessions,
		s.MonitoredSites,
		s.FollowedGroups,
		s.DailyGroupRatios,
		s.AlertChannels,
		s.AlertEvents,
		s.AlertDeliveries,
		s.ProbeLogs,
		s.PublicSites,
		s.PublicSnapshots,
		s.PublicDailyRatios,
		s.PublicMonthlyReports,
		s.PublicAppeals,
		s.AuditLogs,
		s.SettingsLogs,
	}
	if err := models.PrepareSchema(s.Db, tables...); err != nil {
		return fmt.Errorf("prepare schema: %w", err)
	}
	return nil
}

// InitServices starts the settings store, derives/preserves auth.pepper, seeds unset RATIOWATCH_*
// env defaults, builds all RatioWatch domain services reading live Settings.Now(), and starts schedulers.
// (启动设置存储、保障 auth.pepper 兼容落库、按 Seed-if-unset 初始化环境变量并装配全部实时读取 Settings.Now() 的领域服务。)
func (s *ServiceContext) InitServices() error {
	s.Settings = models.New(models.Deps{
		DB:      s.Db,
		Rdb:     s.Rdb,
		Keyring: s.Keyring,
	})
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()

	// Start first, then ensure auth.pepper (preserving existing rows or deriving compatibly from Secrets),
	// then seed unset RATIOWATCH_* env defaults (先 Start，再保障 auth.pepper 兼容落库，最后执行环境变量 Seed-if-unset)
	if err := s.Settings.Start(ctx); err != nil {
		return fmt.Errorf("start settings: %w", err)
	}
	if err := s.Settings.EnsureAuthPepper(ctx, s.Config.Secrets.Keys); err != nil {
		return fmt.Errorf("ensure auth.pepper: %w", err)
	}
	if err := s.Settings.SeedEnvDefaults(ctx); err != nil {
		return fmt.Errorf("seed env defaults: %w", err)
	}
	if s.Settings.Now().Turnstile().Misconfigured {
		logx.Errorf("turnstile configuration is incomplete or invalid; auth verification will fail closed")
	}

	proxyProvider := func() models.ProxySettings {
		return s.Settings.Now().Proxy()
	}

	s.Turnstile = turnstile.New(turnstile.Deps{
		Settings: s.Settings,
	})
	s.Identity = identity.New(identity.Deps{
		DB:        s.Db,
		Rdb:       s.Rdb,
		Settings:  s.Settings,
		Turnstile: s.Turnstile,
	})
	adminCfg := s.Config.EffectiveAdmin()
	if _, err := s.Identity.EnsureBootstrapAdmin(ctx, identity.BootstrapAdminInput{
		Email:    adminCfg.Email,
		Password: adminCfg.Password,
		Name:     adminCfg.Name,
	}); err != nil {
		return fmt.Errorf("ensure bootstrap admin: %w", err)
	}
	s.Probe = probe.New(probe.WithProxyProvider(proxyProvider))
	s.Notifier = notifier.New(s.Keyring, notifier.WithProxyProvider(proxyProvider))
	s.Monitor = monitor.New(monitor.Deps{
		DB:       s.Db,
		Rdb:      s.Rdb,
		Settings: s.Settings,
		Probe:    s.Probe,
		Notifier: s.Notifier,
	})
	s.Scheduler = scheduler.New(scheduler.Deps{
		DB:       s.Db,
		Rdb:      s.Rdb,
		Settings: s.Settings,
		Monitor:  s.Monitor,
	})
	s.Scheduler.Start()

	s.PublicPool = publicpool.New(publicpool.Deps{
		DB:        s.Db,
		Rdb:       s.Rdb,
		Settings:  s.Settings,
		Probe:     s.Probe,
		Turnstile: s.Turnstile,
	})
	s.PublicScheduler = publicscheduler.New(publicscheduler.Deps{
		DB:         s.Db,
		Rdb:        s.Rdb,
		Settings:   s.Settings,
		PublicPool: s.PublicPool,
	})
	s.PublicScheduler.Start()
	return nil
}

// InitMiddlewares builds the middlewares the route groups name; the only place they are written
// (构造路由分组引用的中间件；中间件字段只在这里赋值)
func (s *ServiceContext) InitMiddlewares() {
	s.GzipMiddleware = middleware.NewGzipMiddleware().Handle
	s.AuthMiddleware = middleware.NewAuthMiddleware(s.Identity).Handle
	s.AdminMiddleware = middleware.NewAdminMiddleware().Handle
}

// Close stops background workers before draining deliveries and closing Settings/Redis/DB handles
// (先停止定时调度器并等待在途告警投递完成，再依次关闭代理连接池、设置存储、Redis 与数据库连接)
func (s *ServiceContext) Close() {
	if s.PublicScheduler != nil {
		s.PublicScheduler.Stop()
	}
	if s.Scheduler != nil {
		s.Scheduler.Stop()
	}
	if s.Monitor != nil {
		s.Monitor.Close()
	}
	if s.Probe != nil {
		s.Probe.Close()
	}
	if s.Notifier != nil {
		s.Notifier.Close()
	}
	if s.Turnstile != nil {
		s.Turnstile.Close()
	}
	if s.Settings != nil {
		s.Settings.Close()
	}
	if s.Rdb != nil {
		if err := s.Rdb.Close(); err != nil {
			logx.Errorf("close redis: %v", err)
		}
	}
	if s.Db != nil {
		if err := sqldb.Close(s.Db); err != nil {
			logx.Errorf("close database: %v", err)
		}
	}
}
