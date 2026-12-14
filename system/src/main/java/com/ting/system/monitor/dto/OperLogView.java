package com.ting.system.monitor.dto;

import java.time.LocalDateTime;

/**
 * 列表和详情共用；列表不返回参数和浏览器信息，减少传输。
 */
public record OperLogView(
        Long id,
        Long userId,
        String username,
        String module,
        String action,
        String requestMethod,
        String requestUri,
        String handler,
        String ip,
        String userAgent,
        String params,
        Integer status,
        String errorMsg,
        Integer costMs,
        String traceId,
        LocalDateTime createdAt) {
}
