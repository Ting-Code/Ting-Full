package com.ting.system.dept.dto;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

public record DeptNode(
        Long id,
        Long parentId,
        String name,
        Integer sort,
        String leader,
        String phone,
        Integer status,
        LocalDateTime createdAt,
        boolean disabled,
        List<DeptNode> children) {

    public DeptNode {
        children = children == null ? new ArrayList<>() : children;
    }
}
