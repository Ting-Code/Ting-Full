package com.ting.system.menu.mapper;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import com.ting.system.menu.entity.SysMenu;
import org.apache.ibatis.annotations.Select;

import java.util.List;

public interface SysMenuMapper extends BaseMapper<SysMenu> {

    /**
     * 用户通过启用中的角色拿到的启用菜单（含按钮）。
     */
    @Select("""
            SELECT DISTINCT m.* FROM sys_menu m
            JOIN sys_role_menu rm ON rm.menu_id = m.id
            JOIN sys_user_role ur ON ur.role_id = rm.role_id
            JOIN sys_role r ON r.id = ur.role_id
            WHERE ur.user_id = #{userId}
              AND r.status = 1 AND r.deleted = 0
              AND m.status = 1 AND m.deleted = 0
            """)
    List<SysMenu> selectEnabledByUserId(Long userId);
}
