package com.ting.doc.doc.dto;

import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;

/** 按版本保存：version 必须是当前读到的版本号。 */
public record DocUpdateRequest(
        @NotBlank(message = "请填写标题") @Size(max = 200, message = "标题过长") String title,
        @Size(max = 1_000_000, message = "正文过长") String body,
        @NotNull(message = "请提供版本号") @Min(value = 1, message = "版本号无效") Integer version) {
}
