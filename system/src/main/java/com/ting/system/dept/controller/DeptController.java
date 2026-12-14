package com.ting.system.dept.controller;

import com.ting.common.core.result.R;
import com.ting.system.monitor.oplog.OperLog;
import com.ting.system.dept.dto.DeptNode;
import com.ting.system.dept.dto.DeptSaveRequest;
import com.ting.system.dept.service.DeptService;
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
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/depts")
@RequiredArgsConstructor
public class DeptController {

    private final DeptService deptService;

    /** 用户管理页的部门筛选、用户表单也要用这棵树 */
    @GetMapping("/tree")
    @PreAuthorize("@perm.any('system:dept:list', 'system:user:list', 'system:role:query')")
    public R<List<DeptNode>> tree(@RequestParam(required = false) String name,
                                  @RequestParam(required = false) Integer status,
                                  @RequestParam(required = false, defaultValue = "false") boolean scoped) {
        return R.ok(deptService.tree(name, status, scoped));
    }

    @PostMapping
    @PreAuthorize("@perm.has('system:dept:create')")
    @OperLog(module = "部门管理", action = "新增部门")
    public R<Long> create(@Valid @RequestBody DeptSaveRequest request) {
        return R.ok(deptService.create(request));
    }

    @PutMapping("/{id}")
    @PreAuthorize("@perm.has('system:dept:update')")
    @OperLog(module = "部门管理", action = "修改部门")
    public R<Void> update(@PathVariable Long id, @Valid @RequestBody DeptSaveRequest request) {
        deptService.update(id, request);
        return R.ok();
    }

    @DeleteMapping("/{id}")
    @PreAuthorize("@perm.has('system:dept:delete')")
    @OperLog(module = "部门管理", action = "删除部门")
    public R<Void> delete(@PathVariable Long id) {
        deptService.delete(id);
        return R.ok();
    }
}
