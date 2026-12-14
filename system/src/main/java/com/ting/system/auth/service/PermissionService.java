package com.ting.system.auth.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.auth.AuthConstants;
import com.ting.common.redis.RedisJson;
import com.ting.common.security.LoginUser;
import com.ting.common.security.LoginUserLoader;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.MenuNode;
import com.ting.system.menu.entity.SysMenu;
import com.ting.system.menu.mapper.SysMenuMapper;
import com.ting.system.role.entity.SysRole;
import com.ting.system.role.entity.SysUserRole;
import com.ting.system.role.mapper.SysRoleMapper;
import com.ting.system.role.mapper.SysUserRoleMapper;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.Cursor;
import org.springframework.data.redis.core.ScanOptions;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.util.StringUtils;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.stream.Collectors;

/**
 * 用户的角色、权限码、菜单。权限快照缓存在 Redis，每个请求不必查库。
 */
@Service
@RequiredArgsConstructor
public class PermissionService implements LoginUserLoader {

    private static final Integer ENABLED = 1;

    private final SysUserMapper userMapper;
    private final SysRoleMapper roleMapper;
    private final SysMenuMapper menuMapper;
    private final SysUserRoleMapper userRoleMapper;
    private final DataScopeResolver dataScopeResolver;
    private final RedisJson redisJson;
    private final StringRedisTemplate redis;
    private final AuthProperties properties;

    @Override
    public Optional<LoginUser> load(Long userId, String tokenHash) {
        return snapshot(userId).map(s -> new LoginUser(s.userId(), s.username(), tokenHash, s.deptId(),
                s.superAdmin(), s.roles(), s.permissions(), s.dataScope()));
    }

    public Optional<PermissionSnapshot> snapshot(Long userId) {
        String key = AuthConstants.REDIS_PERMS + userId;
        Optional<PermissionSnapshot> cached = redisJson.get(key, PermissionSnapshot.class);
        if (cached.isPresent()) {
            return cached;
        }
        Optional<PermissionSnapshot> built = build(userId);
        built.ifPresent(s -> redisJson.set(key, s, properties.getPermissionCacheTtl()));
        return built;
    }

    /**
     * 角色、菜单、用户状态变化后调用，下一个请求按新权限计算。
     */
    public void evict(Long userId) {
        afterCommit(() -> redisJson.delete(AuthConstants.REDIS_PERMS + userId));
    }

    /**
     * 角色的菜单或状态变了：拥有这个角色的用户都要重算。
     */
    public void evictByRole(Long roleId) {
        List<String> keys = userRoleMapper.selectList(Wrappers.<SysUserRole>lambdaQuery().eq(SysUserRole::getRoleId, roleId))
                .stream().map(ur -> AuthConstants.REDIS_PERMS + ur.getUserId()).toList();
        if (!keys.isEmpty()) {
            afterCommit(() -> redis.delete(keys));
        }
    }

    /**
     * 菜单、权限码或部门树变了：影响面不好算，全部清掉。
     */
    public void evictAll() {
        afterCommit(() -> {
            ScanOptions options = ScanOptions.scanOptions().match(AuthConstants.REDIS_PERMS + "*").count(500).build();
            List<String> keys = new ArrayList<>();
            try (Cursor<String> cursor = redis.scan(options)) {
                cursor.forEachRemaining(keys::add);
            }
            if (!keys.isEmpty()) {
                redis.delete(keys);
            }
        });
    }

    /**
     * 事务提交后再清缓存：提交前清掉的话，并发请求会按旧数据把快照重新写回去。
     */
    private static void afterCommit(Runnable action) {
        if (!TransactionSynchronizationManager.isSynchronizationActive()) {
            action.run();
            return;
        }
        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override
            public void afterCommit() {
                action.run();
            }
        });
    }

    /**
     * 侧边栏菜单树：只含目录和页面，按钮只体现在权限码里。
     */
    public List<MenuNode> menuTree(PermissionSnapshot snapshot) {
        List<SysMenu> menus = snapshot.superAdmin()
                ? menuMapper.selectList(Wrappers.<SysMenu>lambdaQuery().eq(SysMenu::getStatus, ENABLED))
                : menuMapper.selectEnabledByUserId(snapshot.userId());
        List<SysMenu> navigable = menus.stream()
                .filter(m -> !SysMenu.TYPE_BUTTON.equals(m.getType()))
                .sorted(Comparator.comparing(SysMenu::getSort).thenComparing(SysMenu::getId))
                .toList();

        Map<Long, MenuNode> nodes = new LinkedHashMap<>();
        for (SysMenu m : navigable) {
            nodes.put(m.getId(), new MenuNode(m.getId(), m.getParentId(), m.getType(), m.getName(), m.getPath(),
                    m.getComponent(), m.getIcon(), ENABLED.equals(m.getVisible()), new ArrayList<>()));
        }
        List<MenuNode> roots = new ArrayList<>();
        for (MenuNode node : nodes.values()) {
            MenuNode parent = nodes.get(node.parentId());
            if (parent == null) {
                roots.add(node);
            } else {
                parent.children().add(node);
            }
        }
        return roots;
    }

    private Optional<PermissionSnapshot> build(Long userId) {
        SysUser user = userMapper.selectById(userId);
        if (user == null || !ENABLED.equals(user.getStatus())) {
            return Optional.empty();
        }
        boolean superAdmin = Boolean.TRUE.equals(user.getSuperAdmin());
        List<SysRole> enabledRoles = roleMapper.selectEnabledByUserId(userId);
        Set<String> roles = enabledRoles.stream()
                .map(SysRole::getCode)
                .collect(Collectors.toCollection(LinkedHashSet::new));
        Set<String> permissions = superAdmin
                ? Set.of("*")
                : menuMapper.selectEnabledByUserId(userId).stream()
                        .map(SysMenu::getPermCode)
                        .filter(StringUtils::hasText)
                        .collect(Collectors.toCollection(LinkedHashSet::new));
        return Optional.of(new PermissionSnapshot(user.getId(), user.getUsername(), user.getDeptId(), superAdmin,
                roles, permissions, dataScopeResolver.resolve(user, enabledRoles)));
    }
}
