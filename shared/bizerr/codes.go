package bizerr

// refCodes are status*1000 + seq and are what clients switch on: append only, never
// renumber; seq 0 is the class default
// (refCode = 状态码*1000 + 序号，客户端按它判断：只追加、不改号；序号 0 是该类的默认错误)

const (
	// RCInvalid is the default invalid-request code.(RCInvalid 是默认的请求无效错误码。)
	RCInvalid              = 400000
	RCFieldInvalid         = 400001 // A named request field failed parsing or validation (指定的请求字段解析或校验失败)
	RCFieldTooLong         = 400002 // A named text field is longer than its limit (指定的文字字段超过长度上限)
	RCReasonRequired       = 400007 // A required reason or note was empty or only whitespace (必填的原因或说明为空或只有空白)
	RCSiteProtocolInvalid  = 400008 // Unsupported relay protocol; only sub2api and newapi are accepted (不支持的站点协议，仅支持 sub2api 和 newapi)
	RCSitePathInvalid      = 400009 // Custom ratio path violates relative-path safety rules (自定义倍率路径不合法)
	RCSiteHostBlocked      = 400010 // Host syntax is invalid or resolves to a blocked internal/loopback IP (目标域名不合法或命中 SSRF 内网拦截)
	RCChannelConfigInvalid = 400011 // Alert channel webhook, token, or chat ID is missing or malformed (报警渠道配置缺失或格式不合法)
	RCRebindInvalid        = 400012 // Group rebind source is not missing or target is unavailable (分组改绑源状态不符或目标不可用)
	RCProxyModeInvalid     = 400013 // Site proxy_mode is not one of auto, proxy, or direct (站点代理模式不合法)
	RCProxyNotConfigured   = 400014 // Forced proxy mode requested while global outbound proxy is not configured (全局出站代理未启用或未配置)
	RCThresholdInvalid     = 400015 // Group alert upper threshold is negative or exceeds MaxRatioMicros (分组倍率上限阈值不合法)
	RCCaptchaRequired      = 400016 // Turnstile human verification token is missing (缺少人机验证令牌)
	RCCaptchaFailed        = 400017 // Turnstile human verification failed, expired, or misconfigured (人机验证未通过、已过期或配置异常)
)

const (
	// RCUnauthorized means authentication is required or invalid.(RCUnauthorized 表示认证缺失或无效。)
	RCUnauthorized       = 401000
	RCInvalidCredentials = 401002 // Email does not exist or password does not match (邮箱或密码错误)
)

const (
	// RCForbidden is the default 403 permission-denied code (默认的权限不足错误码)
	RCForbidden             = 403000 // Caller lacks required permission or admin role (无权限或非管理员)
	RCAccountDisabled       = 403001 // The account was disabled by an admin (账号已被管理员停用)
	RCRegisterDisabled      = 403006 // Public sign-up is disabled by auth.register_enabled (系统已关闭公开注册)
	RCPublicFeatureDisabled = 403007 // Public archive feature is disabled by public.enabled (公开档案功能已关闭)
	RCSiteQuotaExceeded     = 403008 // User reached the maximum number of followed sites (用户已达到单账号最大关注站点数上限)
	RCChannelQuotaExceeded  = 403009 // User reached the maximum number of alert channels (用户已达到单账号最大报警渠道数上限)
)

const (
	// RCNotFound is the default resource-not-found code.(RCNotFound 是默认的资源不存在错误码。)
	RCNotFound               = 404000
	RCSiteNotFound           = 404002 // Followed site does not exist or was soft-deleted (关注站点不存在或已删除)
	RCChannelNotFound        = 404003 // Alert channel does not exist or was soft-deleted (报警渠道不存在或已删除)
	RCGroupNotFound          = 404004 // Followed group does not exist (关注分组不存在)
	RCPublicSiteNotFound     = 404005 // Public observed site does not exist (公开观察站不存在)
	RCPublicSnapshotNotFound = 404006 // Public ratio snapshot does not exist (查价快照不存在)
	RCPublicReportNotFound   = 404007 // Public monthly report does not exist or is unpublished (月度观察报告不存在)
	RCPublicAppealNotFound   = 404008 // Public appeal record does not exist (异议申诉单不存在)
	RCSessionNotFound        = 404009 // Auth session does not exist or does not belong to the caller (登录会话不存在或不属于当前用户)
)

const (
	// RCConflict is the default state-conflict code.(RCConflict 是默认的状态冲突错误码。)
	RCConflict            = 409000
	RCSiteAlreadyFollowed = 409002 // Host and ratio path combination is already actively followed (该站点与路径组合已在关注列表中)
	RCChannelNameConflict = 409003 // Another active channel of the same kind already uses this name (同类型下已存在同名活跃报警渠道)
	RCEmailAlreadyExists  = 409004 // An account with the normalized email already exists (该邮箱已被注册)
)

const (
	// RCPublicSiteBlocked means the public site profile was soft-blocked upon appeal or compliance review (该站点档案已应申诉下架)
	RCPublicSiteBlocked = 410001
)

const (
	// RCPayloadTooLarge means the request body exceeds the route's size limit (请求体超过该路由的大小上限)
	RCPayloadTooLarge = 413000
)

const (
	// RCTooManyRequests means the caller exceeded a rate limit.(RCTooManyRequests 表示调用方超过速率限制。)
	RCTooManyRequests = 429000
	// RCPublicRecheckCooldown means the public site recheck is still within cooldown (该站点复测冷却中)
	RCPublicRecheckCooldown = 429001
	// RCSiteProbeCooldown means a manual probe for the same site is still within cooldown (该站点手动探测冷却中)
	RCSiteProbeCooldown = 429002
)

const (
	// RCInternal is the generic internal-error code.(RCInternal 是通用内部错误码。)
	RCInternal = 500000
)

const (
	// RCNotImplemented marks a generated endpoint whose logic is not written yet.(RCNotImplemented 表示接口已生成但 logic 还没写。)
	RCNotImplemented = 501000
)

const (
	// RCProbeFailed means the upstream ratio endpoint request or payload parsing failed (上游站点倍率接口请求失败或响应无法解析)
	RCProbeFailed = 502001
	// RCChannelTestFailed means sending a test alert through the channel failed (报警渠道测试消息推送失败)
	RCChannelTestFailed = 502002
)
