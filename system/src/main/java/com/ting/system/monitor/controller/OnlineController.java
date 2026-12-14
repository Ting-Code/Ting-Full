package com.ting.system.monitor.controller;

import com.ting.common.core.result.R;
import com.ting.common.security.SecurityUtils;
import com.ting.system.monitor.oplog.OperLog;
import com.ting.system.monitor.dto.OnlineSessionView;
import com.ting.system.monitor.service.OnlineService;
import lombok.RequiredArgsConstructor;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/online")
@RequiredArgsConstructor
public class OnlineController {

    private final OnlineService onlineService;

    @GetMapping
    @PreAuthorize("@perm.has('monitor:online:list')")
    public R<List<OnlineSessionView>> list(@RequestParam(required = false) String username,
                                           @RequestParam(required = false) String ip) {
        return R.ok(onlineService.list(username, ip, SecurityUtils.requireUser()));
    }

    @DeleteMapping("/{id}")
    @PreAuthorize("@perm.has('monitor:online:kick')")
    @OperLog(module = "在线用户", action = "强制下线")
    public R<Void> kick(@PathVariable String id) {
        onlineService.kick(id, SecurityUtils.requireUser());
        return R.ok();
    }
}
