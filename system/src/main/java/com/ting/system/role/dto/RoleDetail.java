package com.ting.system.role.dto;

import java.util.List;

public record RoleDetail(
        Long id,
        String code,
        String name,
        Integer dataScope,
        Integer sort,
        Integer status,
        String remark,
        List<Long> menuIds,
        List<Long> deptIds) {
}
