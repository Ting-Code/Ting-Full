package com.ting.biz.dto;

import lombok.Data;

import java.math.BigDecimal;

@Data
public class OrderQuote {
    private long distanceMeters;
    private long durationSeconds;
    private BigDecimal amount;
}
