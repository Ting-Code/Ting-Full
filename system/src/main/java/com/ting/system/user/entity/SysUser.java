package com.ting.system.user.entity;

import com.baomidou.mybatisplus.annotation.TableName;
import com.ting.common.mybatis.BaseEntity;
import lombok.Data;
import lombok.EqualsAndHashCode;

import java.time.LocalDateTime;

@Data
@EqualsAndHashCode(callSuper = true)
@TableName("sys_user")
public class SysUser extends BaseEntity {

    private Long deptId;
    private String username;
    private String nickname;
    private String email;
    private String phone;
    private String passwordHash;
    /** 1 需强制改密 */
    private Boolean passwordExpired;
    private String avatar;
    /** 1 正常 0 停用 */
    private Integer status;
    private Boolean superAdmin;
    private String lastLoginIp;
    private LocalDateTime lastLoginAt;
    private String remark;
}
