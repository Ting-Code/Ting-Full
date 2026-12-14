package com.ting.system.role.controller;

import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.R;
import com.ting.system.monitor.oplog.OperLog;
import com.ting.system.role.dto.RoleDetail;
import com.ting.system.role.dto.RoleOption;
import com.ting.system.role.dto.RolePageQuery;
import com.ting.system.role.dto.RoleSaveRequest;
import com.ting.system.role.dto.RoleView;
import com.ting.system.role.service.RoleService;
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
@RequestMapping("/roles")
@RequiredArgsConstructor
public class RoleController {

    private final RoleService roleService;

    @GetMapping("/page")
    @PreAuthorize("@perm.has('system:role:list')")
    public R<PageResult<RoleView>> page(@Valid RolePageQuery query) {
        return R.ok(roleService.page(query));
    }

    /** 用户表单里选角色 */
    @GetMapping("/options")
    @PreAuthorize("@perm.any('system:user:create', 'system:user:update', 'system:role:list')")
    public R<List<RoleOption>> options() {
        return R.ok(roleService.options());
    }

    @GetMapping("/{id}")
    @PreAuthorize("@perm.has('system:role:query')")
    public R<RoleDetail> detail(@PathVariable Long id) {
        return R.ok(roleService.detail(id));
    }

    @PostMapping
    @PreAuthorize("@perm.has('system:role:create')")
    @OperLog(module = "角色管理", action = "新增角色")
    public R<Long> create(@Valid @RequestBody RoleSaveRequest request) {
        return R.ok(roleService.create(request));
    }

    @PutMapping("/{id}")
    @PreAuthorize("@perm.has('system:role:update')")
    @OperLog(module = "角色管理", action = "修改角色")
    public R<Void> update(@PathVariable Long id, @Valid @RequestBody RoleSaveRequest request) {
        roleService.update(id, request);
        return R.ok();
    }

    @DeleteMapping("/{id}")
    @PreAuthorize("@perm.has('system:role:delete')")
    @OperLog(module = "角色管理", action = "删除角色")
    public R<Void> delete(@PathVariable Long id) {
        roleService.delete(id);
        return R.ok();
    }
}
