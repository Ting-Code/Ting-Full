package com.ting.system.user.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.mybatis.DataScopes;
import com.ting.common.mybatis.Pages;
import com.ting.common.security.LoginUser;
import com.ting.common.security.SecurityUtils;
import com.ting.system.auth.service.PermissionService;
import com.ting.system.auth.service.TokenService;
import com.ting.system.dept.entity.SysDept;
import com.ting.system.dept.mapper.SysDeptMapper;
import com.ting.system.dept.service.DeptService;
import com.ting.system.role.entity.SysRole;
import com.ting.system.role.entity.SysUserRole;
import com.ting.system.role.mapper.SysRoleMapper;
import com.ting.system.role.mapper.SysUserRoleMapper;
import com.ting.system.role.service.RoleService;
import com.ting.system.user.dto.UserCreateRequest;
import com.ting.system.user.dto.UserDetail;
import com.ting.system.user.dto.UserPageQuery;
import com.ting.system.user.dto.UserUpdateRequest;
import com.ting.system.user.dto.UserView;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.util.Collection;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.function.Function;
import java.util.stream.Collectors;

@Service
@RequiredArgsConstructor
public class UserService {

    private static final int DISABLED = 0;

    private final SysUserMapper userMapper;
    private final SysUserRoleMapper userRoleMapper;
    private final SysRoleMapper roleMapper;
    private final SysDeptMapper deptMapper;
    private final DeptService deptService;
    private final RoleService roleService;
    private final PasswordEncoder passwordEncoder;
    private final TokenService tokenService;
    private final PermissionService permissionService;

    public PageResult<UserView> page(UserPageQuery query) {
        LoginUser current = SecurityUtils.requireUser();
        String keyword = StringUtils.hasText(query.getKeyword()) ? query.getKeyword().trim() : null;
        List<Long> deptIds = query.getDeptId() == null ? null : deptService.selfAndDescendantIds(query.getDeptId());
        var wrapper = Wrappers.<SysUser>lambdaQuery()
                .and(keyword != null, w -> w.like(SysUser::getUsername, keyword)
                        .or().like(SysUser::getNickname, keyword)
                        .or().like(SysUser::getEmail, keyword))
                .eq(query.getStatus() != null, SysUser::getStatus, query.getStatus())
                .in(deptIds != null, SysUser::getDeptId, deptIds);
        DataScopes.apply(wrapper, current.dataScope(), current.userId(), SysUser::getDeptId, SysUser::getId)
                .orderByDesc(SysUser::getCreatedAt, SysUser::getId);
        return Pages.toResult(userMapper.selectPage(Pages.of(query), wrapper), this::toViews);
    }

    public UserDetail detail(Long id) {
        SysUser user = requireVisible(id);
        return new UserDetail(user.getId(), user.getUsername(), user.getNickname(), user.getEmail(), user.getPhone(),
                user.getDeptId(), user.getStatus(), Boolean.TRUE.equals(user.getSuperAdmin()), user.getRemark(),
                List.copyOf(roleIdsOf(id)));
    }

    @Transactional
    public Long create(UserCreateRequest request) {
        String username = request.username().trim();
        if (userMapper.countByUsernameIncludingDeleted(username) > 0) {
            throw new BizException(ErrorCode.CONFLICT, "用户名已存在（含已删除的用户）");
        }
        String email = normalizeEmail(request.email());
        checkEmailUnique(email, 0L);
        checkDept(request.deptId());
        checkDeptInScope(request.deptId());
        roleService.requireEnabled(request.roleIds());
        guardAdminRole(Set.of(), request.roleIds());

        SysUser user = new SysUser();
        user.setUsername(username);
        user.setNickname(request.nickname().trim());
        user.setPasswordHash(passwordEncoder.encode(request.password()));
        user.setPasswordExpired(true);
        user.setEmail(email);
        user.setPhone(blankToNull(request.phone()));
        user.setDeptId(request.deptId());
        user.setStatus(request.status());
        user.setSuperAdmin(false);
        user.setRemark(blankToNull(request.remark()));
        userMapper.insert(user);
        replaceRoles(user.getId(), request.roleIds());
        return user.getId();
    }

