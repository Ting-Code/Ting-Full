package com.ting.system.role.entity;

import com.baomidou.mybatisplus.annotation.FieldStrategy;
import com.baomidou.mybatisplus.annotation.TableField;
import com.baomidou.mybatisplus.annotation.TableName;
import com.ting.common.mybatis.BaseEntity;
import lombok.Data;
import lombok.EqualsAndHashCode;

@Data
@EqualsAndHashCode(callSuper = true)
@TableName("sys_role")
public class SysRole extends BaseEntity {

    private String code;
    private String name;
    /** 1 全部 2 自定义部门 3 本部门 4 本部门及下级 5 仅本人 */
    private Integer dataScope;
    private Integer sort;
    private Integer status;
    /** 角色只做整行更新，清空备注也要写回 NULL */
    @TableField(updateStrategy = FieldStrategy.ALWAYS)
    private String remark;
}
