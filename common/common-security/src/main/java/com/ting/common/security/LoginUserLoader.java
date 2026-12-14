package com.ting.common.security;

import java.util.Optional;

/**
 * 按用户编号加载登录用户（含权限）。由业务服务实现，通常带缓存。
 */
public interface LoginUserLoader {

    /**
     * @return 用户不存在或已停用时返回空，请求按未登录处理
     */
    Optional<LoginUser> load(Long userId, String tokenHash);
}
