package com.ting.biz.pricing;

import org.springframework.stereotype.Component;

import java.math.BigDecimal;
import java.math.RoundingMode;

/**
 * 起步价 10 + 每公里 3（不足 1km 按 1km）。课内 QLExpress/规则表可替换本实现。
 */
@Component
public class SimplePricingService implements PricingService {

    private static final BigDecimal BASE = new BigDecimal("10.00");
    private static final BigDecimal PER_KM = new BigDecimal("3.00");

    @Override
    public BigDecimal quote(long distanceMeters, long durationSeconds) {
        long km = Math.max(1, (distanceMeters + 999) / 1000);
        return BASE.add(PER_KM.multiply(BigDecimal.valueOf(km))).setScale(2, RoundingMode.HALF_UP);
    }
}
