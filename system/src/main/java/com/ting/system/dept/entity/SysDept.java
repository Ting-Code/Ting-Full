package com.ting.system.dept.entity;

import com.baomidou.mybatisplus.annotation.FieldStrategy;
import com.baomidou.mybatisplus.annotation.TableField;
import com.baomidou.mybatisplus.annotation.TableName;
import com.ting.common.mybatis.BaseEntity;
import lombok.Data;
import lombok.EqualsAndHashCode;

/**
 * 可空列标 ALWAYS：表单清空后 updateById 也要写回 NULL。局部更新请用 UpdateWrapper。
 */
@Data
@EqualsAndHashCode(callSuper = true)
@TableName("sys_dept")
public class SysDept extends BaseEntity {

    private Long parentId;
    /** 祖先部门编号，逗号分隔 */
    private String ancestors;
    private String name;
    private Integer sort;
    @TableField(updateStrategy = FieldStrategy.ALWAYS)
    private String leader;
    @TableField(updateStrategy = FieldStrategy.ALWAYS)
    private String phone;
    private Integer status;
}
