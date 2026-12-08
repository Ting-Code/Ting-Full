package com.ting.user.service;

import cn.hutool.core.util.IdUtil;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.user.dto.LoginRequest;
import com.ting.user.dto.LoginResponse;
import com.ting.user.dto.RegisterRequest;
import com.ting.user.dto.UserProfile;
import java.util.stream.Collectors;
import java.util.ArrayList;
import com.ting.user.dto.UserPageQuery;
import com.ting.user.dto.UserPageItem;
import com.ting.user.dto.PageResult;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.ting.user.dto.UserSummary;
import com.ting.user.entity.SysRole;
import com.ting.user.entity.SysUser;
import com.ting.user.entity.UserSetting;
import com.ting.user.entity.UserWallet;
import com.ting.user.entity.UserAuth;
import com.ting.user.mapper.SysRoleMapper;
import com.ting.user.mapper.UserAuthMapper;
import com.ting.user.mapper.SysUserMapper;
import com.ting.user.mapper.SysUserRoleMapper;
import com.ting.user.mapper.UserSettingMapper;
import com.ting.user.mapper.UserWalletMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import java.math.BigDecimal;
import java.time.Duration;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.TimeUnit;

@Service
@RequiredArgsConstructor
public class UserService {

    private static final String DEFAULT_SETTINGS_JSON = "{\"notify\":true,\"theme\":\"system\",\"autoAccept\":false,\"orientation\":false,\"listenOrder\":true,\"minMileage\":0,\"range\":5}";

    private final SysUserMapper sysUserMapper;
    private final SysRoleMapper sysRoleMapper;
    private final SysUserRoleMapper sysUserRoleMapper;
    private final UserAuthMapper userAuthMapper;
    private final UserSettingMapper userSettingMapper;
    private final UserWalletMapper userWalletMapper;
    private final PasswordEncoder passwordEncoder;
    private final StringRedisTemplate stringRedisTemplate;
    private final ObjectMapper objectMapper;

    public LoginResponse login(LoginRequest request) {
        SysUser user = sysUserMapper.selectOne(new LambdaQueryWrapper<SysUser>()
                .eq(SysUser::getUsername, request.getUsername()));
        if (user == null) {
            throw new BizException("用户名或密码错误");
        }
        if (user.getStatus() != null && user.getStatus() == 0) {
            throw new BizException("账号已禁用");
        }
        if (!passwordEncoder.matches(request.getPassword(), user.getPassword())) {
            throw new BizException("用户名或密码错误");
        }
        return issueToken(user);
    }

    /**
     * 注册：username 唯一（对照 OpenId 防重）+ 用户 / 角色 / 设置 / 钱包同库本地事务。
     */
    @Transactional(rollbackFor = Exception.class)
    public LoginResponse register(RegisterRequest request) {
        String username = request.getUsername().trim();
        Long exists = sysUserMapper.selectCount(new LambdaQueryWrapper<SysUser>()
                .eq(SysUser::getUsername, username));
        if (exists != null && exists > 0) {
            throw new BizException("用户名已存在");
        }

        SysUser user = new SysUser();
        user.setUsername(username);
        user.setPassword(passwordEncoder.encode(request.getPassword()));
        user.setNickname(StringUtils.hasText(request.getNickname())
                ? request.getNickname().trim()
                : username);
        user.setStatus(1);
        sysUserMapper.insert(user);

        SysRole userRole = sysRoleMapper.selectOne(new LambdaQueryWrapper<SysRole>()
                .eq(SysRole::getCode, AuthConstants.ROLE_USER));
        if (userRole == null) {
            throw new BizException("系统角色未初始化");
        }
        sysUserRoleMapper.insert(user.getId(), userRole.getId());

        UserSetting setting = new UserSetting();
        setting.setUserId(user.getId());
        setting.setSettings(DEFAULT_SETTINGS_JSON);
        userSettingMapper.insert(setting);

        UserWallet wallet = new UserWallet();
        wallet.setUserId(user.getId());
        wallet.setBalance(BigDecimal.ZERO);
        userWalletMapper.insert(wallet);

        return issueToken(user);
    }

