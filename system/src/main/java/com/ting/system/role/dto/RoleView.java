package com.ting.system.role.dto;

import java.time.LocalDateTime;

public record RoleView(
        Long id,
        String code,
        String name,
        Integer dataScope,
        Integer sort,
        Integer status,
        String remark,
        LocalDateTime createdAt) {
}
