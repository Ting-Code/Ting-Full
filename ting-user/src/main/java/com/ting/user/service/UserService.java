package com.ting.user.service;

import cn.hutool.core.util.IdUtil;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.user.dto.LoginRequest;
import com.ting.user.dto.LoginResponse;
import com.ting.user.dto.RegisterRequest;
import com.ting.user.dto.UserProfile;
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

    private static final String DEFAULT_SETTINGS_JSON = "{\"notify\":true,\"theme\":\"system\"}";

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
}
