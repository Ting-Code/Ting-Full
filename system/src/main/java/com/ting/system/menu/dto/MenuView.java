package com.ting.system.menu.dto;

import java.util.ArrayList;
import java.util.List;

/**
 * 菜单管理页用的完整节点（含按钮）。
 */
public record MenuView(
        Long id,
        Long parentId,
        String type,
        String name,
        String path,
        String component,
        String icon,
        String permCode,
        Integer sort,
        Integer visible,
        Integer status,
        List<MenuView> children) {

    public MenuView {
        children = children == null ? new ArrayList<>() : children;
    }
}
