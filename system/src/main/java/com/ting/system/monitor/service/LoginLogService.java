package com.ting.system.monitor.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.page.PageResult;
import com.ting.common.mybatis.Pages;
import com.ting.system.auth.service.UserVisibility;
import com.ting.system.config.AsyncConfig;
import com.ting.system.monitor.dto.LoginAttempt;
import com.ting.system.monitor.dto.LoginLogPageQuery;
import com.ting.system.monitor.dto.LoginLogView;
import com.ting.system.monitor.entity.SysLoginLog;
import com.ting.system.monitor.mapper.SysLoginLogMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Async;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.time.LocalDateTime;
import java.util.List;

@Slf4j
@Service
@RequiredArgsConstructor
public class LoginLogService {

    private static final int SUCCESS = 1;
    private static final int FAILURE = 0;

    private final SysLoginLogMapper loginLogMapper;
    private final UserVisibility userVisibility;

    @Async(AsyncConfig.LOG_EXECUTOR)
    public void success(LoginAttempt attempt, Long userId) {
        save(attempt, userId, SUCCESS, "");
    }

    @Async(AsyncConfig.LOG_EXECUTOR)
    public void failure(LoginAttempt attempt, String reason) {
        save(attempt, null, FAILURE, reason);
    }

    public PageResult<LoginLogView> page(LoginLogPageQuery query) {
        String username = trimToNull(query.getUsername());
        String ip = trimToNull(query.getIp());
        var wrapper = Wrappers.<SysLoginLog>lambdaQuery()
                .like(username != null, SysLoginLog::getUsername, username)
                .likeRight(ip != null, SysLoginLog::getIp, ip)
                .eq(query.getStatus() != null, SysLoginLog::getStatus, query.getStatus())
                .eq(StringUtils.hasText(query.getLoginType()), SysLoginLog::getLoginType, query.getLoginType())
                .ge(query.getBeginDate() != null, SysLoginLog::getCreatedAt,
                        query.getBeginDate() == null ? null : query.getBeginDate().atStartOfDay())
                .lt(query.getEndDate() != null, SysLoginLog::getCreatedAt,
                        query.getEndDate() == null ? null : query.getEndDate().plusDays(1).atStartOfDay());
        // 失败登录 userId 为空，非「全部」不展示，避免泄露探测信息
        List<Long> visibleUserIds = userVisibility.visibleUserIds();
        if (visibleUserIds != null) {
            if (visibleUserIds.isEmpty()) {
                wrapper.apply("1 = 0");
            } else {
                wrapper.in(SysLoginLog::getUserId, visibleUserIds);
            }
        }
        wrapper.orderByDesc(SysLoginLog::getId);
        var page = loginLogMapper.selectPage(Pages.of(query), wrapper);
        return Pages.toResult(page, logs -> logs.stream().map(LoginLogService::toView).toList());
    }

    private void save(LoginAttempt attempt, Long userId, int status, String msg) {
        SysLoginLog entry = new SysLoginLog();
        entry.setUserId(userId);
        entry.setUsername(truncate(attempt.username(), 128));
        entry.setLoginType(attempt.type().name());
        entry.setClient(attempt.client().name());
        entry.setIp(attempt.ip() == null ? "" : attempt.ip());
        entry.setUserAgent(attempt.userAgent() == null ? "" : truncate(attempt.userAgent(), 255));
        entry.setStatus(status);
        entry.setMsg(truncate(msg, 255));
        entry.setCreatedAt(LocalDateTime.now());
        try {
            loginLogMapper.insert(entry);
        } catch (RuntimeException e) {
            log.error("写登录日志失败 username={}", attempt.username(), e);
        }
    }

    private static LoginLogView toView(SysLoginLog l) {
        return new LoginLogView(l.getId(), l.getUserId(), l.getUsername(), l.getLoginType(), l.getClient(), l.getIp(),
                l.getUserAgent(), l.getStatus(), l.getMsg(), l.getCreatedAt());
    }

    private static String trimToNull(String value) {
        return StringUtils.hasText(value) ? value.trim() : null;
    }

    private static String truncate(String value, int max) {
        return value.length() <= max ? value : value.substring(0, max);
    }
}
