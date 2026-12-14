package com.ting.system.monitor.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.mybatis.Pages;
import com.ting.system.auth.service.UserVisibility;
import com.ting.system.config.AsyncConfig;
import com.ting.system.monitor.dto.OperLogPageQuery;
import com.ting.system.monitor.dto.OperLogView;
import com.ting.system.monitor.entity.SysOperLog;
import com.ting.system.monitor.mapper.SysOperLogMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Async;
import org.springframework.stereotype.Service;
import org.springframework.util.StringUtils;

import java.util.List;
import java.util.Set;

@Slf4j
@Service
@RequiredArgsConstructor
public class OperLogService {

    /** 列表不查的大字段 */
    private static final Set<String> DETAIL_ONLY_COLUMNS = Set.of("params", "user_agent");

    private final SysOperLogMapper operLogMapper;
    private final UserVisibility userVisibility;

    @Async(AsyncConfig.LOG_EXECUTOR)
    public void record(SysOperLog entry) {
        try {
            operLogMapper.insert(entry);
        } catch (RuntimeException e) {
            log.error("写操作日志失败 module={} action={} traceId={}", entry.getModule(), entry.getAction(),
                    entry.getTraceId(), e);
        }
    }

    public PageResult<OperLogView> page(OperLogPageQuery query) {
        String username = trimToNull(query.getUsername());
        String action = trimToNull(query.getAction());
        var wrapper = Wrappers.<SysOperLog>lambdaQuery()
                .select(SysOperLog.class, field -> !DETAIL_ONLY_COLUMNS.contains(field.getColumn()))
                .like(username != null, SysOperLog::getUsername, username)
                .eq(StringUtils.hasText(query.getModule()), SysOperLog::getModule, query.getModule())
                .like(action != null, SysOperLog::getAction, action)
                .eq(query.getStatus() != null, SysOperLog::getStatus, query.getStatus())
                .ge(query.getBeginDate() != null, SysOperLog::getCreatedAt,
                        query.getBeginDate() == null ? null : query.getBeginDate().atStartOfDay())
                .lt(query.getEndDate() != null, SysOperLog::getCreatedAt,
                        query.getEndDate() == null ? null : query.getEndDate().plusDays(1).atStartOfDay());
        List<Long> visibleUserIds = userVisibility.visibleUserIds();
        if (visibleUserIds != null) {
            if (visibleUserIds.isEmpty()) {
                wrapper.apply("1 = 0");
            } else {
                wrapper.in(SysOperLog::getUserId, visibleUserIds);
            }
        }
        wrapper.orderByDesc(SysOperLog::getId);
        var page = operLogMapper.selectPage(Pages.of(query), wrapper);
        return Pages.toResult(page, logs -> logs.stream().map(OperLogService::toView).toList());
    }

    public OperLogView detail(Long id) {
        SysOperLog entry = operLogMapper.selectById(id);
        if (entry == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "操作日志不存在");
        }
        if (!userVisibility.canSeeUser(entry.getUserId())) {
            throw new BizException(ErrorCode.FORBIDDEN, "没有该操作日志的数据权限");
        }
        return toView(entry);
    }

    private static OperLogView toView(SysOperLog l) {
        return new OperLogView(l.getId(), l.getUserId(), l.getUsername(), l.getModule(), l.getAction(),
                l.getRequestMethod(), l.getRequestUri(), l.getHandler(), l.getIp(), l.getUserAgent(), l.getParams(),
                l.getStatus(), l.getErrorMsg(), l.getCostMs(), l.getTraceId(), l.getCreatedAt());
    }

    private static String trimToNull(String value) {
        return StringUtils.hasText(value) ? value.trim() : null;
    }
}
