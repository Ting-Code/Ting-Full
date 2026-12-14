package com.ting.system.auth.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.auth.DataScope;
import com.ting.system.dept.entity.SysDept;
import com.ting.system.dept.mapper.SysDeptMapper;
import com.ting.system.role.entity.SysRole;
import com.ting.system.role.entity.SysRoleDept;
import com.ting.system.role.mapper.SysRoleDeptMapper;
import com.ting.system.user.entity.SysUser;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Component;

import java.util.HashSet;
import java.util.List;
import java.util.Set;

/**
 * 把用户的多个角色合成一个数据范围：任一角色是「全部」就是全部，否则部门取并集。
 * 结果随权限快照缓存，部门树或角色变了要清快照。
 */
@Component
@RequiredArgsConstructor
public class DataScopeResolver {

    public static final int ALL = 1;
    public static final int CUSTOM = 2;
    public static final int DEPT = 3;
    public static final int DEPT_AND_CHILDREN = 4;
    public static final int SELF = 5;

    private final SysRoleDeptMapper roleDeptMapper;
    private final SysDeptMapper deptMapper;

    public DataScope resolve(SysUser user, List<SysRole> roles) {
        if (Boolean.TRUE.equals(user.getSuperAdmin()) || roles.stream().anyMatch(r -> r.getDataScope() == ALL)) {
            return DataScope.ALL;
        }
        Set<Long> deptIds = new HashSet<>();
        // 没有角色也至少能看自己，否则连个人信息都查不到
        boolean self = roles.isEmpty();
        Long deptId = user.getDeptId();

        List<Long> customRoleIds = roles.stream().filter(r -> r.getDataScope() == CUSTOM).map(SysRole::getId).toList();
        if (!customRoleIds.isEmpty()) {
            roleDeptMapper.selectList(Wrappers.<SysRoleDept>lambdaQuery().in(SysRoleDept::getRoleId, customRoleIds))
                    .forEach(rd -> deptIds.add(rd.getDeptId()));
        }
        for (SysRole role : roles) {
            switch (role.getDataScope()) {
                case DEPT -> addIfPresent(deptIds, deptId);
                case DEPT_AND_CHILDREN -> {
                    if (deptId != null) {
                        deptIds.add(deptId);
                        deptMapper.selectDescendants(deptId).stream().map(SysDept::getId).forEach(deptIds::add);
                    }
                }
                case SELF -> self = true;
                default -> {
                }
            }
        }
        return new DataScope(false, deptIds, self);
    }

    private static void addIfPresent(Set<Long> ids, Long id) {
        if (id != null) {
            ids.add(id);
        }
    }
}
