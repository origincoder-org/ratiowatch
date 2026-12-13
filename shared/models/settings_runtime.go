package models

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/origincoder-org/ratiowatch/shared/cryptox"
	"github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// VersionKey is bumped after every save; instances reload when it changes. Project-prefixed
// to avoid colliding with other workloads sharing one local Redis instance.
// (每次保存后加一；实例发现它变了就重载。带项目前缀，避免与本机共享 Redis 的其他项目撞键。)
const VersionKey = "rw:settings:version"

const (
	defaultPollInterval        = 10 * time.Second
	forceReloadAfter           = 60 * time.Second // Reload even if the version did not move, so a lost version bump heals itself (版本号没变也重载，丢失的版本号加一最多这么久自愈)
	authPepperDerivationDomain = "ratiowatch:auth:pepper:v1"
	authPepperEnvKey           = "RATIOWATCH_AUTH_PEPPER"
	authPepperSettingID        = "auth.pepper"
	minAuthPepperLen           = 32
	secretKeyBytes             = 32
)

// aad binds a sealed value to its row, so a ciphertext copied onto another setting cannot
// be opened there (把密文绑定到所在行，复制到别的设置项上解不开)
func aad(id string) string { return "setting:" + id }

// Deps are the collaborators of the store (依赖)
type Deps struct {
	DB           *gorm.DB
	Rdb          redis.UniversalClient
	Keyring      *cryptox.Keyring
	PollInterval time.Duration // Version poll period, default 10s (版本轮询周期，默认 10 秒)
}

// Store serves the live settings snapshot. The snapshot is an in-process copy
// on purpose: settings are read on hot paths (every request), updates must reach
// every instance, and a Redis outage must not switch features off, so it is
// reloaded from the database on a version bump rather than read through the cache.
// (提供当前设置快照。快照刻意放在进程内：设置在热路径上读（每次请求），更新要传到每个实例，
// Redis 故障时也不能把功能关掉，所以按版本号从数据库重载，而不是走读缓存。)
type Store struct {
	SettingsModel
	Deps

	cur      atomic.Pointer[Snapshot]
	reloadMu sync.Mutex // Serializes reloads so an older read never replaces a newer one (串行重载，旧读取不会覆盖新结果)
	syncMu   sync.Mutex // Guards seen (保护 seen)
	seen     string     // Last version applied by the poller (轮询已应用的版本号)

	unreported map[string]bool // Groups changed by reloads whose log line has not been written yet, guarded by reloadMu (已重载但还没写进日志的变更分组，reloadMu 保护)

	onChangeMu sync.RWMutex
	onChanges  []func(changedGroups []string)

	now      func() time.Time // Clock, replaceable in tests (时钟，测试里可替换)
	loadedAt atomic.Int64     // Unix nanos of the last successful reload (上次成功重载的时间)

	stop     chan struct{}
	done     chan struct{}
	started  atomic.Bool
	stopOnce sync.Once
}

var _ SettingsModel = (*Store)(nil)

// New builds the store; call Start before reading (构造；读取前先调 Start)
func New(d Deps) *Store {
	if d.PollInterval <= 0 {
		d.PollInterval = defaultPollInterval
	}
	s := &Store{
		SettingsModel: NewSettingsModel(d.DB),
		Deps:          d,
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
		now:           time.Now,
	}
	s.cur.Store(&Snapshot{values: map[string]string{}})
	return s
}

// OnChange subscribes a listener invoked whenever Reload detects changed setting groups
// (both on local SaveGroup and on remote poller sync). Listener panics are recovered.
// (订阅设置变更回调：无论本机保存还是多实例轮询重载，只要检测到分组变更即通知订阅方。)
func (s *Store) OnChange(fn func(changedGroups []string)) {
	if s == nil || fn == nil {
		return
	}
	s.onChangeMu.Lock()
	s.onChanges = append(s.onChanges, fn)
	s.onChangeMu.Unlock()
}

func (s *Store) notifyOnChange(changed []string) {
	if len(changed) == 0 {
		return
	}
	s.onChangeMu.RLock()
	listeners := slices.Clone(s.onChanges)
	s.onChangeMu.RUnlock()
	for _, fn := range listeners {
		func(cb func([]string)) {
			defer func() {
				if r := recover(); r != nil {
					logx.Errorf("settings onChange listener panic: %v", r)
				}
			}()
			cb(slices.Clone(changed))
		}(fn)
	}
}

