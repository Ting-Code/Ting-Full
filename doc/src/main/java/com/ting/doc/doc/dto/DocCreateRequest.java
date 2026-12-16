package com.ting.doc.doc.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record DocCreateRequest(
        @NotBlank(message = "请填写标题") @Size(max = 200, message = "标题过长") String title) {
}