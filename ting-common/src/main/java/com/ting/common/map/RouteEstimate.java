package com.ting.common.map;

import lombok.Data;

import java.util.ArrayList;
import java.util.List;

/**
 * 路线预估结果（对照腾讯位置：里程、时长、路径点）。
 */
@Data
public class RouteEstimate {
    /** 预估里程（米） */
    private long distanceMeters;
    /** 预估时长（秒） */
    private long durationSeconds;
    /** 清洗后的路径点（端上地图用）；桩实现可为起终点两点 */
    private List<LatLng> path = new ArrayList<>();
}
