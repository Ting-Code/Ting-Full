package com.ting.biz.dto;

import jakarta.validation.constraints.NotNull;
import lombok.Data;

/**
 * 司机上线/刷新定位：写 GEO + 接单条件缓存。
 */
@Data
public class DriverOnlineRequest {

    @NotNull
    private Double lat;
    @NotNull
    private Double lng;

    /** 接单半径（公里） */
    @NotNull
    private Integer acceptKm;

    /** 可接订单最大里程（公里） */
    @NotNull
    private Integer maxOrderKm;

    /** 定向接单纬度（可选） */
    private Double orientLat;
    /** 定向接单经度（可选） */
    private Double orientLng;
}
