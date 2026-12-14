package com.ting.common.security;

import java.util.Arrays;

/**
 * 权限码检查，注册成名为 perm 的 Bean，在接口上写：
 * {@code @PreAuthorize("@perm.has('system:user:create')")}
 */
public class PermissionChecker {

    public boolean has(String permission) {
        return SecurityUtils.currentUser()
                .map(user -> user.superAdmin() || user.permissions().contains(permission))
                .orElse(false);
    }

    public boolean any(String... permissions) {
        return Arrays.stream(permissions).anyMatch(this::has);
    }
}
