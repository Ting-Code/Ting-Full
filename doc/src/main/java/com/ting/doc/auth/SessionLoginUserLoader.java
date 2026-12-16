package com.ting.doc.auth;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.auth.DataScope;
import com.ting.common.security.LoginUser;
import com.ting.common.security.LoginUserLoader;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

import java.util.Map;
import java.util.Optional;
import java.util.Set;

/**
 * 文档服务不重复查权限码：会话在 Redis 且用户号一致即认登录。
 * 数据归属在业务层按 owner_id 校验，不依赖数据范围枚举。
 */
@Component
@RequiredArgsConstructor
public class SessionLoginUserLoader implements LoginUserLoader {

    private final StringRedisTemplate redis;

    @Override
    public Optional<LoginUser> load(Long userId, String tokenHash) {
        if (userId == null || !StringUtils.hasText(tokenHash)) {
            return Optional.empty();
        }
        Map<Object, Object> raw = redis.opsForHash().entries(AuthConstants.REDIS_TOKEN + tokenHash);
        if (raw.isEmpty()) {
            return Optional.empty();
        }
        Object sessionUserId = raw.get(AuthConstants.SESSION_USER_ID);
        if (sessionUserId == null || !userId.toString().equals(String.valueOf(sessionUserId))) {
            return Optional.empty();
        }
        String username = String.valueOf(raw.getOrDefault(AuthConstants.SESSION_USERNAME, ""));
        return Optional.of(new LoginUser(
                userId,
                username,
                tokenHash,
                null,
                false,
                Set.of(),
                Set.of(),
                DataScope.SELF));
    }
}