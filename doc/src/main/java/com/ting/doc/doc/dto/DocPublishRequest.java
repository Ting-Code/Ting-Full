package com.ting.doc.doc.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

/** CLI / Agent 一键发布：上传 HTML，立刻拿到公开链接。 */
public record DocPublishRequest(
        @Size(max = 200, message = "标题过长") String title,
        @Size(max = 64, message = "短码过长") String slug,
        @NotBlank(message = "请提供 HTML") @Size(max = 2_000_000, message = "HTML 过大") String html) {
}
