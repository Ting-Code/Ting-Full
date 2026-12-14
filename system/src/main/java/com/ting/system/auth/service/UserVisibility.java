package com.ting.system.auth.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.mybatis.DataScopes;
import com.ting.common.security.LoginUser;
import com.ting.common.security.SecurityUtils;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Component;

import java.util.List;

/**
 * 按当前用户数据范围列出可见的用户编号；日志、监控等只有 userId 没有部门列时用。
 *
 * @return null 表示全部可见；空列表表示一个都看不见
 */
@Component
@RequiredArgsConstructor
public class UserVisibility {

    private final SysUserMapper userMapper;

    public List<Long> visibleUserIds() {
        return visibleUserIds(SecurityUtils.requireUser());
    }

    public List<Long> visibleUserIds(LoginUser current) {
        if (current.dataScope().all()) {
            return null;
        }
        var wrapper = Wrappers.<SysUser>lambdaQuery().select(SysUser::getId);
        DataScopes.apply(wrapper, current.dataScope(), current.userId(), SysUser::getDeptId, SysUser::getId);
        return userMapper.selectList(wrapper).stream().map(SysUser::getId).toList();
    }

    public boolean canSeeUser(Long userId) {
        LoginUser current = SecurityUtils.requireUser();
        if (current.dataScope().all()) {
            return true;
        }
        if (userId == null) {
            return false;
        }
        SysUser user = userMapper.selectById(userId);
        if (user == null) {
            return false;
        }
        return current.dataScope().allows(user.getDeptId(), user.getId(), current.userId());
    }
}
