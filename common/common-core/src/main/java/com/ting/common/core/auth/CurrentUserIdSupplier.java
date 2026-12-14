package com.ting.common.core.auth;

/**
 * 取当前登录用户编号。审计字段填充等不关心登录方式的地方只依赖这个接口。
 */
@FunctionalInterface
public interface CurrentUserIdSupplier {

    /**
     * @return 当前用户编号；匿名或后台任务时返回 null
     */
    Long currentUserId();
}