    private LoginResponse issueToken(SysUser user) {
        List<String> roles = listRoles(user.getId());
        String token = IdUtil.fastSimpleUUID();
        Duration ttl = Duration.ofHours(24);
        stringRedisTemplate.opsForValue().set(
                AuthConstants.TOKEN_REDIS_PREFIX + token,
                String.valueOf(user.getId()),
                ttl);
        stringRedisTemplate.opsForValue().set(
                AuthConstants.ROLE_REDIS_PREFIX + token,
                String.join(",", roles),
                ttl);

        UserAuth auth = userAuthMapper.selectOne(new LambdaQueryWrapper<UserAuth>()
                .eq(UserAuth::getUserId, user.getId()));
        Integer authStatus = auth == null ? null : auth.getStatus();
        boolean faceEnrolled = auth != null && auth.getFaceEnrolled() != null && auth.getFaceEnrolled() == 1;
        return new LoginResponse(
                token,
                user.getId(),
                user.getUsername(),
                user.getNickname(),
                roles,
                authStatus,
                faceEnrolled);
    }

    /** 昵称模糊查询，返回 List（≈ JS 的 User[]） */
    public List<SysUser> searchByNickname(String nickname) {
        if (!StringUtils.hasText(nickname)) {
            return Collections.emptyList();
        }
        return sysUserMapper.selectList(new LambdaQueryWrapper<SysUser>()
                .like(SysUser::getNickname, nickname.trim()));
    }

    public SysUser getById(Long id) {
        SysUser user = sysUserMapper.selectById(id);
        if (user == null) {
            throw new BizException("用户不存在");
        }
        return user;
    }

    public UserProfile profile(Long userId) {
        SysUser user = getById(userId);
        UserProfile profile = new UserProfile();
        profile.setId(user.getId());
        profile.setUsername(user.getUsername());
        profile.setNickname(user.getNickname());
        profile.setStatus(user.getStatus());
        profile.setRoles(listRoles(userId));

        UserAuth auth = userAuthMapper.selectOne(new LambdaQueryWrapper<UserAuth>()
                .eq(UserAuth::getUserId, userId));
        if (auth != null) {
            profile.setAuthStatus(auth.getStatus());
            profile.setFaceEnrolled(auth.getFaceEnrolled() != null && auth.getFaceEnrolled() == 1);
        } else {
            profile.setFaceEnrolled(false);
        }

        UserWallet wallet = userWalletMapper.selectOne(new LambdaQueryWrapper<UserWallet>()
                .eq(UserWallet::getUserId, userId));
        profile.setBalance(wallet == null || wallet.getBalance() == null ? BigDecimal.ZERO : wallet.getBalance());
        profile.setSummary(loadSummary(userId));
        return profile;
    }

    private UserSummary loadSummary(Long userId) {
        UserSetting setting = userSettingMapper.selectOne(new LambdaQueryWrapper<UserSetting>()
                .eq(UserSetting::getUserId, userId));
        if (setting == null || !StringUtils.hasText(setting.getSettings())) {
            return new UserSummary();
        }
        try {
            var node = objectMapper.readTree(setting.getSettings());
            if (node.has("summary") && node.get("summary").isObject()) {
                return objectMapper.treeToValue(node.get("summary"), UserSummary.class);
            }
            // 兼容：settings 根上直接带统计字段
            if (node.has("totalOrder") || node.has("level")) {
                return objectMapper.treeToValue(node, UserSummary.class);
            }
        } catch (Exception ignored) {
            // 解析失败用默认汇总
        }
        return new UserSummary();
    }

    public List<String> listRoles(Long userId) {
        List<String> roles = sysRoleMapper.listCodesByUserId(userId);
        return roles == null ? Collections.emptyList() : roles;
    }

    public Long resolveUserIdByToken(String token) {
        String userId = stringRedisTemplate.opsForValue().get(AuthConstants.TOKEN_REDIS_PREFIX + token);
        if (userId == null) {
            throw new BizException(401, "登录已失效");
        }
        stringRedisTemplate.expire(AuthConstants.TOKEN_REDIS_PREFIX + token, 24, TimeUnit.HOURS);
        stringRedisTemplate.expire(AuthConstants.ROLE_REDIS_PREFIX + token, 24, TimeUnit.HOURS);
        return Long.valueOf(userId);
    }

