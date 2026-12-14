package com.ting.system.auth.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.system.auth.dto.BindEmailRequest;
import com.ting.system.auth.dto.ChangePasswordRequest;
import com.ting.system.auth.dto.ProfileResponse;
import com.ting.system.auth.dto.ProfileUpdateRequest;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

@Service
@RequiredArgsConstructor
public class AccountService {

    private final SysUserMapper userMapper;
    private final PasswordEncoder passwordEncoder;
    private final TokenService tokenService;
    private final EmailCodeService emailCodeService;
    private final PermissionService permissionService;

    public ProfileResponse profile(LoginUser loginUser) {
        return toProfile(requireSelf(loginUser.userId()));
    }

    @Transactional
    public void updateProfile(LoginUser loginUser, ProfileUpdateRequest request) {
        SysUser user = requireSelf(loginUser.userId());
        userMapper.update(Wrappers.<SysUser>lambdaUpdate()
                .set(SysUser::getNickname, request.nickname().trim())
                .set(SysUser::getPhone, blankToNull(request.phone()))
                .set(SysUser::getUpdatedBy, loginUser.userId())
                .eq(SysUser::getId, user.getId()));
        permissionService.evict(user.getId());
    }

    @Transactional
    public void changePassword(LoginUser loginUser, ChangePasswordRequest request) {
        SysUser user = requireSelf(loginUser.userId());
        if (!passwordEncoder.matches(request.oldPassword(), user.getPasswordHash())) {
            throw new BizException("当前密码错误");
        }
        if (passwordEncoder.matches(request.newPassword(), user.getPasswordHash())) {
            throw new BizException("新密码不能与当前密码相同");
        }
        userMapper.update(Wrappers.<SysUser>lambdaUpdate()
                .set(SysUser::getPasswordHash, passwordEncoder.encode(request.newPassword()))
                .set(SysUser::getPasswordExpired, false)
                .set(SysUser::getUpdatedBy, loginUser.userId())
                .eq(SysUser::getId, user.getId()));
        tokenService.revokeOthers(user.getId(), loginUser.tokenHash());
    }

    @Transactional
    public void bindEmail(LoginUser loginUser, BindEmailRequest request) {
        String email = EmailCodeService.normalize(request.email());
        emailCodeService.verifyBind(email, request.code());
        SysUser user = requireSelf(loginUser.userId());
        if (email.equals(user.getEmail())) {
            return;
        }
        if (userMapper.countByEmailIncludingDeleted(email, user.getId()) > 0) {
            throw new BizException(ErrorCode.CONFLICT, "邮箱已被其他用户使用");
        }
        userMapper.update(Wrappers.<SysUser>lambdaUpdate()
                .set(SysUser::getEmail, email)
                .set(SysUser::getUpdatedBy, loginUser.userId())
                .eq(SysUser::getId, user.getId()));
        permissionService.evict(user.getId());
    }

    private SysUser requireSelf(Long userId) {
        SysUser user = userMapper.selectById(userId);
        if (user == null) {
            throw new BizException(ErrorCode.UNAUTHORIZED);
        }
        return user;
    }

    private static ProfileResponse toProfile(SysUser user) {
        return new ProfileResponse(
                user.getId(),
                user.getUsername(),
                user.getNickname(),
                user.getEmail(),
                user.getPhone(),
                user.getAvatar(),
                user.getDeptId(),
                Boolean.TRUE.equals(user.getPasswordExpired()));
    }

    private static String blankToNull(String value) {
        return StringUtils.hasText(value) ? value.trim() : null;
    }
}