// DeriveAuthPepper returns explicitEnv when non-empty (requiring >= 32 bytes), or deterministically
// derives a 64-char hex pepper via HMAC-SHA256 from a stable base key in secretKeys ("k1" first,
// otherwise the lexicographically smallest key ID). This matches the legacy config derivation formula
// byte-for-byte so upgrading existing deployments keeps all passwords and sessions valid.
// (返回显式 RATIOWATCH_AUTH_PEPPER（至少 32 字节）；未设时按与现行一致的 HMAC-SHA256(baseKey, "ratiowatch:auth:pepper:v1")
// 确定性派生 64 位 hex，确保老部署升级后所有密码与会话零失效。)
func DeriveAuthPepper(secretKeys map[string]string, explicitEnv string) (string, error) {
	explicit := strings.TrimSpace(explicitEnv)
	if explicit != "" {
		if len(explicit) < minAuthPepperLen {
			return "", fmt.Errorf("auth.pepper must be at least %d characters", minAuthPepperLen)
		}
		return explicit, nil
	}
	if len(secretKeys) == 0 {
		return "", errors.New("secrets.keys must contain at least one key to derive auth.pepper")
	}

	baseID := "k1"
	if _, ok := secretKeys[baseID]; !ok {
		ids := make([]string, 0, len(secretKeys))
		for id := range secretKeys {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		baseID = ids[0]
	}

	rawKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(secretKeys[baseID]))
	if err != nil || len(rawKey) != secretKeyBytes {
		return "", fmt.Errorf("secrets.keys[%q] must be base64 of %d bytes", baseID, secretKeyBytes)
	}
	mac := hmac.New(sha256.New, rawKey)
	_, _ = mac.Write([]byte(authPepperDerivationDomain))
	return hex.EncodeToString(mac.Sum(nil)), nil
}

// EnsureAuthPepper ensures auth.pepper exists in the settings table:
//  1. If a live auth.pepper row already exists in settings, preserve it verbatim without modification.
//  2. Otherwise resolve from RATIOWATCH_AUTH_PEPPER (>= 32 bytes) or deterministic HMAC-SHA256 derivation
//     from secretKeys, seal via Keyring, and insert with ON CONFLICT DO NOTHING so concurrent boots stay safe.
//
// (启动期保障 auth.pepper 落库：库中已有则原样保留；无行时优先采用 RATIOWATCH_AUTH_PEPPER，否则按现行一致的
// HMAC-SHA256 确定性派生并加密，经 ON CONFLICT DO NOTHING 写入，确保并发启动与老部署升级零失效。)
func (s *Store) EnsureAuthPepper(ctx context.Context, secretKeys map[string]string, lookup ...func(string) (string, bool)) error {
	existing, err := s.SettingsModel.FindOne(ctx, authPepperSettingID)
	if err != nil {
		return fmt.Errorf("lookup %s: %w", authPepperSettingID, err)
	}
	if existing != nil && existing.Value != "" {
		return nil
	}

	lookupFn := os.LookupEnv
	if len(lookup) > 0 && lookup[0] != nil {
		lookupFn = lookup[0]
	}
	explicitEnv, _ := lookupFn(authPepperEnvKey)
	pepper, err := DeriveAuthPepper(secretKeys, explicitEnv)
	if err != nil {
		return err
	}
	if s.Keyring == nil {
		return fmt.Errorf("seal %s: keyring is nil", authPepperSettingID)
	}
	sealed, err := s.Keyring.Seal([]byte(pepper), aad(authPepperSettingID))
	if err != nil {
		return fmt.Errorf("seal %s: %w", authPepperSettingID, err)
	}

	row := &Settings{
		Id:     authPepperSettingID,
		Value:  sealed,
		Secret: true,
	}
	result := s.DB.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "id"}},
			DoNothing: true,
		}).
		Create(row)
	if result.Error != nil {
		return fmt.Errorf("create %s: %w", authPepperSettingID, result.Error)
	}
	if result.RowsAffected > 0 && s.Rdb != nil {
		if err := s.Rdb.Incr(ctx, VersionKey).Err(); err != nil {
			logx.WithContext(ctx).Errorf("bump settings version after ensuring %s: %v", authPepperSettingID, err)
		}
	}
	return s.Reload(ctx)
}

