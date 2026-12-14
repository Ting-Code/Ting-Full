package com.ting.system.monitor.controller;

import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.R;
import com.ting.system.monitor.dto.OperLogPageQuery;
import com.ting.system.monitor.dto.OperLogView;
import com.ting.system.monitor.service.OperLogService;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 操作日志只读：审计记录不提供修改和删除接口，过期数据由定时任务清理。
 */
@RestController
@RequestMapping("/oper-logs")
@RequiredArgsConstructor
public class OperLogController {

    private final OperLogService operLogService;

    @GetMapping("/page")
    @PreAuthorize("@perm.has('monitor:oper-log:list')")
    public R<PageResult<OperLogView>> page(@Valid OperLogPageQuery query) {
        return R.ok(operLogService.page(query));
    }

    @GetMapping("/{id}")
    @PreAuthorize("@perm.has('monitor:oper-log:list')")
    public R<OperLogView> detail(@PathVariable Long id) {
        return R.ok(operLogService.detail(id));
    }
}
