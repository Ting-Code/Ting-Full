package com.ting.user.service;

import com.ting.user.dto.TodayBusiness;

/**
 * 当日业务统计来源。默认空实现；有订单服务后可换成 Feign/本地查询。
 */
public interface TodayBusinessProvider {
    TodayBusiness today(Long userId);
}
