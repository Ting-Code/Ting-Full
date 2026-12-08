package com.ting.biz.entity;

import com.baomidou.mybatisplus.annotation.IdType;
import com.baomidou.mybatisplus.annotation.TableId;
import com.baomidou.mybatisplus.annotation.TableName;
import lombok.Data;

import java.math.BigDecimal;
import java.time.LocalDateTime;

@Data
@TableName("ride_order")
public class RideOrder {

    @TableId(type = IdType.AUTO)
    private Long id;
    private Long passengerId;
    private Long driverId;
    private Integer status;
    private String fromAddress;
    private String toAddress;
    private BigDecimal fromLat;
    private BigDecimal fromLng;
    private BigDecimal toLat;
    private BigDecimal toLng;
    private Long distanceM;
    private Long durationS;
    private BigDecimal amount;
    private String plateNo;
    private String carType;
    private String remark;
    private LocalDateTime expireAt;
    private LocalDateTime createdAt;
    private LocalDateTime updatedAt;
}
