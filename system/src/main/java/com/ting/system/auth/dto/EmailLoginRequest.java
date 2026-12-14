package com.ting.system.auth.dto;

import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;

public record EmailLoginRequest(
        @NotBlank(message = "请输入邮箱") @Email(message = "邮箱格式不正确") @Size(max = 128, message = "邮箱过长") String email,
        @NotBlank(message = "请输入邮箱验证码") @Pattern(regexp = "\\d{6}", message = "验证码是 6 位数字") String code,
        LoginClient client) {

    public LoginClient clientOrDefault() {
        return client == null ? LoginClient.WEB : client;
    }
}