    @Transactional
    public void update(Long id, UserUpdateRequest request) {
        SysUser user = requireVisible(id);
        guardSuperAdmin(user);
        LoginUser current = SecurityUtils.requireUser();
        if (request.status() == DISABLED) {
            if (Boolean.TRUE.equals(user.getSuperAdmin())) {
                throw new BizException("超级管理员不能停用");
            }
            if (id.equals(current.userId())) {
                throw new BizException("不能停用自己");
            }
        }
        String email = normalizeEmail(request.email());
        checkEmailUnique(email, id);
        checkDept(request.deptId());
        if (!Objects.equals(user.getDeptId(), request.deptId())) {
            checkDeptInScope(request.deptId());
        }
        roleService.requireEnabled(request.roleIds());
        guardAdminRole(roleIdsOf(id), request.roleIds());

        // 可空字段要能清空，用 UpdateWrapper 显式写；updateById 会跳过 null
        userMapper.update(Wrappers.<SysUser>lambdaUpdate()
                .set(SysUser::getNickname, request.nickname().trim())
                .set(SysUser::getEmail, email)
                .set(SysUser::getPhone, blankToNull(request.phone()))
                .set(SysUser::getDeptId, request.deptId())
                .set(SysUser::getStatus, request.status())
                .set(SysUser::getRemark, blankToNull(request.remark()))
                .set(SysUser::getUpdatedBy, current.userId())
                .eq(SysUser::getId, id));
        replaceRoles(id, request.roleIds());
        permissionService.evict(id);
        if (request.status() == DISABLED) {
            tokenService.revokeAll(id);
        }
    }

    @Transactional
    public void resetPassword(Long id, String password) {
        SysUser user = requireVisible(id);
        guardSuperAdmin(user);
        userMapper.update(Wrappers.<SysUser>lambdaUpdate()
                .set(SysUser::getPasswordHash, passwordEncoder.encode(password))
                .set(SysUser::getPasswordExpired, true)
                .set(SysUser::getUpdatedBy, SecurityUtils.currentUserId())
                .eq(SysUser::getId, id));
        tokenService.revokeAll(id);
    }

    @Transactional
    public void delete(Long id) {
        SysUser user = requireVisible(id);
        if (Boolean.TRUE.equals(user.getSuperAdmin())) {
            throw new BizException("超级管理员不能删除");
        }
        if (id.equals(SecurityUtils.currentUserId())) {
            throw new BizException("不能删除自己");
        }
        userRoleMapper.delete(Wrappers.<SysUserRole>lambdaQuery().eq(SysUserRole::getUserId, id));
        userMapper.deleteById(id);
        tokenService.revokeAll(id);
        permissionService.evict(id);
    }

