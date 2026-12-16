package com.ting.common.core.auth;

/**
 * 网关与业务服务共用的登录约定。
 */
public final class AuthConstants {

    /** 浏览器里存 Token 的 HttpOnly Cookie */
    public static final String ACCESS_TOKEN_COOKIE = "ACCESS_TOKEN";

    /** 非浏览器客户端（CLI 等）用 Authorization: Bearer 传 Token */
    public static final String BEARER_PREFIX = "Bearer ";

    /** 网关写给下游的头；客户端带来的同名头会先被网关删掉 */
    public static final String HEADER_USER_ID = "X-User-Id";
    public static final String HEADER_TOKEN_HASH = "X-Token-Hash";
    public static final String HEADER_GATEWAY_TS = "X-Gateway-Ts";
    public static final String HEADER_GATEWAY_SIGN = "X-Gateway-Sign";
    public static final String HEADER_TRACE_ID = "X-Trace-Id";
    /** 网关按 TCP 连接取到的客户端地址；客户端自带的 X-Forwarded-For 不可信 */
    public static final String HEADER_CLIENT_IP = "X-Client-Ip";

    /** Redis：Token 哈希 → 会话（Hash 结构） */
    public static final String REDIS_TOKEN = "auth:token:";
    /** Redis：用户 → 他的全部 Token 哈希（Set），踢人、禁用时一次删光 */
    public static final String REDIS_USER_TOKENS = "auth:user-tokens:";
    /** Redis：在线会话索引（ZSET，member=tokenHash，score=loginAt），供分页，避免全库 SCAN */
    public static final String REDIS_ONLINE = "auth:online";
    /** Redis：用户权限快照（JSON） */
    public static final String REDIS_PERMS = "auth:perms:";
    /** Redis：图形验证码答案 */
    public static final String REDIS_CAPTCHA = "auth:captcha:";
    /** Redis：按用户名累计的登录失败次数 */
    public static final String REDIS_LOGIN_FAIL = "auth:login-fail:";
    /** Redis：邮箱验证码（Hash：code、attempts） */
    public static final String REDIS_EMAIL_CODE = "auth:email-code:";
    /** Redis：邮箱验证码发送冷却 */
    public static final String REDIS_EMAIL_COOLDOWN = "auth:email-cooldown:";
    /** Redis：绑定/更换邮箱验证码 */
    public static final String REDIS_EMAIL_CODE_BIND = "auth:email-code:bind:";
    /** Redis：绑定邮箱验证码发送冷却 */
    public static final String REDIS_EMAIL_COOLDOWN_BIND = "auth:email-cooldown:bind:";
    /** Redis：设备码授权（Hash） */
    public static final String REDIS_DEVICE = "auth:device:";
    /** Redis：user_code → device_code */
    public static final String REDIS_DEVICE_USER = "auth:device:user:";
    /** Redis：网页确认 user_code 失败次数 */
    public static final String REDIS_DEVICE_CONFIRM_FAIL = "auth:device:confirm-fail:";

    /** CLI 浏览器登录一次性授权码 */
    public static final String REDIS_CLI_CODE = "auth:cli-code:";

    /** 会话 Hash 里的字段 */
    public static final String SESSION_USER_ID = "userId";
    public static final String SESSION_USERNAME = "username";
    public static final String SESSION_CLIENT = "client";
    public static final String SESSION_IP = "ip";
    public static final String SESSION_USER_AGENT = "userAgent";
    public static final String SESSION_LOGIN_AT = "loginAt";
    public static final String SESSION_EXPIRE_AT = "expireAt";
    public static final String SESSION_LAST_ACCESS_AT = "lastAccessAt";

    private AuthConstants() {
    }
}
