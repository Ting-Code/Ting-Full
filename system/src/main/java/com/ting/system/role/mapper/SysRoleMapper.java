package com.ting.system.role.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.ting.system.role.entity.SysRole;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

import java.util.List;

public interface SysRoleMapper extends BaseMapper<SysRole> {

    @Select("""
            SELECT r.* FROM sys_role r
            JOIN sys_user_role ur ON ur.role_id = r.id
            WHERE ur.user_id = #{userId} AND r.status = 1 AND r.deleted = 0
            """)
    List<SysRole> selectEnabledByUserId(Long userId);

    @Select("SELECT COUNT(*) FROM sys_role WHERE code = #{code} AND id <> #{excludeId}")
    long countByCodeIncludingDeleted(@Param("code") String code, @Param("excludeId") long excludeId);
}
