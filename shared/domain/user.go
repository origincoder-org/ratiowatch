package domain

// UserStatus is the persisted auth_users.status (auth_users.status，不用 0：它是列默认值，没写的行会被误当成有意设置)
type UserStatus int16

const (
	// UserActive and UserDisabled are the persisted auth_users.status values; never renumber them (auth_users.status 的持久化取值，上线后不许改号)
	UserActive   UserStatus = 10 // Can sign in (可以登录)
	UserDisabled UserStatus = 20 // Disabled account, every session is refused (账号已停用，所有会话都被拒绝)
)

// Valid reports whether the status is recognized (判断状态是否有效)
func (s UserStatus) Valid() bool { return s == UserActive || s == UserDisabled }

// CanSignIn reports whether the user may hold a session; unknown values return false so a
// corrupted row can never authenticate (判断用户能否持有会话；未知数值返回 false，脏数据不能通过鉴权)
func (s UserStatus) CanSignIn() bool { return s == UserActive }

// String returns the stable API name (返回对外稳定名称)
func (s UserStatus) String() string {
	switch s {
	case UserActive:
		return "active"
	case UserDisabled:
		return "disabled"
	default:
		return "unknown"
	}
}

// UserRole is the persisted auth_users.role; never renumber shipped values
// (auth_users.role 的持久化角色枚举，已发布数值禁止改动)
type UserRole int16

const (
	UserRoleUser  UserRole = 10 // Regular signed-in user (普通登录用户)
	UserRoleAdmin UserRole = 20 // Site administrator with /api/admin access (站点管理员，可访问管理后台)
)

// Valid reports whether the role is recognized (判断角色是否有效)
func (r UserRole) Valid() bool {
	return r == UserRoleUser || r == UserRoleAdmin
}

// IsAdmin reports whether the user holds administrator privileges; unknown or dirty values return false
// (判断是否具备管理员权限；未知或脏值一律走拒绝侧返回 false)
func (r UserRole) IsAdmin() bool {
	return r == UserRoleAdmin
}

// String returns the stable API name (返回对外稳定角色名)
func (r UserRole) String() string {
	switch r {
	case UserRoleUser:
		return "user"
	case UserRoleAdmin:
		return "admin"
	default:
		return "unknown"
	}
}

// ParseUserRole parses an API role string; unknown values are rejected
// (解析角色字符串，未知取值一律拒绝)
func ParseUserRole(s string) (UserRole, bool) {
	switch s {
	case UserRoleUser.String():
		return UserRoleUser, true
	case UserRoleAdmin.String():
		return UserRoleAdmin, true
	default:
		return 0, false
	}
}
