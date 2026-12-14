package com.ting.system.monitor.dto;

import java.time.LocalDateTime;

/**
 * @param id      Token 的 SHA-256，不是 Token 本身，拿到它也登录不了
 * @param current 是否是查看者自己这次的会话
 */
public record OnlineSessionView(
        String id,
        Long userId,
        String username,
        String nickname,
        String deptName,
        String client,
        String ip,
        String userAgent,
        LocalDateTime loginAt,
        LocalDateTime lastAccessAt,
        LocalDateTime expireAt,
        boolean current) {
}
