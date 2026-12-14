package com.ting.system.user.dto;

import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;

import java.util.List;

public record UserCreateRequest(
        @NotBlank(message = "请输入用户名")
        @Pattern(regexp = "^[a-zA-Z][a-zA-Z0-9_.-]{2,31}$", message = "用户名 3-32 位，字母开头，可含数字、下划线、点、短横线")
        String username,
        @NotBlank(message = "请输入显示名") @Size(max = 64, message = "显示名最多 64 个字") String nickname,
        @NotBlank(message = "请输入初始密码")
        @Pattern(regexp = UserPasswordRule.REGEX, message = UserPasswordRule.MESSAGE)
        String password,
        @Email(message = "邮箱格式不正确") @Size(max = 128, message = "邮箱最多 128 个字符") String email,
        @Size(max = 32, message = "手机号最多 32 位") String phone,
        Long deptId,
        @NotNull(message = "请选择状态") @Min(0) @Max(1) Integer status,
        List<Long> roleIds,
        @Size(max = 255, message = "备注最多 255 个字") String remark) {
}
