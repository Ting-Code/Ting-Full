package com.ting.common.map;

import com.ting.common.exception.BizException;
import org.springframework.stereotype.Component;

import java.util.List;

/**
 * 本地桩：用球面距离估算里程，按 30km/h 估时长；不调腾讯云。
 * 正式环境换成 Http 调位置服务 API 即可。
 */
@Component
public class LocalMapService implements MapService {

    private static final double EARTH_RADIUS_M = 6371000D;
    /** 桩：平均时速 30km/h → m/s */
    private static final double DEFAULT_SPEED_M_S = 30000D / 3600D;

    @Override
    public RouteEstimate estimateDriving(LatLng from, LatLng to) {
        if (from == null || to == null) {
            throw new BizException("起终点不能为空");
        }
        validate(from);
        validate(to);

        double meters = haversineMeters(from.getLat(), from.getLng(), to.getLat(), to.getLng());
        // 道路非直线：桩乘 1.3
        long distance = Math.max(1, Math.round(meters * 1.3));
        long duration = Math.max(60, Math.round(distance / DEFAULT_SPEED_M_S));

        RouteEstimate est = new RouteEstimate();
        est.setDistanceMeters(distance);
        est.setDurationSeconds(duration);
        est.setPath(List.of(
                new LatLng(from.getLat(), from.getLng()),
                new LatLng(to.getLat(), to.getLng())));
        return est;
    }

    private static void validate(LatLng p) {
        if (p.getLat() < -90 || p.getLat() > 90 || p.getLng() < -180 || p.getLng() > 180) {
            throw new BizException("坐标非法");
        }
    }

    private static double haversineMeters(double lat1, double lng1, double lat2, double lng2) {
        double rlat1 = Math.toRadians(lat1);
        double rlat2 = Math.toRadians(lat2);
        double dLat = Math.toRadians(lat2 - lat1);
        double dLng = Math.toRadians(lng2 - lng1);
        double a = Math.sin(dLat / 2) * Math.sin(dLat / 2)
                + Math.cos(rlat1) * Math.cos(rlat2) * Math.sin(dLng / 2) * Math.sin(dLng / 2);
        double c = 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a));
        return EARTH_RADIUS_M * c;
    }
}
