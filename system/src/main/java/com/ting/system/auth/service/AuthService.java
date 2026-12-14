package com.ting.system.auth.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.EmailLoginRequest;
import com.ting.system.auth.dto.LoginRequest;
import com.ting.system.auth.dto.MeResponse;
import com.ting.system.monitor.dto.LoginAttempt;
import com.ting.system.monitor.dto.LoginType;
import com.ting.system.monitor.service.LoginLogService;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;

import java.time.LocalDateTime;
import java.util.function.Supplier;

@Slf4j
@Service
@RequiredArgsConstructor
public class AuthService {

    private static final Integer ENABLED = 1;

    private final SysUserMapper userMapper;
    private final PasswordEncoder passwordEncoder;
    private final StringRedisTemplate redis;
    private final CaptchaService captchaService;
    private final EmailCodeService emailCodeService;
    private final TokenService tokenService;
    private final PermissionService permissionService;
    private final LoginLogService loginLogService;
    private final AuthProperties properties;

    /** 用户不存在时也算一次哈希，响应时间不暴露「用户名是否存在」 */
    private String dummyHash;

    /**
     * @return 明文 Token
     */
    public String login(LoginRequest request, String ip, String userAgent) {
        String username = request.username().trim();
        LoginAttempt attempt = new LoginAttempt(username, LoginType.PASSWORD, request.clientOrDefault(), ip, userAgent);
        return recordLogin(attempt, () -> {
            captchaService.verify(request.captchaId(), request.captchaCode());

            String failKey = AuthConstants.REDIS_LOGIN_FAIL + username;
            if (failCount(failKey) >= properties.getMaxLoginFails()) {
                throw new BizException(ErrorCode.TOO_MANY_REQUESTS,
                        "密码错误次数过多，请 " + properties.getLockDuration().toMinutes() + " 分钟后再试");
            }

            SysUser user = userMapper.selectOne(Wrappers.<SysUser>lambdaQuery().eq(SysUser::getUsername, username));
            String hash = user == null ? dummyHash() : user.getPasswordHash();
            boolean passwordOk = passwordEncoder.matches(request.password(), hash);
            if (user == null || !passwordOk) {
                recordFailure(failKey);
                throw new BizException("用户名或密码错误");
            }
            requireEnabled(user);
            redis.delete(failKey);
            return user;
        });
    }

    public String loginByEmail(EmailLoginRequest request, String ip, String userAgent) {
        String email = EmailCodeService.normalize(request.email());
        LoginAttempt attempt = new LoginAttempt(email, LoginType.EMAIL, request.clientOrDefault(), ip, userAgent);
        return recordLogin(attempt, () -> {
            emailCodeService.verify(email, request.code());
            SysUser user = userMapper.selectOne(Wrappers.<SysUser>lambdaQuery().eq(SysUser::getEmail, email));
            if (user == null) {
                throw new BizException("验证码错误或已过期");
            }
            requireEnabled(user);
            return user;
        });
    }

    public void logout(LoginUser user) {
        tokenService.revoke(user.userId(), user.tokenHash());
    }

    public MeResponse me(LoginUser loginUser) {
        SysUser user = userMapper.selectById(loginUser.userId());
        if (user == null) {
            throw new BizException(ErrorCode.UNAUTHORIZED);
        }
        PermissionSnapshot snapshot = permissionService.snapshot(user.getId())
                .orElseThrow(() -> new BizException(ErrorCode.UNAUTHORIZED));
        MeResponse.UserProfile profile = new MeResponse.UserProfile(
                user.getId(), user.getUsername(), user.getNickname(), user.getEmail(), user.getAvatar(), user.getDeptId(),
                Boolean.TRUE.equals(user.getPasswordExpired()));
        return new MeResponse(profile, snapshot.roles(), snapshot.permissions(), permissionService.menuTree(snapshot));
    }

    /**
     * 认证通过后统一签发 Token、更新最后登录信息；成功失败都写登录日志。
     */
    private String recordLogin(LoginAttempt attempt, Supplier<SysUser> authenticate) {
        SysUser user;
        try {
            user = authenticate.get();
        } catch (BizException e) {
            loginLogService.failure(attempt, e.getMessage());
            throw e;
        }
        String token = tokenService.create(user, attempt.client(), attempt.ip(), attempt.userAgent());
        SysUser update = new SysUser();
        update.setId(user.getId());
        update.setLastLoginIp(attempt.ip());
        update.setLastLoginAt(LocalDateTime.now());
        userMapper.updateById(update);
        loginLogService.success(attempt, user.getId());
        log.info("登录成功 userId={} type={} client={} ip={}", user.getId(), attempt.type(), attempt.client(), attempt.ip());
        return token;
    }

    private static void requireEnabled(SysUser user) {
        if (!ENABLED.equals(user.getStatus())) {
            throw new BizException(ErrorCode.FORBIDDEN, "账号已停用，请联系管理员");
        }
    }

    private long failCount(String failKey) {
        String value = redis.opsForValue().get(failKey);
        return value == null ? 0 : Long.parseLong(value);
    }

    private void recordFailure(String failKey) {
        Long count = redis.opsForValue().increment(failKey);
        if (count != null && count == 1) {
            redis.expire(failKey, properties.getLockDuration());
        }
    }

    private String dummyHash() {
        if (dummyHash == null) {
            dummyHash = passwordEncoder.encode("dummy-password-for-timing");
        }
        return dummyHash;
    }
}
