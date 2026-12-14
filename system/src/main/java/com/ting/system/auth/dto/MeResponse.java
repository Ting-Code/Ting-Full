package com.ting.system.auth.dto;

import java.util.List;
import java.util.Set;

/**
 * 登录后前端初始化所需的一切：用户、角色、权限码、菜单树。
 *
 * @param permissions 超级管理员为 ["*"]
 */
public record MeResponse(UserProfile user, Set<String> roles, Set<String> permissions, List<MenuNode> menus) {

    public record UserProfile(Long id, String username, String nickname, String email, String avatar, Long deptId,
                              boolean passwordExpired) {
    }
}
