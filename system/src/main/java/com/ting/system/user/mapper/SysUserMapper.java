package com.ting.system.user.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.ting.system.user.entity.SysUser;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

public interface SysUserMapper extends BaseMapper<SysUser> {

    /**
     * 唯一索引不区分逻辑删除，查重也要把已删除的算上，否则插入时撞唯一键。
     */
    @Select("SELECT COUNT(*) FROM sys_user WHERE username = #{username}")
    long countByUsernameIncludingDeleted(@Param("username") String username);

    @Select("SELECT COUNT(*) FROM sys_user WHERE email = #{email} AND id <> #{excludeId}")
    long countByEmailIncludingDeleted(@Param("email") String email, @Param("excludeId") long excludeId);
}
