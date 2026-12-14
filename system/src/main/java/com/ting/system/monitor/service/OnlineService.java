package com.ting.system.monitor.service;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.system.auth.service.TokenService;
import com.ting.system.dept.entity.SysDept;
import com.ting.system.dept.mapper.SysDeptMapper;
import com.ting.system.monitor.dto.OnlineSessionView;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.Cursor;
import org.springframework.data.redis.core.RedisCallback;
import org.springframework.data.redis.core.ScanOptions;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.function.Function;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

/**
 * 在线用户 = Redis 里还活着的 Token 会话。没有单独的在线表，踢人就是删会话。
 */
@Slf4j
@Service
@RequiredArgsConstructor
public class OnlineService {

    private static final Pattern TOKEN_HASH = Pattern.compile("[0-9a-f]{64}");

    private final StringRedisTemplate redis;
    private final TokenService tokenService;
    private final SysUserMapper userMapper;
    private final SysDeptMapper deptMapper;

    public List<OnlineSessionView> list(String username, String ip, LoginUser viewer) {
        List<String> keys = new ArrayList<>();
        ScanOptions options = ScanOptions.scanOptions().match(AuthConstants.REDIS_TOKEN + "*").count(500).build();
        try (Cursor<String> cursor = redis.scan(options)) {
            cursor.forEachRemaining(keys::add);
        }
        if (keys.isEmpty()) {
            return List.of();
        }
        List<Object> results = redis.executePipelined((RedisCallback<Object>) connection -> {
            keys.forEach(key -> connection.hashCommands().hGetAll(key.getBytes(StandardCharsets.UTF_8)));
            return null;
        });

        List<Map<String, String>> sessions = new ArrayList<>();
        for (int i = 0; i < keys.size(); i++) {
            Map<String, String> session = toStringMap(results.get(i));
            if (StringUtils.hasText(session.get(AuthConstants.SESSION_USER_ID))) {
                session.put("id", keys.get(i).substring(AuthConstants.REDIS_TOKEN.length()));
                sessions.add(session);
            }
        }

        String usernameFilter = StringUtils.hasText(username) ? username.trim().toLowerCase(Locale.ROOT) : null;
        String ipFilter = StringUtils.hasText(ip) ? ip.trim() : null;
        sessions.removeIf(s -> (usernameFilter != null
                && !s.getOrDefault(AuthConstants.SESSION_USERNAME, "").toLowerCase(Locale.ROOT).contains(usernameFilter))
                || (ipFilter != null && !s.getOrDefault(AuthConstants.SESSION_IP, "").startsWith(ipFilter)));
        if (sessions.isEmpty()) {
            return List.of();
        }

        Set<Long> userIds = sessions.stream()
                .map(s -> Long.valueOf(s.get(AuthConstants.SESSION_USER_ID)))
                .collect(Collectors.toSet());
        Map<Long, SysUser> users = userMapper.selectByIds(userIds).stream()
                .collect(Collectors.toMap(SysUser::getId, Function.identity()));
        Set<Long> deptIds = users.values().stream().map(SysUser::getDeptId).filter(Objects::nonNull)
                .collect(Collectors.toSet());
        Map<Long, String> deptNames = deptIds.isEmpty() ? Map.of() : deptMapper.selectByIds(deptIds).stream()
                .collect(Collectors.toMap(SysDept::getId, SysDept::getName));

        return sessions.stream()
                .filter(s -> visible(users.get(Long.valueOf(s.get(AuthConstants.SESSION_USER_ID))), viewer))
                .map(s -> toView(s, users, deptNames, viewer))
                .sorted(Comparator.comparing(OnlineSessionView::loginAt, Comparator.nullsLast(Comparator.reverseOrder())))
                .toList();
    }

    public void kick(String tokenHash, LoginUser operator) {
        if (!TOKEN_HASH.matcher(tokenHash).matches()) {
            throw new BizException(ErrorCode.NOT_FOUND, "会话不存在或已下线");
        }
        if (tokenHash.equals(operator.tokenHash())) {
            throw new BizException("不能强制下线自己当前的会话，请用退出登录");
        }
        Map<String, String> session = tokenService.find(tokenHash);
        String userId = session.get(AuthConstants.SESSION_USER_ID);
        if (!StringUtils.hasText(userId)) {
            throw new BizException(ErrorCode.NOT_FOUND, "会话不存在或已下线");
        }
        SysUser target = userMapper.selectById(Long.valueOf(userId));
        if (!visible(target, operator)) {
            throw new BizException(ErrorCode.FORBIDDEN, "没有该用户的数据权限");
        }
        if (!operator.superAdmin() && target != null && Boolean.TRUE.equals(target.getSuperAdmin())) {
            throw new BizException(ErrorCode.FORBIDDEN, "不能强制下线超级管理员");
        }
        tokenService.revoke(Long.valueOf(userId), tokenHash);
        log.info("强制下线 operator={} target={} session={}", operator.userId(), userId, tokenHash.substring(0, 8));
    }

    /**
     * 在线会话按会话所属用户过数据范围；用户已被删除的残留会话只有「全部数据」能看到。
     */
    private static boolean visible(SysUser user, LoginUser viewer) {
        if (user == null) {
            return viewer.dataScope().all();
        }
        return viewer.dataScope().allows(user.getDeptId(), user.getId(), viewer.userId());
    }

    private static OnlineSessionView toView(Map<String, String> s, Map<Long, SysUser> users,
                                            Map<Long, String> deptNames, LoginUser viewer) {
        Long userId = Long.valueOf(s.get(AuthConstants.SESSION_USER_ID));
        SysUser user = users.get(userId);
        String id = s.get("id");
        return new OnlineSessionView(
                id,
                userId,
                s.get(AuthConstants.SESSION_USERNAME),
                user == null ? null : user.getNickname(),
                user == null || user.getDeptId() == null ? null : deptNames.get(user.getDeptId()),
                s.get(AuthConstants.SESSION_CLIENT),
                s.get(AuthConstants.SESSION_IP),
                s.get(AuthConstants.SESSION_USER_AGENT),
                toTime(s.get(AuthConstants.SESSION_LOGIN_AT)),
                toTime(s.getOrDefault(AuthConstants.SESSION_LAST_ACCESS_AT, s.get(AuthConstants.SESSION_LOGIN_AT))),
                toTime(s.get(AuthConstants.SESSION_EXPIRE_AT)),
                id.equals(viewer.tokenHash()));
    }

    private static Map<String, String> toStringMap(Object raw) {
        Map<String, String> map = new HashMap<>();
        if (raw instanceof Map<?, ?> m) {
            m.forEach((k, v) -> map.put(asString(k), asString(v)));
        }
        return map;
    }

    private static String asString(Object value) {
        return value instanceof byte[] bytes ? new String(bytes, StandardCharsets.UTF_8) : String.valueOf(value);
    }

    private static LocalDateTime toTime(String epochMillis) {
        if (!StringUtils.hasText(epochMillis)) {
            return null;
        }
        return LocalDateTime.ofInstant(Instant.ofEpochMilli(Long.parseLong(epochMillis)), ZoneId.systemDefault());
    }
}
