package com.ting.system.user.dto;

import java.util.List;

public record UserDetail(
        Long id,
        String username,
        String nickname,
        String email,
        String phone,
        Long deptId,
        Integer status,
        boolean superAdmin,
        String remark,
        List<Long> roleIds) {
}
