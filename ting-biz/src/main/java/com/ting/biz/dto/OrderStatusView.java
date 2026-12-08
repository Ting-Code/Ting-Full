package com.ting.biz.dto;

import lombok.Data;

/** 乘客/司机轮询用的轻量状态视图 */
@Data
public class OrderStatusView {
    private Long orderId;
    private Integer status;
    private Long driverId;
    private Long passengerId;
}