    /**
     * 管理端分页：动态条件；page 从 1 起（对照课内 page→start=(page-1)*size）。
     * 【关键】总数为 0 不必再查列表；未实名字段用空串而不是 null。
     */
    public PageResult<UserPageItem> pageUsers(UserPageQuery query) {
        long pageNo = query.getPage() <= 0 ? 1 : query.getPage();
        long size = query.getSize() <= 0 ? 10 : query.getSize();

        if (query.getAuthStatus() != null) {
            return pageUsersByAuth(query, pageNo, size);
        }

        LambdaQueryWrapper<SysUser> qw = buildUserWrapper(query);
        Page<SysUser> page = sysUserMapper.selectPage(new Page<>(pageNo, size), qw);
        List<SysUser> users = page.getRecords() == null ? List.of() : page.getRecords();
        if (users.isEmpty()) {
            return new PageResult<>(List.of(), 0, pageNo, size);
        }
        return new PageResult<>(toPageItems(users), page.getTotal(), pageNo, size);
    }

    private PageResult<UserPageItem> pageUsersByAuth(UserPageQuery query, long pageNo, long size) {
        LambdaQueryWrapper<UserAuth> aw = new LambdaQueryWrapper<UserAuth>()
                .eq(UserAuth::getStatus, query.getAuthStatus())
                .orderByDesc(UserAuth::getId);
        Page<UserAuth> authPage = userAuthMapper.selectPage(new Page<>(pageNo, size), aw);
        List<UserAuth> auths = authPage.getRecords() == null ? List.of() : authPage.getRecords();
        if (auths.isEmpty()) {
            return new PageResult<>(List.of(), 0, pageNo, size);
        }
        List<Long> userIds = auths.stream().map(UserAuth::getUserId).collect(Collectors.toList());
        List<SysUser> users = sysUserMapper.selectList(new LambdaQueryWrapper<SysUser>()
                .in(SysUser::getId, userIds));
        var userById = users.stream().collect(Collectors.toMap(SysUser::getId, u -> u, (a, b) -> a));

        List<UserPageItem> items = new ArrayList<>();
        for (UserAuth auth : auths) {
            SysUser u = userById.get(auth.getUserId());
            if (u == null) {
                continue;
            }
            if (StringUtils.hasText(query.getUsername())
                    && (u.getUsername() == null || !u.getUsername().contains(query.getUsername().trim()))) {
                continue;
            }
            if (StringUtils.hasText(query.getNickname())
                    && (u.getNickname() == null || !u.getNickname().contains(query.getNickname().trim()))) {
                continue;
            }
            if (query.getStatus() != null && !query.getStatus().equals(u.getStatus())) {
                continue;
            }
            items.add(toPageItem(u, auth));
        }
        return new PageResult<>(items, authPage.getTotal(), pageNo, size);
    }

    private LambdaQueryWrapper<SysUser> buildUserWrapper(UserPageQuery query) {
        LambdaQueryWrapper<SysUser> qw = new LambdaQueryWrapper<>();
        if (StringUtils.hasText(query.getUsername())) {
            qw.like(SysUser::getUsername, query.getUsername().trim());
        }
        if (StringUtils.hasText(query.getNickname())) {
            qw.like(SysUser::getNickname, query.getNickname().trim());
        }
        if (query.getStatus() != null) {
            qw.eq(SysUser::getStatus, query.getStatus());
        }
        qw.orderByDesc(SysUser::getId);
        return qw;
    }

    private List<UserPageItem> toPageItems(List<SysUser> users) {
        List<Long> ids = users.stream().map(SysUser::getId).collect(Collectors.toList());
        List<UserAuth> auths = userAuthMapper.selectList(new LambdaQueryWrapper<UserAuth>()
                .in(UserAuth::getUserId, ids));
        var authByUser = auths.stream().collect(Collectors.toMap(UserAuth::getUserId, a -> a, (a, b) -> a));
        List<UserPageItem> items = new ArrayList<>();
        for (SysUser u : users) {
            items.add(toPageItem(u, authByUser.get(u.getId())));
        }
        return items;
    }

    private static UserPageItem toPageItem(SysUser u, UserAuth auth) {
        UserPageItem item = new UserPageItem();
        item.setId(u.getId());
        item.setUsername(u.getUsername());
        item.setNickname(u.getNickname() == null ? "" : u.getNickname());
        item.setStatus(u.getStatus());
        item.setCreatedAt(u.getCreatedAt());
        if (auth != null) {
            item.setAuthStatus(auth.getStatus());
            item.setFaceEnrolled(auth.getFaceEnrolled() != null && auth.getFaceEnrolled() == 1);
            item.setRealName(auth.getRealName() == null ? "" : auth.getRealName());
            item.setTel(auth.getTel() == null ? "" : auth.getTel());
        } else {
            item.setFaceEnrolled(false);
            item.setRealName("");
            item.setTel("");
        }
        return item;
    }

}