// Start loads the first snapshot and starts the version poller; stop it with Close.
// The version is read before the load, so a save landing in between is picked up by
// the first poll instead of being missed
// (加载首个快照并启动版本轮询，用 Close 停止。先读版本号再加载，中间发生的保存会在第一次轮询时
// 补上，不会漏)
func (s *Store) Start(ctx context.Context) error {
	v, err := s.version(ctx)
	if err != nil {
		return err
	}
	if err := s.Reload(ctx); err != nil {
		return err
	}
	// The first load is reported by the caller, not by the first poll (首次加载由调用方负责说明，不算进第一次轮询的变更)
	s.takeUnreported()
	s.syncMu.Lock()
	s.seen = v
	s.syncMu.Unlock()
	if s.started.CompareAndSwap(false, true) {
		go s.poll()
	}
	return nil
}

// Close stops the poller and waits for it; safe to call more than once or without Start
// (停止轮询并等待退出；可重复调用，没 Start 过也能调)
func (s *Store) Close() {
	s.stopOnce.Do(func() { close(s.stop) })
	if s.started.CompareAndSwap(false, true) {
		close(s.done) // Never started, and now it never will (没启动过，之后也不会再启动)
		return
	}
	<-s.done
}

func (s *Store) poll() {
	defer close(s.done)
	t := time.NewTicker(s.PollInterval)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), s.PollInterval)
			if err := s.Sync(ctx); err != nil {
				logx.WithContext(ctx).Errorf("settings poll: %v", err)
			}
			cancel()
		}
	}
}

// Sync reloads when the shared version moved since the last applied one; the poller
// calls it every interval (共享版本号变了就重载；轮询每个周期调一次)
func (s *Store) Sync(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	v, err := s.version(ctx)
	if err != nil {
		return err
	}
	if v == s.seen {
		// The save path logs a failed version bump and moves on, so an unchanged version
		// cannot prove nothing was saved; a periodic reload bounds the staleness
		// (保存路径里版本号加一失败只记日志，版本号没变不能证明没有保存；定期重载给旧值设上限)
		if s.now().Sub(time.Unix(0, s.loadedAt.Load())) < forceReloadAfter {
			return nil
		}
		if _, err := s.reload(ctx, true); err != nil {
			return err
		}
		// Nothing changed is the normal case every minute; only a real change is worth a line
		// (每分钟一次的兜底重载通常什么都没变，只有真有变更才记)
		if changed := s.takeUnreported(); len(changed) > 0 {
			logx.WithContext(ctx).Infof("settings reloaded: version %s unchanged for %s, forced reload changed groups: %s", v, forceReloadAfter, groupList(changed))
		}
		return nil
	}
	if _, err := s.reload(ctx, false); err != nil {
		return err // seen stays old, so the next tick retries (seen 不变，下个周期重试)
	}
	// The saving instance already applied the change in SaveGroup, so this reload sees no diff; the groups
	// it changed are reported here instead of "none" (保存的实例已先完成重载，这次重载比不出差异；这里补报当时变更的分组，不再报 none)
	changed := s.takeUnreported()
	logx.WithContext(ctx).Infof("settings reloaded: version %s -> %s changed groups: %s", s.seen, v, groupList(changed))
	s.seen = v
	return nil
}

func (s *Store) version(ctx context.Context) (string, error) {
	if s.Rdb == nil {
		return "0", nil
	}
	v, err := s.Rdb.Get(ctx, VersionKey).Result()
	if errors.Is(err, redis.Nil) {
		return "0", nil
	}
	if err != nil {
		return "", fmt.Errorf("read settings version: %w", err)
	}
	return v, nil
}

// Now returns the current snapshot; hold it for one operation, not across requests
// (返回当前快照；只在一次操作内持有，不要跨请求保存)
func (s *Store) Now() *Snapshot {
	if s == nil {
		return nil
	}
	return s.cur.Load()
}

// Reload rebuilds the snapshot from the database (从数据库重建快照)
func (s *Store) Reload(ctx context.Context) error {
	_, err := s.reload(ctx, false)
	return err
}

// groupList renders group names for a log line (把分组名拼成日志里的一段)
func groupList(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ",")
}

