package com.ting.biz.dto;

import lombok.Data;

/**
 * 司乘同显后端视图：告诉端「按哪段路规划」，不负责画地图。
 */
@Data
public class ShareView {
    private Long orderId;
    private Integer status;
    /** TO_PICKUP=赶往上车点；TO_DEST=赶往终点 */
    private String routeMode;
    private LatLngView from;
    private LatLngView to;
    /** 规划起点建议：DRIVER_LIVE / ORDER_FROM / ORDER_TO 等，端上选用 */
    private String routeStartHint;
    private String routeEndHint;
    private boolean needDriverLiveLocation;
    private LatLngView driverLive;
}
