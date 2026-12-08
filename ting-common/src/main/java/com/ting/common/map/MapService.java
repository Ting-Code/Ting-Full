package com.ting.common.map;

/**
 * 地图能力抽象：课内腾讯位置服务；业务只依赖本接口。
 */
public interface MapService {

    /**
     * 驾车路线预估：里程、时长、路径点。
     */
    RouteEstimate estimateDriving(LatLng from, LatLng to);
}
