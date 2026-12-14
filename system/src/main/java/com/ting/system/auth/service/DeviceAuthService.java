package com.ting.system.auth.service;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.DeviceCodeResponse;
import com.ting.system.auth.dto.LoginClient;
import com.ting.system.auth.dto.LoginResponse;
import com.ting.system.monitor.dto.LoginAttempt;
import com.ting.system.monitor.dto.LoginType;
import com.ting.system.monitor.service.LoginLogService;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.security.SecureRandom;
import java.time.LocalDateTime;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.TimeUnit;

/**
 * CLI 设备码登录（RFC 8628 简化版）：CLI 拿 device_code 轮询，用户在网页输入 user_code 确认。
 */
@Slf4j
@Service
@RequiredArgsConstructor
public class DeviceAuthService {

    private static final String FIELD_USER_CODE = "userCode";
    private static final String FIELD_STATUS = "status";
    private static final String FIELD_USER_ID = "userId";
    private static final String FIELD_INTERVAL = "interval";
    private static final String FIELD_LAST_POLL = "lastPollAt";
    private static final String STATUS_PENDING = "pending";
    private static final String STATUS_APPROVED = "approved";

    /** 去掉易混字符：0/O、1/I/L */
    private static final char[] USER_CODE_ALPHABET = "ABCDEFGHJKMNPQRSTUVWXYZ23456789".toCharArray();

    private final SecureRandom random = new SecureRandom();
    private final StringRedisTemplate redis;
    private final AuthProperties properties;
    private final SysUserMapper userMapper;
    private final TokenService tokenService;
    private final LoginLogService loginLogService;

    public DeviceCodeResponse createCode() {
        String deviceCode = randomToken();
        String userCode = randomUserCode();
        int interval = Math.max(1, properties.getDevicePollIntervalSeconds());
        long ttlSeconds = properties.getDeviceCodeTtl().toSeconds();

        String deviceKey = AuthConstants.REDIS_DEVICE + deviceCode;
        redis.opsForHash().putAll(deviceKey, Map.of(
                FIELD_USER_CODE, userCode,
                FIELD_STATUS, STATUS_PENDING,
                FIELD_INTERVAL, String.valueOf(interval),
                FIELD_LAST_POLL, "0"));
        redis.expire(deviceKey, properties.getDeviceCodeTtl());

        String userKey = AuthConstants.REDIS_DEVICE_USER + userCode;
        redis.opsForValue().set(userKey, deviceCode, properties.getDeviceCodeTtl());

        return new DeviceCodeResponse(
                deviceCode,
                formatUserCode(userCode),
                properties.getDeviceVerificationUri(),
                ttlSeconds,
                interval);
    }

    public void authorize(LoginUser loginUser, String rawUserCode) {
        requireConfirmNotLocked(loginUser.userId());
        String userCode = normalizeUserCode(rawUserCode);
        if (!StringUtils.hasText(userCode)) {
            recordConfirmFailure(loginUser.userId());
            throw new BizException("设备码错误或已过期");
        }

        String deviceCode = redis.opsForValue().get(AuthConstants.REDIS_DEVICE_USER + userCode);
        if (deviceCode == null) {
            recordConfirmFailure(loginUser.userId());
            throw new BizException("设备码错误或已过期");
        }

        String deviceKey = AuthConstants.REDIS_DEVICE + deviceCode;
        Map<Object, Object> session = redis.opsForHash().entries(deviceKey);
        if (session.isEmpty()) {
            redis.delete(AuthConstants.REDIS_DEVICE_USER + userCode);
            recordConfirmFailure(loginUser.userId());
            throw new BizException("设备码错误或已过期");
        }
        if (!STATUS_PENDING.equals(string(session.get(FIELD_STATUS)))) {
            throw new BizException("该设备码已使用或已失效");
        }

        SysUser user = userMapper.selectById(loginUser.userId());
        if (user == null || user.getStatus() == null || user.getStatus() != 1) {
            throw new BizException(ErrorCode.FORBIDDEN, "账号已停用，请联系管理员");
        }
        if (Boolean.TRUE.equals(user.getPasswordExpired())) {
            throw new BizException("请先修改密码后再授权设备");
        }

        redis.opsForHash().put(deviceKey, FIELD_STATUS, STATUS_APPROVED);
        redis.opsForHash().put(deviceKey, FIELD_USER_ID, String.valueOf(user.getId()));
        redis.delete(AuthConstants.REDIS_DEVICE_CONFIRM_FAIL + loginUser.userId());
        log.info("设备授权成功 userId={} deviceCodePrefix={}", user.getId(), deviceCode.substring(0, Math.min(8, deviceCode.length())));
    }

