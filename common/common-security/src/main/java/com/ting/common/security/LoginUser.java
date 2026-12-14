package com.ting.common.security;

import com.ting.common.core.auth.DataScope;

import java.util.Set;

/**
 * 当前登录用户。由网关传来的用户编号 + 服务端权限快照组成。
 *
 * @param tokenHash   本次会话的 Token 哈希，登出、踢人用
 * @param superAdmin  超级管理员跳过权限码检查
 * @param permissions 权限码，如 system:user:create
 * @param dataScope   数据范围，查询时按它加条件
 */
public record LoginUser(
        Long userId,
        String username,
        String tokenHash,
        Long deptId,
        boolean superAdmin,
        Set<String> roles,
        Set<String> permissions,
        DataScope dataScope) {
}
