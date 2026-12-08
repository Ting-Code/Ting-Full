package com.ting.user.controller;

import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.common.result.R;
import com.ting.user.dto.EnrollFaceRequest;
import com.ting.user.dto.ReviewAuthRequest;
import com.ting.user.dto.SubmitAuthRequest;
import com.ting.user.entity.UserAuth;
import com.ting.user.service.AuthService;
import com.ting.user.service.UserService;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.util.StringUtils;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 实名认证 / 人脸建档：userId 优先网关 X-User-Id（对照 BFF 从 Token 解析 driverId）。
 */
@RestController
@RequestMapping("/user/auth")
@RequiredArgsConstructor
public class AuthController {

    private final AuthService authService;
    private final UserService userService;

    @PostMapping("/submit")
    public R<UserAuth> submit(
            @Valid @RequestBody SubmitAuthRequest request,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId,
            @RequestHeader(value = AuthConstants.TOKEN_HEADER, required = false) String token) {
        return R.ok(authService.submit(resolveUserId(userId, token), request));
    }

    /** 对照 createDriverFaceModel：提交面部 Base64 建档 */
    @PostMapping("/face")
    public R<UserAuth> enrollFace(
            @Valid @RequestBody EnrollFaceRequest request,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId,
            @RequestHeader(value = AuthConstants.TOKEN_HEADER, required = false) String token) {
        return R.ok(authService.enrollFace(resolveUserId(userId, token), request));
    }

    @GetMapping("/me")
    public R<UserAuth> me(
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId,
            @RequestHeader(value = AuthConstants.TOKEN_HEADER, required = false) String token) {
        return R.ok(authService.current(resolveUserId(userId, token)));
    }


    /** 管理端：查看指定用户实名详情（需 ADMIN） */
    @GetMapping("/{userId}")
    public R<UserAuth> detail(
            @PathVariable Long userId,
            @RequestHeader(value = AuthConstants.ROLES_HEADER, required = false) String roles) {
        requireAdmin(roles);
        return R.ok(authService.getByUserId(userId));
    }

    /** 管理端：审批/驳回/撤销（需 ADMIN） */
    @PostMapping("/review")
    public R<UserAuth> review(
            @Valid @RequestBody ReviewAuthRequest request,
            @RequestHeader(value = AuthConstants.ROLES_HEADER, required = false) String roles) {
        requireAdmin(roles);
        return R.ok(authService.review(request));
    }

    private void requireAdmin(String rolesCsv) {
        if (!StringUtils.hasText(rolesCsv)) {
            throw new BizException(403, "需要管理员权限");
        }
        for (String r : rolesCsv.split(",")) {
            if (AuthConstants.ROLE_ADMIN.equalsIgnoreCase(r.trim())) {
                return;
            }
        }
        throw new BizException(403, "需要管理员权限");
    }

    private Long resolveUserId(Long userId, String token) {
        if (userId != null) {
            return userId;
        }
        if (!StringUtils.hasText(token)) {
            throw new BizException(401, "未登录");
        }
        return userService.resolveUserIdByToken(token);
    }
}
