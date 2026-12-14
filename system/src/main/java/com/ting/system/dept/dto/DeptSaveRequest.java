package com.ting.system.dept.dto;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;

/**
 * @param parentId 0 表示顶级
 */
public record DeptSaveRequest(
        @NotNull(message = "请选择上级部门") Long parentId,
        @NotBlank(message = "请输入部门名称") @Size(max = 64, message = "部门名称最多 64 个字") String name,
        @NotNull(message = "请输入排序") @Min(value = 0, message = "排序不能小于 0") Integer sort,
        @Size(max = 64, message = "负责人最多 64 个字") String leader,
        @Size(max = 32, message = "电话最多 32 位") String phone,
        @NotNull(message = "请选择状态") @Min(0) @Max(1) Integer status) {
}