// reload is Reload that also returns the groups that differ from the snapshot it replaced;
// a failed load leaves the previous snapshot in place. With keepIfSame the periodic fallback
// finding no changed group only refreshes loadedAt.
// (Reload 的实现，返回相对被替换快照有变化的分组；加载失败时保留原快照。变更发生时在释放锁后通知 OnChange 订阅方。)
func (s *Store) reload(ctx context.Context, keepIfSame bool) ([]string, error) {
	s.reloadMu.Lock()
	rows, err := s.SettingsModel.All(ctx)
	if err != nil {
		s.reloadMu.Unlock()
		return nil, fmt.Errorf("load settings: %w", err)
	}
	snap := s.build(ctx, rows)
	changed := snap.ChangedGroups(s.cur.Load())
	if keepIfSame && len(changed) == 0 {
		s.loadedAt.Store(s.now().UnixNano())
		s.reloadMu.Unlock()
		return nil, nil
	}
	if s.unreported == nil {
		s.unreported = map[string]bool{}
	}
	for _, g := range changed {
		s.unreported[g] = true
	}
	s.cur.Store(snap)
	s.loadedAt.Store(s.now().UnixNano())
	s.reloadMu.Unlock()

	if len(changed) > 0 {
		logx.WithContext(ctx).Infof("settings loaded, %d values", len(snap.values))
		s.notifyOnChange(changed)
	}
	return changed, nil
}

// takeUnreported returns the groups changed since the last call, sorted, and clears them
// (返回自上次调用以来变更过的分组并清空，按名称排序)
func (s *Store) takeUnreported() []string {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	out := make([]string, 0, len(s.unreported))
	for g := range s.unreported {
		out = append(out, g)
	}
	clear(s.unreported)
	slices.Sort(out)
	return out
}

// build decrypts and validates every row. Rows failing secret-flag checks, decryption, or
// validation are omitted from values and marked in corrupt so fail-closed getters (such as
// Turnstile) refuse rather than silently falling back to disabled.
// (解密并校验每一行。校验或解密失败的行不写入 values，同时记录到 corrupt，供 Turnstile 等闸门走拒绝侧。)
func (s *Store) build(ctx context.Context, rows []Settings) *Snapshot {
	l := logx.WithContext(ctx)
	values := make(map[string]string, len(rows))
	var (
		corrupt       map[string]bool
		explicitEmpty map[string]bool
	)
	markCorrupt := func(id string) {
		if corrupt == nil {
			corrupt = map[string]bool{}
		}
		corrupt[id] = true
	}

	for _, r := range rows {
		if r.Value == "" {
			if _, _, ok := fieldByID(r.Id); ok {
				if explicitEmpty == nil {
					explicitEmpty = map[string]bool{}
				}
				explicitEmpty[r.Id] = true
			}
			continue
		}
		// Backward-compatible read for legacy auth.sessionTTL rows from older databases (向下兼容旧库中的 auth.sessionTTL 行)
		if r.Id == legacyAuthSessionTTLID {
			if r.Secret {
				l.Errorf("setting %s secret flag %v disagrees with legacy schema, ignored", r.Id, r.Secret)
				markCorrupt(r.Id)
				continue
			}
			v := strings.TrimSpace(r.Value)
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < minSessionTTLSecs || n > maxSessionTTLSecs {
				l.Errorf("setting %s has a malformed value, ignored", r.Id)
				markCorrupt(r.Id)
				continue
			}
			values[r.Id] = v
			continue
		}

		_, f, ok := fieldByID(r.Id)
		if !ok {
			continue
		}
		if r.Secret != f.Secret {
			l.Errorf("setting %s secret flag %v disagrees with the catalog, ignored", r.Id, r.Secret)
			markCorrupt(r.Id)
			continue
		}
		v := r.Value
		if f.Secret {
			if s.Keyring == nil {
				l.Errorf("open setting %s, ignored: keyring is nil", r.Id)
				markCorrupt(r.Id)
				continue
			}
			plain, err := s.Keyring.Open(r.Value, aad(r.Id))
			if err != nil {
				l.Errorf("open setting %s, ignored: %v", r.Id, err)
				markCorrupt(r.Id)
				continue
			}
			v = string(plain)
		}
		if err := f.validate(v); err != nil {
			l.Errorf("setting %s has a malformed value, ignored: %v", r.Id, err)
			markCorrupt(r.Id)
			continue
		}
		values[r.Id] = v
	}
	return &Snapshot{
		values:        values,
		corrupt:       corrupt,
		explicitEmpty: explicitEmpty,
	}
}

// missingRequired returns the first required field left empty. In a group with a switch
// nothing is required while it is off, so a feature can be turned off before its
// credentials are filled in
// (返回第一个空着的必填项。有开关的分组在关闭时不检查必填，功能可以先关掉再补凭据)
func missingRequired(g Group, merged map[string]string) (string, bool) {
	if g.hasSwitch() && merged[g.Name+"."+enabledKey] != "true" {
		return "", false
	}
	for _, f := range g.Fields {
		if f.Required && merged[g.ID(f)] == "" {
			return g.ID(f), true
		}
	}
	return "", false
}
