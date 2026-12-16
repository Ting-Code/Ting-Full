package com.ting.system.auth.service;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.system.auth.dto.LoginClient;
import com.ting.system.oauth.OAuthProperties;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.web.util.UriComponentsBuilder;

import java.net.URI;
import java.security.SecureRandom;
import java.time.Duration;
import java.util.Base64;
import java.util.Map;

/**
 * 飞书式 CLI 登录：浏览器登录后跳回本机 localhost，用一次性 code 换会话 Token。
 */
@Service
@RequiredArgsConstructor
public class CliBrowserAuthService {

    private static final Duration CODE_TTL = Duration.ofMinutes(2);
    private final SecureRandom random = new SecureRandom();
    private final StringRedisTemplate redis;
    private final TokenService tokenService;
    private final SysUserMapper userMapper;
    private final OAuthProperties oauthProperties;

    public void assertLocalCallback(String redirectUri) {
        URI uri;
        try {
            uri = URI.create(redirectUri);
        } catch (Exception e) {
            throw new BizException(ErrorCode.BAD_REQUEST, "redirect_uri 无效");
        }
        String host = uri.getHost();
        if (host == null || !(host.equals("127.0.0.1") || host.equals("localhost"))) {
            throw new BizException(ErrorCode.BAD_REQUEST, "redirect_uri 只允许本机回跳");
        }
        if (!"http".equalsIgnoreCase(uri.getScheme())) {
            throw new BizException(ErrorCode.BAD_REQUEST, "redirect_uri 须为 http");
        }
        if (uri.getPort() <= 0 || uri.getPort() > 65535) {
            throw new BizException(ErrorCode.BAD_REQUEST, "redirect_uri 端口无效");
        }
        String path = uri.getPath() == null ? "" : uri.getPath();
        if (!"/callback".equals(path)) {
            throw new BizException(ErrorCode.BAD_REQUEST, "redirect_uri 路径须为 /callback");
        }
    }

    /** 未登录：跳前端登录并带回本授权地址 */
    public String buildLoginRedirect(String authorizeUrl) {
        return UriComponentsBuilder.fromUriString(oauthProperties.getLoginUrl())
                .queryParam("redirect", authorizeUrl)
                .encode()
                .build()
                .toUriString();
    }

    public String createCode(LoginUser user, String state, String redirectUri) {
        assertLocalCallback(redirectUri);
        byte[] bytes = new byte[24];
        random.nextBytes(bytes);
        String code = Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
        String key = AuthConstants.REDIS_CLI_CODE + code;
        redis.opsForHash().putAll(key, Map.of(
                "userId", String.valueOf(user.userId()),
                "state", state,
                "redirectUri", redirectUri));
        redis.expire(key, CODE_TTL);
        return code;
    }

    public String exchange(String code, String state, String redirectUri, String ip, String userAgent) {
        assertLocalCallback(redirectUri);
        String key = AuthConstants.REDIS_CLI_CODE + code;
        Map<Object, Object> raw = redis.opsForHash().entries(key);
        redis.delete(key);
        if (raw == null || raw.isEmpty()) {
            throw new BizException(ErrorCode.UNAUTHORIZED, "授权码无效或已过期，请重试 ting login");
        }
        if (!state.equals(String.valueOf(raw.get("state")))) {
            throw new BizException(ErrorCode.BAD_REQUEST, "state 不匹配");
        }
        if (!redirectUri.equals(String.valueOf(raw.get("redirectUri")))) {
            throw new BizException(ErrorCode.BAD_REQUEST, "redirect_uri 不匹配");
        }
        Long userId = Long.valueOf(String.valueOf(raw.get("userId")));
        SysUser user = userMapper.selectById(userId);
        if (user == null || user.getStatus() == null || user.getStatus() != 1) {
            throw new BizException(ErrorCode.UNAUTHORIZED, "账号不可用");
        }
        return tokenService.create(user, LoginClient.CLI, ip, userAgent);
    }
}
