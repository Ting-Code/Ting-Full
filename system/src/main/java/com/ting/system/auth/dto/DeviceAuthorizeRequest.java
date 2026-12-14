package com.ting.system.auth.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

public record DeviceAuthorizeRequest(
        @NotBlank(message = "请输入设备码") @Size(max = 32, message = "设备码过长") String userCode) {
}
