package com.ting.system.auth.dto;

import java.util.ArrayList;
import java.util.List;

/**
 * 前端侧边栏和路由用的菜单节点（不含按钮）。
 */
public record MenuNode(
        Long id,
        Long parentId,
        String type,
        String name,
        String path,
        String component,
        String icon,
        boolean visible,
        List<MenuNode> children) {

    public MenuNode {
        children = children == null ? new ArrayList<>() : children;
    }
}
