package com.ting.system.auth.dto;

import jakarta.validation.constraints.NotBlank;

public record DeviceTokenRequest(@NotBlank(message = "缺少 device_code") String deviceCode) {
}
