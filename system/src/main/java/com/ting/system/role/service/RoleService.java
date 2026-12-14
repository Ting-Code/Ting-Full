package com.ting.system.role.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.mybatis.DataScopes;
import com.ting.common.mybatis.Pages;
import com.ting.common.security.LoginUser;
import com.ting.common.security.SecurityUtils;
import com.ting.system.auth.service.PermissionService;
import com.ting.system.menu.entity.SysMenu;
import com.ting.system.menu.mapper.SysMenuMapper;
import com.ting.system.role.dto.RoleDetail;
import com.ting.system.role.dto.RoleOption;
import com.ting.system.role.dto.RolePageQuery;
import com.ting.system.role.dto.RoleSaveRequest;
import com.ting.system.role.dto.RoleView;
import com.ting.system.role.entity.SysRole;
import com.ting.system.role.entity.SysRoleDept;
import com.ting.system.role.entity.SysRoleMenu;
import com.ting.system.role.entity.SysUserRole;
import com.ting.system.role.mapper.SysRoleDeptMapper;
import com.ting.system.role.mapper.SysRoleMapper;
import com.ting.system.role.mapper.SysRoleMenuMapper;
import com.ting.system.role.mapper.SysUserRoleMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.Collection;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

@Service
@RequiredArgsConstructor
public class RoleService {

    /** 内置管理员角色，不允许删除或改编码 */
    public static final String BUILTIN_ADMIN = "admin";
    public static final int DATA_SCOPE_CUSTOM = 2;

    private final SysRoleMapper roleMapper;
    private final SysRoleMenuMapper roleMenuMapper;
    private final SysRoleDeptMapper roleDeptMapper;
    private final SysUserRoleMapper userRoleMapper;
    private final SysMenuMapper menuMapper;
    private final PermissionService permissionService;

    public PageResult<RoleView> page(RolePageQuery query) {
        LoginUser current = SecurityUtils.requireUser();
        String keyword = StringUtils.hasText(query.getKeyword()) ? query.getKeyword().trim() : null;
        var wrapper = Wrappers.<SysRole>lambdaQuery()
                .and(keyword != null, w -> w.like(SysRole::getName, keyword).or().like(SysRole::getCode, keyword))
                .eq(query.getStatus() != null, SysRole::getStatus, query.getStatus());
        // 角色无部门字段：非「全部」只看自己创建的，避免改到全局角色
        DataScopes.applyOwner(wrapper, current.dataScope(), current.userId(), SysRole::getCreatedBy)
                .orderByAsc(SysRole::getSort, SysRole::getId);
        var page = roleMapper.selectPage(Pages.of(query), wrapper);
        return Pages.toResult(page, roles -> roles.stream().map(RoleService::toView).toList());
    }

    public List<RoleOption> options() {
        return roleMapper.selectList(Wrappers.<SysRole>lambdaQuery()
                        .eq(SysRole::getStatus, 1)
                        .orderByAsc(SysRole::getSort, SysRole::getId))
                .stream()
                .map(r -> new RoleOption(r.getId(), r.getCode(), r.getName()))
                .toList();
    }

    public RoleDetail detail(Long id) {
        SysRole role = requireVisible(id);
        List<Long> menuIds = roleMenuMapper.selectList(Wrappers.<SysRoleMenu>lambdaQuery().eq(SysRoleMenu::getRoleId, id))
                .stream().map(SysRoleMenu::getMenuId).toList();
        List<Long> deptIds = roleDeptMapper.selectList(Wrappers.<SysRoleDept>lambdaQuery().eq(SysRoleDept::getRoleId, id))
                .stream().map(SysRoleDept::getDeptId).toList();
        return new RoleDetail(role.getId(), role.getCode(), role.getName(), role.getDataScope(), role.getSort(),
                role.getStatus(), role.getRemark(), menuIds, deptIds);
    }

