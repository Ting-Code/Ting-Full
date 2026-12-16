// Package security 管登录会话、权限快照、数据范围与鉴权中间件。
// Redis 键与字段沿用原 Java 版，两边可以共用同一个 Redis，切换时已登录用户不掉线。
package security

const (
	AccessTokenCookie = "ACCESS_TOKEN"
	CSRFCookie        = "XSRF-TOKEN"
	CSRFHeader        = "X-XSRF-TOKEN"

	KeyToken             = "auth:token:"
	KeyUserTokens        = "auth:user-tokens:"
	KeyOnline            = "auth:online"
	KeyCaptcha           = "auth:captcha:"
	KeyLoginFail         = "auth:login-fail:"
	KeyEmailCode         = "auth:email-code:"
	KeyEmailCooldown     = "auth:email-cooldown:"
	KeyEmailCodeBind     = "auth:email-code:bind:"
	KeyEmailCooldownBind = "auth:email-cooldown:bind:"
	KeyDevice            = "auth:device:"
	KeyDeviceUser        = "auth:device:user:"
	KeyDeviceConfirmFail = "auth:device:confirm-fail:"
	KeyCLICode           = "auth:cli-code:"
	// 权限快照用独立前缀：Java 版存的是 Jackson 格式，两边混读会解析失败
	KeyPerms    = "auth:perms:go:"
	keyPermsAll = "auth:perms:"

	FieldUserID       = "userId"
	FieldUsername     = "username"
	FieldClient       = "client"
	FieldIP           = "ip"
	FieldUserAgent    = "userAgent"
	FieldLoginAt      = "loginAt"
	FieldExpireAt     = "expireAt"
	FieldLastAccessAt = "lastAccessAt"
)