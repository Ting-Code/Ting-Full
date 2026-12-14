package com.ting.system.menu.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.system.auth.service.PermissionService;
import com.ting.system.menu.dto.MenuSaveRequest;
import com.ting.system.menu.dto.MenuView;
import com.ting.system.menu.entity.SysMenu;
import com.ting.system.menu.mapper.SysMenuMapper;
import com.ting.system.role.entity.SysRoleMenu;
import com.ting.system.role.mapper.SysRoleMenuMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

@Service
@RequiredArgsConstructor
public class MenuService {

    private static final long ROOT = 0L;

    private final SysMenuMapper menuMapper;
    private final SysRoleMenuMapper roleMenuMapper;
    private final PermissionService permissionService;

    public List<MenuView> tree() {
        List<SysMenu> menus = menuMapper.selectList(Wrappers.<SysMenu>lambdaQuery()
                .orderByAsc(SysMenu::getSort, SysMenu::getId));
        Map<Long, MenuView> nodes = new LinkedHashMap<>();
        for (SysMenu m : menus) {
            nodes.put(m.getId(), new MenuView(m.getId(), m.getParentId(), m.getType(), m.getName(), m.getPath(),
                    m.getComponent(), m.getIcon(), m.getPermCode(), m.getSort(), m.getVisible(), m.getStatus(),
                    new ArrayList<>()));
        }
        List<MenuView> roots = new ArrayList<>();
        for (MenuView node : nodes.values()) {
            MenuView parent = nodes.get(node.parentId());
            if (parent == null) {
                roots.add(node);
            } else {
                parent.children().add(node);
            }
        }
        return roots;
    }

    @Transactional
    public Long create(MenuSaveRequest request) {
        validate(request, null);
        SysMenu menu = new SysMenu();
        apply(menu, request);
        menuMapper.insert(menu);
        permissionService.evictAll();
        return menu.getId();
    }

    @Transactional
    public void update(Long id, MenuSaveRequest request) {
        SysMenu menu = require(id);
        if (id.equals(request.parentId())) {
            throw new BizException("上级菜单不能是自己");
        }
        if (isDescendant(request.parentId(), id)) {
            throw new BizException("不能把菜单移到自己的下级下面");
        }
        validate(request, id);
        apply(menu, request);
        menuMapper.updateById(menu);
        permissionService.evictAll();
    }

    @Transactional
    public void delete(Long id) {
        require(id);
        if (menuMapper.selectCount(Wrappers.<SysMenu>lambdaQuery().eq(SysMenu::getParentId, id)) > 0) {
            throw new BizException("请先删除下级菜单或按钮");
        }
        roleMenuMapper.delete(Wrappers.<SysRoleMenu>lambdaQuery().eq(SysRoleMenu::getMenuId, id));
        menuMapper.deleteById(id);
        permissionService.evictAll();
    }

    private SysMenu require(Long id) {
        SysMenu menu = menuMapper.selectById(id);
        if (menu == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "菜单不存在");
        }
        return menu;
    }

    /**
     * 目录下挂目录或页面，页面下只挂按钮，按钮下不能再挂东西。
     */
    private void validate(MenuSaveRequest request, Long excludeId) {
        String type = request.type();
        if (request.parentId() != ROOT) {
            SysMenu parent = require(request.parentId());
            if (SysMenu.TYPE_BUTTON.equals(parent.getType())) {
                throw new BizException("按钮下面不能再加菜单");
            }
            if (SysMenu.TYPE_MENU.equals(parent.getType()) && !SysMenu.TYPE_BUTTON.equals(type)) {
                throw new BizException("页面下面只能加按钮");
            }
        } else if (SysMenu.TYPE_BUTTON.equals(type)) {
            throw new BizException("按钮必须挂在页面下面");
        }
        if (!SysMenu.TYPE_BUTTON.equals(type) && !StringUtils.hasText(request.path())) {
            throw new BizException("目录和页面必须填写路由");
        }
        if (SysMenu.TYPE_MENU.equals(type) && !StringUtils.hasText(request.component())) {
            throw new BizException("页面必须填写组件");
        }
        if (SysMenu.TYPE_BUTTON.equals(type) && !StringUtils.hasText(request.permCode())) {
            throw new BizException("按钮必须填写权限码");
        }
        if (StringUtils.hasText(request.permCode())) {
            long count = menuMapper.selectCount(Wrappers.<SysMenu>lambdaQuery()
                    .eq(SysMenu::getPermCode, request.permCode())
                    .ne(excludeId != null, SysMenu::getId, excludeId));
            if (count > 0) {
                throw new BizException(ErrorCode.CONFLICT, "权限码已被其他菜单使用");
            }
        }
    }

    private boolean isDescendant(Long candidateId, Long ancestorId) {
        Long current = candidateId;
        while (current != null && current != ROOT) {
            if (current.equals(ancestorId)) {
                return true;
            }
            SysMenu menu = menuMapper.selectById(current);
            current = menu == null ? null : menu.getParentId();
        }
        return false;
    }

    private static void apply(SysMenu menu, MenuSaveRequest request) {
        boolean button = SysMenu.TYPE_BUTTON.equals(request.type());
        menu.setParentId(request.parentId());
        menu.setType(request.type());
        menu.setName(request.name().trim());
        menu.setPath(button ? null : blankToNull(request.path()));
        menu.setComponent(SysMenu.TYPE_MENU.equals(request.type()) ? blankToNull(request.component()) : null);
        menu.setIcon(button ? null : blankToNull(request.icon()));
        menu.setPermCode(blankToNull(request.permCode()));
        menu.setSort(request.sort());
        menu.setVisible(button ? 1 : request.visible());
        menu.setStatus(request.status());
    }

    private static String blankToNull(String value) {
        return StringUtils.hasText(value) ? value.trim() : null;
    }
}
