package com.ting.biz.controller;

import com.ting.common.map.LatLng;
import com.ting.common.map.MapService;
import com.ting.common.map.RouteEstimate;
import com.ting.common.result.R;
import lombok.Data;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 地图预估（对照地图微服务封装；当前本地桩）。
 */
@RestController
@RequestMapping("/biz/map")
@RequiredArgsConstructor
public class MapController {

    private final MapService mapService;

    @PostMapping("/estimate")
    public R<RouteEstimate> estimate(@RequestBody EstimateRequest req) {
        return R.ok(mapService.estimateDriving(
                new LatLng(req.getFromLat(), req.getFromLng()),
                new LatLng(req.getToLat(), req.getToLng())));
    }

    @Data
    public static class EstimateRequest {
        private double fromLat;
        private double fromLng;
        private double toLat;
        private double toLng;
    }
}
