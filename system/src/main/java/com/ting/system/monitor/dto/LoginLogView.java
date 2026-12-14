package com.ting.system.monitor.dto;

import java.time.LocalDateTime;

public record LoginLogView(
        Long id,
        Long userId,
        String username,
        String loginType,
        String client,
        String ip,
        String userAgent,
        Integer status,
        String msg,
        LocalDateTime createdAt) {
}
