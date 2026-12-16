package com.ting.doc.doc.dto;

import java.time.LocalDateTime;

public record DocView(
        Long id,
        Long ownerId,
        String title,
        String slug,
        String body,
        Integer version,
        LocalDateTime createdAt,
        LocalDateTime updatedAt,
        /** 相对路径，前端拼当前网关源 */
        String publicPath) {
}
