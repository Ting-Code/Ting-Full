package com.ting.system.auth.service;

import com.ting.common.core.auth.DataScope;
import com.ting.system.dept.entity.SysDept;
import com.ting.system.dept.mapper.SysDeptMapper;
import com.ting.system.role.entity.SysRole;
import com.ting.system.role.entity.SysRoleDept;
import com.ting.system.role.mapper.SysRoleDeptMapper;
import com.ting.system.user.entity.SysUser;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
class DataScopeResolverTest {

    private static final long DEPT = 2L;

    @Mock
    private SysRoleDeptMapper roleDeptMapper;
    @Mock
    private SysDeptMapper deptMapper;
    @InjectMocks
    private DataScopeResolver resolver;

    @Test
    void superAdminSeesAll() {
        SysUser user = user();
        user.setSuperAdmin(true);

        assertThat(resolver.resolve(user, List.of(role(1L, DataScopeResolver.SELF)))).isEqualTo(DataScope.ALL);
        verifyNoInteractions(roleDeptMapper, deptMapper);
    }

    @Test
    void anyAllRoleWins() {
        DataScope scope = resolver.resolve(user(), List.of(
                role(1L, DataScopeResolver.SELF), role(2L, DataScopeResolver.ALL)));

        assertThat(scope).isEqualTo(DataScope.ALL);
    }

    @Test
    void deptAndChildrenExpandsDescendants() {
        when(deptMapper.selectDescendants(DEPT)).thenReturn(List.of(dept(5L), dept(6L)));

        DataScope scope = resolver.resolve(user(), List.of(role(1L, DataScopeResolver.DEPT_AND_CHILDREN)));

        assertThat(scope.all()).isFalse();
        assertThat(scope.deptIds()).containsExactlyInAnyOrder(DEPT, 5L, 6L);
        assertThat(scope.self()).isFalse();
    }

    @Test
    void rolesAreUnioned() {
        when(roleDeptMapper.selectList(any())).thenReturn(List.of(new SysRoleDept(1L, 8L), new SysRoleDept(1L, 9L)));

        DataScope scope = resolver.resolve(user(), List.of(
                role(1L, DataScopeResolver.CUSTOM), role(2L, DataScopeResolver.DEPT), role(3L, DataScopeResolver.SELF)));

        assertThat(scope.deptIds()).containsExactlyInAnyOrder(8L, 9L, DEPT);
        assertThat(scope.self()).isTrue();
    }

    @Test
    void userWithoutDeptGetsNoDeptRows() {
        SysUser user = user();
        user.setDeptId(null);

        DataScope scope = resolver.resolve(user, List.of(role(1L, DataScopeResolver.DEPT)));

        assertThat(scope.deptIds()).isEmpty();
        assertThat(scope.self()).isFalse();
    }

    @Test
    void noRoleFallsBackToSelf() {
        assertThat(resolver.resolve(user(), List.of())).isEqualTo(DataScope.SELF);
    }

    private static SysUser user() {
        SysUser user = new SysUser();
        user.setId(10L);
        user.setDeptId(DEPT);
        user.setSuperAdmin(false);
        return user;
    }

    private static SysRole role(long id, int dataScope) {
        SysRole role = new SysRole();
        role.setId(id);
        role.setDataScope(dataScope);
        return role;
    }

    private static SysDept dept(long id) {
        SysDept dept = new SysDept();
        dept.setId(id);
        return dept;
    }
}