    public SysRole require(Long id) {
        SysRole role = roleMapper.selectById(id);
        if (role == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "角色不存在");
        }
        return role;
    }

    private SysRole requireVisible(Long id) {
        SysRole role = require(id);
        LoginUser current = SecurityUtils.requireUser();
        if (current.dataScope().all()) {
            return role;
        }
        if (current.userId().equals(role.getCreatedBy())) {
            return role;
        }
        throw new BizException(ErrorCode.FORBIDDEN, "没有该角色的数据权限");
    }

    /**
     * 校验角色编号都存在且启用，给用户分配角色时用。
     */
    public void requireEnabled(Collection<Long> roleIds) {
        if (roleIds == null || roleIds.isEmpty()) {
            return;
        }
        Set<Long> ids = new LinkedHashSet<>(roleIds);
        long count = roleMapper.selectCount(Wrappers.<SysRole>lambdaQuery()
                .in(SysRole::getId, ids)
                .eq(SysRole::getStatus, 1));
        if (count != ids.size()) {
            throw new BizException("所选角色不存在或已停用");
        }
    }

    @Transactional
    public Long create(RoleSaveRequest request) {
        checkCodeUnique(request.code(), 0L);
        SysRole role = new SysRole();
        apply(role, request);
        roleMapper.insert(role);
        saveRelations(role.getId(), request);
        return role.getId();
    }

    @Transactional
    public void update(Long id, RoleSaveRequest request) {
        SysRole role = requireVisible(id);
        if (BUILTIN_ADMIN.equals(role.getCode())) {
            throw new BizException("内置管理员角色不能修改");
        }
        checkCodeUnique(request.code(), id);
        apply(role, request);
        roleMapper.updateById(role);
        roleMenuMapper.delete(Wrappers.<SysRoleMenu>lambdaQuery().eq(SysRoleMenu::getRoleId, id));
        roleDeptMapper.delete(Wrappers.<SysRoleDept>lambdaQuery().eq(SysRoleDept::getRoleId, id));
        saveRelations(id, request);
        permissionService.evictByRole(id);
    }

    @Transactional
    public void delete(Long id) {
        SysRole role = requireVisible(id);
        if (BUILTIN_ADMIN.equals(role.getCode())) {
            throw new BizException("内置管理员角色不能删除");
        }
        long users = userRoleMapper.selectCount(Wrappers.<SysUserRole>lambdaQuery().eq(SysUserRole::getRoleId, id));
        if (users > 0) {
            throw new BizException("角色已分配给 " + users + " 个用户，请先取消分配");
        }
        roleMenuMapper.delete(Wrappers.<SysRoleMenu>lambdaQuery().eq(SysRoleMenu::getRoleId, id));
        roleDeptMapper.delete(Wrappers.<SysRoleDept>lambdaQuery().eq(SysRoleDept::getRoleId, id));
        roleMapper.deleteById(id);
    }

    private void checkCodeUnique(String code, long excludeId) {
        if (roleMapper.countByCodeIncludingDeleted(code, excludeId) > 0) {
            throw new BizException(ErrorCode.CONFLICT, "角色编码已存在");
        }
    }

    private void saveRelations(Long roleId, RoleSaveRequest request) {
        Set<Long> menuIds = request.menuIds() == null ? Set.of() : new LinkedHashSet<>(request.menuIds());
        if (!menuIds.isEmpty()) {
            long exists = menuMapper.selectCount(Wrappers.<SysMenu>lambdaQuery().in(SysMenu::getId, menuIds));
            if (exists != menuIds.size()) {
                throw new BizException("所选菜单有的已被删除，请刷新后重试");
            }
            menuIds.forEach(menuId -> roleMenuMapper.insert(new SysRoleMenu(roleId, menuId)));
        }
        if (request.dataScope() == DATA_SCOPE_CUSTOM && request.deptIds() != null) {
            LoginUser current = SecurityUtils.requireUser();
            for (Long deptId : new LinkedHashSet<>(request.deptIds())) {
                if (!current.dataScope().allowsDept(deptId)) {
                    throw new BizException(ErrorCode.FORBIDDEN, "自定义数据范围只能选择有权限的部门");
                }
                roleDeptMapper.insert(new SysRoleDept(roleId, deptId));
            }
        }
    }

    private static void apply(SysRole role, RoleSaveRequest request) {
        role.setCode(request.code());
        role.setName(request.name().trim());
        role.setDataScope(request.dataScope());
        role.setSort(request.sort());
        role.setStatus(request.status());
        role.setRemark(StringUtils.hasText(request.remark()) ? request.remark().trim() : null);
    }

    private static RoleView toView(SysRole r) {
        return new RoleView(r.getId(), r.getCode(), r.getName(), r.getDataScope(), r.getSort(), r.getStatus(),
                r.getRemark(), r.getCreatedAt());
    }
}
