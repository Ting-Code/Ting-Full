package com.ting.system.menu.dto;

import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Pattern;
import jakarta.validation.constraints.Size;

/**
 * @param type D 目录 M 菜单页面 B 按钮
 */
public record MenuSaveRequest(
        @NotNull(message = "请选择上级菜单") Long parentId,
        @NotBlank(message = "请选择类型") @Pattern(regexp = "[DMB]", message = "类型只能是 D、M、B") String type,
        @NotBlank(message = "请输入名称") @Size(max = 64, message = "名称最多 64 个字") String name,
        @Size(max = 200, message = "路由最多 200 个字符") String path,
        @Size(max = 200, message = "组件最多 200 个字符") String component,
        @Size(max = 64, message = "图标名最多 64 个字符") String icon,
        @Size(max = 128, message = "权限码最多 128 个字符")
        @Pattern(regexp = "^$|^[a-z][a-z0-9-]*(:[a-z][a-z0-9-]*)+$", message = "权限码格式如 system:user:create")
        String permCode,
        @NotNull(message = "请输入排序") @Min(value = 0, message = "排序不能小于 0") Integer sort,
        @NotNull @Min(0) @Max(1) Integer visible,
        @NotNull @Min(0) @Max(1) Integer status) {
}
