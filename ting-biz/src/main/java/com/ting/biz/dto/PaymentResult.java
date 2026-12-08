package com.ting.biz.dto;

import lombok.Data;

import java.math.BigDecimal;

@Data
public class PaymentResult {
    private Long orderId;
    private Long paymentId;
    private BigDecimal amount;
    private Integer orderStatus;
    /** true=本次新扣成功；false=幂等重放返回 */
    private boolean replay;
}
