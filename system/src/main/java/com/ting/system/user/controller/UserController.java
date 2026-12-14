package com.ting.system.user.controller;

import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.R;
import com.ting.system.monitor.oplog.OperLog;
import com.ting.system.user.dto.ResetPasswordRequest;
import com.ting.system.user.dto.UserCreateRequest;
import com.ting.system.user.dto.UserDetail;
import com.ting.system.user.dto.UserPageQuery;
import com.ting.system.user.dto.UserUpdateRequest;
import com.ting.system.user.dto.UserView;
import com.ting.system.user.service.UserService;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/users")
@RequiredArgsConstructor
public class UserController {

    private final UserService userService;

    @GetMapping("/page")
    @PreAuthorize("@perm.has('system:user:list')")
    public R<PageResult<UserView>> page(@Valid UserPageQuery query) {
        return R.ok(userService.page(query));
    }

    @GetMapping("/{id}")
    @PreAuthorize("@perm.has('system:user:query')")
    public R<UserDetail> detail(@PathVariable Long id) {
        return R.ok(userService.detail(id));
    }

    @PostMapping
    @PreAuthorize("@perm.has('system:user:create')")
    @OperLog(module = "用户管理", action = "新增用户")
    public R<Long> create(@Valid @RequestBody UserCreateRequest request) {
        return R.ok(userService.create(request));
    }

    @PutMapping("/{id}")
    @PreAuthorize("@perm.has('system:user:update')")
    @OperLog(module = "用户管理", action = "修改用户")
    public R<Void> update(@PathVariable Long id, @Valid @RequestBody UserUpdateRequest request) {
        userService.update(id, request);
        return R.ok();
    }

    @PutMapping("/{id}/password")
    @PreAuthorize("@perm.has('system:user:reset-password')")
    @OperLog(module = "用户管理", action = "重置密码")
    public R<Void> resetPassword(@PathVariable Long id, @Valid @RequestBody ResetPasswordRequest request) {
        userService.resetPassword(id, request.password());
        return R.ok();
    }

    @DeleteMapping("/{id}")
    @PreAuthorize("@perm.has('system:user:delete')")
    @OperLog(module = "用户管理", action = "删除用户")
    public R<Void> delete(@PathVariable Long id) {
        userService.delete(id);
        return R.ok();
    }
}