    private SysUser require(Long id) {
        SysUser user = userMapper.selectById(id);
        if (user == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "用户不存在");
        }
        return user;
    }

    /**
     * 按编号操作也要过数据范围，否则改个编号就能越权。
     */
    private SysUser requireVisible(Long id) {
        SysUser user = require(id);
        LoginUser current = SecurityUtils.requireUser();
        if (!current.dataScope().allows(user.getDeptId(), user.getId(), current.userId())) {
            throw new BizException(ErrorCode.FORBIDDEN, "没有该用户的数据权限");
        }
        return user;
    }

    private void checkDeptInScope(Long deptId) {
        if (!SecurityUtils.requireUser().dataScope().allowsDept(deptId)) {
            throw new BizException(ErrorCode.FORBIDDEN, "只能把用户放到有数据权限的部门");
        }
    }

    /**
     * 管理员角色只能由超级管理员分配或收回，防止有改用户权限的人给自己升级。
     */
    private void guardAdminRole(Collection<Long> oldRoleIds, Collection<Long> newRoleIds) {
        if (SecurityUtils.requireUser().superAdmin()) {
            return;
        }
        SysRole admin = roleMapper.selectOne(Wrappers.<SysRole>lambdaQuery().eq(SysRole::getCode, RoleService.BUILTIN_ADMIN));
        if (admin == null) {
            return;
        }
        boolean had = oldRoleIds.contains(admin.getId());
        boolean has = newRoleIds != null && newRoleIds.contains(admin.getId());
        if (had != has) {
            throw new BizException(ErrorCode.FORBIDDEN, "只有超级管理员能分配或收回管理员角色");
        }
    }

    private Set<Long> roleIdsOf(Long userId) {
        return userRoleMapper.selectList(Wrappers.<SysUserRole>lambdaQuery().eq(SysUserRole::getUserId, userId))
                .stream().map(SysUserRole::getRoleId).collect(Collectors.toCollection(LinkedHashSet::new));
    }

    /**
     * 超级管理员只能由超级管理员自己改，防止普通管理员夺权。
     */
    private void guardSuperAdmin(SysUser target) {
        if (Boolean.TRUE.equals(target.getSuperAdmin()) && !SecurityUtils.requireUser().superAdmin()) {
            throw new BizException(ErrorCode.FORBIDDEN, "无权修改超级管理员");
        }
    }

    private void checkEmailUnique(String email, long excludeId) {
        if (email != null && userMapper.countByEmailIncludingDeleted(email, excludeId) > 0) {
            throw new BizException(ErrorCode.CONFLICT, "邮箱已被其他用户使用");
        }
    }

    private void checkDept(Long deptId) {
        if (deptId != null) {
            deptService.require(deptId);
        }
    }

    private void replaceRoles(Long userId, Collection<Long> roleIds) {
        userRoleMapper.delete(Wrappers.<SysUserRole>lambdaQuery().eq(SysUserRole::getUserId, userId));
        if (roleIds != null) {
            new LinkedHashSet<>(roleIds).forEach(roleId -> userRoleMapper.insert(new SysUserRole(userId, roleId)));
        }
    }

    /**
     * 一页用户的部门名和角色名各查一次，避免逐行查库。
     */
    private List<UserView> toViews(List<SysUser> users) {
        if (users.isEmpty()) {
            return List.of();
        }
        Set<Long> userIds = users.stream().map(SysUser::getId).collect(Collectors.toSet());
        Set<Long> deptIds = users.stream().map(SysUser::getDeptId).filter(Objects::nonNull).collect(Collectors.toSet());
        Map<Long, String> deptNames = deptIds.isEmpty() ? Map.of()
                : deptMapper.selectByIds(deptIds).stream().collect(Collectors.toMap(SysDept::getId, SysDept::getName));

        List<SysUserRole> links = userRoleMapper.selectList(Wrappers.<SysUserRole>lambdaQuery().in(SysUserRole::getUserId, userIds));
        Set<Long> roleIds = links.stream().map(SysUserRole::getRoleId).collect(Collectors.toSet());
        Map<Long, SysRole> roles = roleIds.isEmpty() ? Map.of()
                : roleMapper.selectByIds(roleIds).stream().collect(Collectors.toMap(SysRole::getId, Function.identity()));
        Map<Long, List<String>> roleNames = links.stream()
                .filter(link -> roles.containsKey(link.getRoleId()))
                .collect(Collectors.groupingBy(SysUserRole::getUserId,
                        Collectors.mapping(link -> roles.get(link.getRoleId()).getName(), Collectors.toList())));

        return users.stream().map(u -> new UserView(u.getId(), u.getUsername(), u.getNickname(), u.getEmail(),
                        u.getPhone(), u.getDeptId(), deptNames.get(u.getDeptId()), u.getStatus(),
                        Boolean.TRUE.equals(u.getSuperAdmin()), roleNames.getOrDefault(u.getId(), List.of()),
                        u.getLastLoginAt(), u.getCreatedAt()))
                .toList();
    }

    private static String normalizeEmail(String email) {
        return StringUtils.hasText(email) ? email.trim().toLowerCase() : null;
    }

    private static String blankToNull(String value) {
        return StringUtils.hasText(value) ? value.trim() : null;
    }
}
