package com.ting.system.menu.controller;

import com.ting.common.core.result.R;
import com.ting.system.monitor.oplog.OperLog;
import com.ting.system.menu.dto.MenuSaveRequest;
import com.ting.system.menu.dto.MenuView;
import com.ting.system.menu.service.MenuService;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/menus")
@RequiredArgsConstructor
public class MenuController {

    private final MenuService menuService;

    /** 角色授权时也要选菜单 */
    @GetMapping("/tree")
    @PreAuthorize("@perm.any('system:menu:list', 'system:role:query')")
    public R<List<MenuView>> tree() {
        return R.ok(menuService.tree());
    }

    @PostMapping
    @PreAuthorize("@perm.has('system:menu:create')")
    @OperLog(module = "菜单管理", action = "新增菜单")
    public R<Long> create(@Valid @RequestBody MenuSaveRequest request) {
        return R.ok(menuService.create(request));
    }

    @PutMapping("/{id}")
    @PreAuthorize("@perm.has('system:menu:update')")
    @OperLog(module = "菜单管理", action = "修改菜单")
    public R<Void> update(@PathVariable Long id, @Valid @RequestBody MenuSaveRequest request) {
        menuService.update(id, request);
        return R.ok();
    }

    @DeleteMapping("/{id}")
    @PreAuthorize("@perm.has('system:menu:delete')")
    @OperLog(module = "菜单管理", action = "删除菜单")
    public R<Void> delete(@PathVariable Long id) {
        menuService.delete(id);
        return R.ok();
    }
}
