package com.ting.doc.doc.dto;

import java.time.LocalDateTime;

public record DocSummary(
        Long id,
        String title,
        String slug,
        Integer version,
        LocalDateTime updatedAt,
        String publicPath) {
}
