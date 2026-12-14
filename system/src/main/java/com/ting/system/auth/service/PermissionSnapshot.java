package com.ting.system.auth.service;

import com.ting.common.core.auth.DataScope;

import java.util.Set;

/**
 * 缓存在 Redis 的用户权限快照。
 */
public record PermissionSnapshot(
        Long userId,
        String username,
        Long deptId,
        boolean superAdmin,
        Set<String> roles,
        Set<String> permissions,
        DataScope dataScope) {
}
