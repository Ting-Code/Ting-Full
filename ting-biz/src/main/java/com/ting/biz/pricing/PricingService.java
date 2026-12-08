package com.ting.biz.pricing;

import java.math.BigDecimal;

/**
 * 计价（对照课内规则引擎；本仓库先本地公式，规则表后补）。
 */
public interface PricingService {
    BigDecimal quote(long distanceMeters, long durationSeconds);
}
