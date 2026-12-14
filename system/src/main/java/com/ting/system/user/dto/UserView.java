package com.ting.system.user.dto;

import java.time.LocalDateTime;
import java.util.List;

public record UserView(
        Long id,
        String username,
        String nickname,
        String email,
        String phone,
        Long deptId,
        String deptName,
        Integer status,
        boolean superAdmin,
        List<String> roleNames,
        LocalDateTime lastLoginAt,
        LocalDateTime createdAt) {
}
