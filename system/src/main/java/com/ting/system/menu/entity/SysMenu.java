package com.ting.system.menu.entity;

import com.baomidou.mybatisplus.annotation.FieldStrategy;
import com.baomidou.mybatisplus.annotation.TableField;
import com.baomidou.mybatisplus.annotation.TableName;
import com.ting.common.mybatis.BaseEntity;
import lombok.Data;
import lombok.EqualsAndHashCode;

/**
 * 可空列标 ALWAYS：表单清空后 updateById 也要写回 NULL。只做整行更新，不要拿它做局部更新。
 */
@Data
@EqualsAndHashCode(callSuper = true)
@TableName("sys_menu")
public class SysMenu extends BaseEntity {

    public static final String TYPE_DIRECTORY = "D";
    public static final String TYPE_MENU = "M";
    public static final String TYPE_BUTTON = "B";

    private Long parentId;
    /** D 目录 M 菜单页面 B 按钮 */
    private String type;
    private String name;
    @TableField(updateStrategy = FieldStrategy.ALWAYS)
    private String path;
    @TableField(updateStrategy = FieldStrategy.ALWAYS)
    private String component;
    @TableField(updateStrategy = FieldStrategy.ALWAYS)
    private String icon;
    @TableField(updateStrategy = FieldStrategy.ALWAYS)
    private String permCode;
    private Integer sort;
    private Integer visible;
    private Integer status;
}
