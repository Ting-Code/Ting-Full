package com.ting.system.auth.service;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.auth.TokenHasher;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.LoginClient;
import com.ting.system.user.entity.SysUser;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.security.SecureRandom;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;

/**
 * 自有 Token：32 字节随机数，Redis 里按哈希存会话。
 * 不用 JWT：服务端随时能让 Token 失效（登出、踢人、禁用），也没有密钥泄露伪造的问题。
 */
@Service
@RequiredArgsConstructor
public class TokenService {

    private final SecureRandom random = new SecureRandom();
    private final StringRedisTemplate redis;
    private final AuthProperties properties;

    /**
     * @return 明文 Token，只在这一刻存在，之后服务端只认它的哈希
     */
    public String create(SysUser user, LoginClient client, String ip, String userAgent) {
        byte[] bytes = new byte[32];
        random.nextBytes(bytes);
        String token = Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
        String tokenHash = TokenHasher.sha256Hex(token);

        long now = System.currentTimeMillis();
        Map<String, String> session = new LinkedHashMap<>();
        session.put(AuthConstants.SESSION_USER_ID, String.valueOf(user.getId()));
        session.put(AuthConstants.SESSION_USERNAME, user.getUsername());
        session.put(AuthConstants.SESSION_CLIENT, client.name());
        session.put(AuthConstants.SESSION_IP, ip == null ? "" : ip);
        session.put(AuthConstants.SESSION_USER_AGENT, userAgent == null ? "" : truncate(userAgent, 255));
        session.put(AuthConstants.SESSION_LOGIN_AT, String.valueOf(now));
        session.put(AuthConstants.SESSION_EXPIRE_AT, String.valueOf(now + properties.getMaxLifetime().toMillis()));
        session.put(AuthConstants.SESSION_LAST_ACCESS_AT, String.valueOf(now));

        String tokenKey = AuthConstants.REDIS_TOKEN + tokenHash;
        String userTokensKey = AuthConstants.REDIS_USER_TOKENS + user.getId();
        redis.opsForHash().putAll(tokenKey, session);
        redis.expire(tokenKey, properties.getIdleTimeout());
        redis.opsForSet().add(userTokensKey, tokenHash);
        redis.expire(userTokensKey, properties.getMaxLifetime());
        redis.opsForZSet().add(AuthConstants.REDIS_ONLINE, tokenHash, now);
        return token;
    }

    /**
     * @return 会话字段；已过期或已下线返回空 Map
     */
    public Map<String, String> find(String tokenHash) {
        Map<Object, Object> raw = redis.opsForHash().entries(AuthConstants.REDIS_TOKEN + tokenHash);
        Map<String, String> session = new LinkedHashMap<>();
        raw.forEach((k, v) -> session.put(k.toString(), v.toString()));
        return session;
    }

    public void revoke(Long userId, String tokenHash) {
        redis.delete(AuthConstants.REDIS_TOKEN + tokenHash);
        redis.opsForSet().remove(AuthConstants.REDIS_USER_TOKENS + userId, tokenHash);
        redis.opsForZSet().remove(AuthConstants.REDIS_ONLINE, tokenHash);
    }

    /**
     * 删除该用户除当前会话外的全部 Token（自助改密后踢掉其他端）。
     */
    public void revokeOthers(Long userId, String keepTokenHash) {
        String userTokensKey = AuthConstants.REDIS_USER_TOKENS + userId;
        Set<String> hashes = redis.opsForSet().members(userTokensKey);
        if (hashes == null || hashes.isEmpty()) {
            return;
        }
        for (String hash : hashes) {
            if (hash.equals(keepTokenHash)) {
                continue;
            }
            redis.delete(AuthConstants.REDIS_TOKEN + hash);
            redis.opsForSet().remove(userTokensKey, hash);
            redis.opsForZSet().remove(AuthConstants.REDIS_ONLINE, hash);
        }
    }

    public void revokeAll(Long userId) {
        String userTokensKey = AuthConstants.REDIS_USER_TOKENS + userId;
        Set<String> hashes = redis.opsForSet().members(userTokensKey);
        if (hashes != null && !hashes.isEmpty()) {
            redis.delete(hashes.stream().map(h -> AuthConstants.REDIS_TOKEN + h).toList());
            redis.opsForZSet().remove(AuthConstants.REDIS_ONLINE, hashes.toArray());
        }
        redis.delete(userTokensKey);
    }

    private static String truncate(String value, int max) {
        return value.length() <= max ? value : value.substring(0, max);
    }
}