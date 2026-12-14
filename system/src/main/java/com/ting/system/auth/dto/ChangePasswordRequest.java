package com.ting.system.auth.dto;

import com.ting.system.user.dto.UserPasswordRule;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;

public record ChangePasswordRequest(
        @NotBlank(message = "请输入当前密码") String oldPassword,
        @NotBlank(message = "请输入新密码")
        @Pattern(regexp = UserPasswordRule.REGEX, message = UserPasswordRule.MESSAGE)
        String newPassword) {
}
