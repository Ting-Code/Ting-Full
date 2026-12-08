package com.ting.user.controller;

import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.common.result.R;
import com.ting.user.dto.HomeResponse;
import com.ting.user.service.HomeService;
import com.ting.user.service.UserService;
import lombok.RequiredArgsConstructor;
import org.springframework.util.StringUtils;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 工作台首页聚合（对照 BFF 合并订单当日统计 + settings）。
 */
@RestController
@RequestMapping("/user")
@RequiredArgsConstructor
public class HomeController {

    private final HomeService homeService;
    private final UserService userService;

    @GetMapping("/home")
    public R<HomeResponse> home(
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId,
            @RequestHeader(value = AuthConstants.TOKEN_HEADER, required = false) String token) {
        return R.ok(homeService.home(resolveUserId(userId, token)));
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
