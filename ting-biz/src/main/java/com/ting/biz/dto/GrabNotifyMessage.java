package com.ting.biz.dto;

import lombok.Data;

import java.math.BigDecimal;

/** 推给司机的抢单通知（消息体） */
@Data
public class GrabNotifyMessage {
    private Long orderId;
    private Long passengerId;
    private String fromAddress;
    private String toAddress;
    private Long distanceM;
    private BigDecimal amount;
    private long createdAtMs;
}
