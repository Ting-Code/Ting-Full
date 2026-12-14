package com.ting.system.auth;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;

import java.time.Duration;

@Data
@ConfigurationProperties(prefix = "app.auth")
public class AuthProperties {

    /** 无操作多久过期（网关每次请求顺延） */
    private Duration idleTimeout = Duration.ofHours(2);

    /** 从登录起最长有效期，到期必须重新登录 */
    private Duration maxLifetime = Duration.ofDays(7);

    /** Cookie 是否只在 https 下发送 */
    private boolean cookieSecure = true;

    /** 连续失败几次锁定 */
    private int maxLoginFails = 5;

    /** 锁定多久 */
    private Duration lockDuration = Duration.ofMinutes(15);

    /** 图形验证码有效期 */
    private Duration captchaTtl = Duration.ofMinutes(2);

    /** 权限快照缓存多久；改角色、菜单时主动清除 */
    private Duration permissionCacheTtl = Duration.ofMinutes(30);

    /** 邮箱验证码有效期 */
    private Duration emailCodeTtl = Duration.ofMinutes(5);

    /** 同一邮箱两次发送的最小间隔 */
    private Duration emailCodeCooldown = Duration.ofSeconds(60);

    /** 一个验证码最多试错几次，超过作废 */
    private int emailCodeMaxAttempts = 5;

    /** 发件人地址，配置了 spring.mail.host 才会真发邮件 */
    private String mailFrom = "no-reply@localhost";

    /** 设备码有效期 */
    private Duration deviceCodeTtl = Duration.ofMinutes(10);

    /** CLI 轮询最小间隔（秒） */
    private int devicePollIntervalSeconds = 5;

    /** 网页确认页地址，返回给 CLI 展示 */
    private String deviceVerificationUri = "http://127.0.0.1:5173/device";

    /** 同一登录用户输错 user_code 次数上限，超过作废并暂时禁止确认 */
    private int deviceConfirmMaxAttempts = 5;

    /** 确认失败锁定时长 */
    private Duration deviceConfirmLockDuration = Duration.ofMinutes(15);
}
