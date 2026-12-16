package com.ting.doc.doc.dto;

import java.time.LocalDateTime;

public record ProposalView(
        Long id,
        Long docId,
        Long proposerId,
        String newBody,
        Integer baseVersion,
        Integer status,
        LocalDateTime createdAt) {
}
