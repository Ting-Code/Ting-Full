package com.ting.system.auth.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record ProfileUpdateRequest(
        @NotBlank(message = "请输入显示名") @Size(max = 64, message = "显示名最多 64 个字") String nickname,
        @Size(max = 32, message = "手机号最多 32 位") String phone) {
}
