package com.ting.system.user.dto;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Pattern;

public record ResetPasswordRequest(
        @NotBlank(message = "请输入新密码")
        @Pattern(regexp = UserPasswordRule.REGEX, message = UserPasswordRule.MESSAGE)
        String password) {
}
