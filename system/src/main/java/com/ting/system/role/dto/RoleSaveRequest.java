package com.ting.system.role.dto;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;

import java.util.List;

/**
 * @param dataScope 1 全部 2 自定义部门 3 本部门 4 本部门及下级 5 仅本人
 * @param menuIds   勾选的菜单和按钮（含半选的上级）
 * @param deptIds   自定义数据范围时可见的部门
 */
public record RoleSaveRequest(
        @NotBlank(message = "请输入角色编码")
        @Size(max = 64, message = "角色编码最多 64 个字符")
        @Pattern(regexp = "^[a-z][a-z0-9_-]*$", message = "角色编码只能用小写字母、数字、下划线和短横线，且以字母开头")
        String code,
        @NotBlank(message = "请输入角色名称") @Size(max = 64, message = "角色名称最多 64 个字") String name,
        @NotNull(message = "请选择数据范围") @Min(1) @Max(5) Integer dataScope,
        @NotNull(message = "请输入排序") @Min(value = 0, message = "排序不能小于 0") Integer sort,
        @NotNull(message = "请选择状态") @Min(0) @Max(1) Integer status,
        @Size(max = 255, message = "备注最多 255 个字") String remark,
        List<Long> menuIds,
        List<Long> deptIds) {
}
