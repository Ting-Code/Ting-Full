package com.ting.system.auth.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;

/**
 * @param client WEB（默认，Token 放 HttpOnly Cookie）或 CLI（Token 在响应体里返回）
 */
public record LoginRequest(
        @NotBlank(message = "请输入用户名") @Size(max = 64, message = "用户名过长") String username,
        @NotBlank(message = "请输入密码") @Size(max = 128, message = "密码过长") String password,
        @NotBlank(message = "验证码已失效，请刷新") String captchaId,
        @NotBlank(message = "请输入验证码") String captchaCode,
        LoginClient client) {

    public LoginClient clientOrDefault() {
        return client == null ? LoginClient.WEB : client;
    }
}