    /**
     * CLI 轮询。未确认时抛 authorization_pending；过快抛 slow_down；成功返回明文 Token。
     */
    public LoginResponse pollToken(String deviceCode, String ip, String userAgent) {
        if (!StringUtils.hasText(deviceCode)) {
            throw new BizException("缺少 device_code");
        }
        String deviceKey = AuthConstants.REDIS_DEVICE + deviceCode.trim();
        Map<Object, Object> session = redis.opsForHash().entries(deviceKey);
        if (session.isEmpty()) {
            throw new BizException("expired_token");
        }

        int interval = parseInt(session.get(FIELD_INTERVAL), properties.getDevicePollIntervalSeconds());
        long lastPoll = parseLong(session.get(FIELD_LAST_POLL), 0L);
        long now = System.currentTimeMillis();
        if (lastPoll > 0 && now - lastPoll < interval * 1000L) {
            throw new BizException(ErrorCode.TOO_MANY_REQUESTS, "slow_down");
        }
        redis.opsForHash().put(deviceKey, FIELD_LAST_POLL, String.valueOf(now));

        String status = string(session.get(FIELD_STATUS));
        if (STATUS_PENDING.equals(status)) {
            throw new BizException("authorization_pending");
        }
        if (!STATUS_APPROVED.equals(status)) {
            throw new BizException("access_denied");
        }

        Long userId = parseLong(session.get(FIELD_USER_ID), null);
        if (userId == null) {
            cleanup(deviceKey, string(session.get(FIELD_USER_CODE)));
            throw new BizException("access_denied");
        }
        SysUser user = userMapper.selectById(userId);
        if (user == null || user.getStatus() == null || user.getStatus() != 1) {
            cleanup(deviceKey, string(session.get(FIELD_USER_CODE)));
            throw new BizException("access_denied");
        }

        LoginAttempt attempt = new LoginAttempt(user.getUsername(), LoginType.DEVICE, LoginClient.CLI, ip, userAgent);
        String token = tokenService.create(user, LoginClient.CLI, ip, userAgent);
        SysUser update = new SysUser();
        update.setId(user.getId());
        update.setLastLoginIp(ip);
        update.setLastLoginAt(LocalDateTime.now());
        userMapper.updateById(update);
        loginLogService.success(attempt, user.getId());
        cleanup(deviceKey, string(session.get(FIELD_USER_CODE)));
        return new LoginResponse(token, properties.getMaxLifetime().toSeconds());
    }

    private void requireConfirmNotLocked(Long userId) {
        String failKey = AuthConstants.REDIS_DEVICE_CONFIRM_FAIL + userId;
        String value = redis.opsForValue().get(failKey);
        if (value != null && Long.parseLong(value) >= properties.getDeviceConfirmMaxAttempts()) {
            throw new BizException(ErrorCode.TOO_MANY_REQUESTS,
                    "设备码错误次数过多，请 " + properties.getDeviceConfirmLockDuration().toMinutes() + " 分钟后再试");
        }
    }

    private void recordConfirmFailure(Long userId) {
        String failKey = AuthConstants.REDIS_DEVICE_CONFIRM_FAIL + userId;
        Long count = redis.opsForValue().increment(failKey);
        if (count != null && count == 1) {
            redis.expire(failKey, properties.getDeviceConfirmLockDuration());
        }
        if (count != null && count >= properties.getDeviceConfirmMaxAttempts()) {
            // 作废：清掉该用户还能扫到的意义不大，锁定确认即可；同时删 fail 已达上限
            throw new BizException(ErrorCode.TOO_MANY_REQUESTS,
                    "设备码错误次数过多，请 " + properties.getDeviceConfirmLockDuration().toMinutes() + " 分钟后再试");
        }
    }

    private void cleanup(String deviceKey, String userCode) {
        redis.delete(deviceKey);
        if (StringUtils.hasText(userCode)) {
            redis.delete(AuthConstants.REDIS_DEVICE_USER + userCode);
        }
    }

    private String randomToken() {
        byte[] bytes = new byte[32];
        random.nextBytes(bytes);
        return java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    private String randomUserCode() {
        char[] chars = new char[8];
        for (int i = 0; i < chars.length; i++) {
            chars[i] = USER_CODE_ALPHABET[random.nextInt(USER_CODE_ALPHABET.length)];
        }
        return new String(chars);
    }

    static String normalizeUserCode(String raw) {
        if (raw == null) {
            return "";
        }
        return raw.replace("-", "").replace(" ", "").trim().toUpperCase(Locale.ROOT);
    }

    static String formatUserCode(String compact) {
        if (compact.length() == 8) {
            return compact.substring(0, 4) + "-" + compact.substring(4);
        }
        return compact;
    }

    private static String string(Object value) {
        return value == null ? null : value.toString();
    }

    private static int parseInt(Object value, int fallback) {
        if (value == null) {
            return fallback;
        }
        try {
            return Integer.parseInt(value.toString());
        } catch (NumberFormatException e) {
            return fallback;
        }
    }

    private static Long parseLong(Object value, Long fallback) {
        if (value == null) {
            return fallback;
        }
        try {
            return Long.parseLong(value.toString());
        } catch (NumberFormatException e) {
            return fallback;
        }
    }
}
