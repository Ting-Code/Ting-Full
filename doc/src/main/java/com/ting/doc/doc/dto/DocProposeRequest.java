package com.ting.doc.doc.dto;

import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;

public record DocProposeRequest(
        @Size(max = 1_000_000, message = "正文过长") String newBody,
        @NotNull(message = "请提供基于的版本号") @Min(1) Integer baseVersion) {
}
