package com.ting.system.monitor.controller;

import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.R;
import com.ting.system.monitor.dto.LoginLogPageQuery;
import com.ting.system.monitor.dto.LoginLogView;
import com.ting.system.monitor.service.LoginLogService;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 登录日志只读：审计记录不提供修改和删除接口，过期数据由定时任务清理。
 */
@RestController
@RequestMapping("/login-logs")
@RequiredArgsConstructor
public class LoginLogController {

    private final LoginLogService loginLogService;

    @GetMapping("/page")
    @PreAuthorize("@perm.has('monitor:login-log:list')")
    public R<PageResult<LoginLogView>> page(@Valid LoginLogPageQuery query) {
        return R.ok(loginLogService.page(query));
    }
}
