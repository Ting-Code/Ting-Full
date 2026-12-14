package com.ting.system.auth.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.EmailCodeRequest;
import com.ting.system.auth.mail.EmailCodeSender;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.RedisScript;
import org.springframework.stereotype.Service;

import java.security.SecureRandom;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/**
 * 邮箱验证码：发送前过图形验证码 + 按邮箱冷却；校验错太多次就作废。
 * 邮箱没绑定账号时同样返回成功，不让接口变成「查邮箱是否注册」的工具。
 */
@Slf4j
@Service
@RequiredArgsConstructor
public class EmailCodeService {

    private static final String FIELD_CODE = "code";
    private static final String FIELD_ATTEMPTS = "attempts";

    private static final long VERIFY_OK = 1;
    private static final long VERIFY_EXHAUSTED = -2;

    /**
     * 返回 1 通过、0 错误、-1 不存在或过期、-2 错太多已作废。
     * 比对、计数、删除放在一个脚本里：并发提交时不会一码多用，也不会把已删的 key 计数写回来。
     */
    private static final RedisScript<Long> VERIFY = RedisScript.of("""
            local code = redis.call('hget', KEYS[1], 'code')
            if not code then return -1 end
            if code == ARGV[1] then
              redis.call('del', KEYS[1])
              return 1
            end
            local attempts = redis.call('hincrby', KEYS[1], 'attempts', 1)
            if attempts >= tonumber(ARGV[2]) then
              redis.call('del', KEYS[1])
              return -2
            end
            return 0
            """, Long.class);

    private final SecureRandom random = new SecureRandom();
    private final StringRedisTemplate redis;
    private final CaptchaService captchaService;
    private final SysUserMapper userMapper;
    private final EmailCodeSender sender;
    private final AuthProperties properties;

    public void send(EmailCodeRequest request) {
        captchaService.verify(request.captchaId(), request.captchaCode());
        String email = normalize(request.email());

        String cooldownKey = AuthConstants.REDIS_EMAIL_COOLDOWN + email;
        Boolean first = redis.opsForValue().setIfAbsent(cooldownKey, "1", properties.getEmailCodeCooldown());
        if (!Boolean.TRUE.equals(first)) {
            Long seconds = redis.getExpire(cooldownKey);
            throw new BizException(ErrorCode.TOO_MANY_REQUESTS,
                    "发送太频繁，请 " + (seconds == null || seconds < 1 ? 1 : seconds) + " 秒后再试");
        }

        SysUser user = userMapper.selectOne(Wrappers.<SysUser>lambdaQuery().eq(SysUser::getEmail, email));
        if (user == null || user.getStatus() != 1) {
            log.info("邮箱验证码：{} 未绑定可用账号，不发送", email);
            return;
        }
        issueCode(AuthConstants.REDIS_EMAIL_CODE + email, email);
    }

    /**
     * 绑定/更换邮箱：始终向目标邮箱发码（目标可以尚未绑定账号）。
     */
    public void sendBind(EmailCodeRequest request) {
        captchaService.verify(request.captchaId(), request.captchaCode());
        String email = normalize(request.email());
        String cooldownKey = AuthConstants.REDIS_EMAIL_COOLDOWN_BIND + email;
        Boolean first = redis.opsForValue().setIfAbsent(cooldownKey, "1", properties.getEmailCodeCooldown());
        if (!Boolean.TRUE.equals(first)) {
            Long seconds = redis.getExpire(cooldownKey);
            throw new BizException(ErrorCode.TOO_MANY_REQUESTS,
                    "发送太频繁，请 " + (seconds == null || seconds < 1 ? 1 : seconds) + " 秒后再试");
        }
        issueCode(AuthConstants.REDIS_EMAIL_CODE_BIND + email, email);
    }

    public void verifyBind(String rawEmail, String input) {
        verifyCode(AuthConstants.REDIS_EMAIL_CODE_BIND + normalize(rawEmail), input);
    }

    /**
     * 校验通过即删除，一个验证码只能用一次。
     */
    public void verify(String rawEmail, String input) {
        verifyCode(AuthConstants.REDIS_EMAIL_CODE + normalize(rawEmail), input);
    }

    private void issueCode(String key, String email) {
        String code = String.format("%06d", random.nextInt(1_000_000));
        redis.delete(key);
        redis.opsForHash().putAll(key, Map.of(FIELD_CODE, code, FIELD_ATTEMPTS, "0"));
        redis.expire(key, properties.getEmailCodeTtl());
        sender.send(email, code, properties.getEmailCodeTtl());
    }

    private void verifyCode(String key, String input) {
        Long result = redis.execute(VERIFY, List.of(key),
                input.trim(), String.valueOf(properties.getEmailCodeMaxAttempts()));
        if (result != null && result == VERIFY_OK) {
            return;
        }
        throw new BizException(result != null && result == VERIFY_EXHAUSTED
                ? "验证码错误次数过多，请重新获取"
                : "验证码错误或已过期");
    }

    public static String normalize(String email) {
        return email.trim().toLowerCase(Locale.ROOT);
    }
}
