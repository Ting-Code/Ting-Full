package com.ting.biz.controller;

import com.ting.biz.dto.DriverOnlineRequest;
import com.ting.biz.dto.NearbyDriver;
import com.ting.biz.service.DriverLocationService;
import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.common.result.R;
import jakarta.validation.Valid;
import lombok.Data;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/biz/driver")
@RequiredArgsConstructor
public class DriverLocationController {

    private final DriverLocationService driverLocationService;

    /** 司机上线/刷新定位 */
    @PostMapping("/online")
    public R<Void> online(
            @Valid @RequestBody DriverOnlineRequest request,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        driverLocationService.online(userId, request);
        return R.ok();
    }

    /** 停止接单 */
    @PostMapping("/offline")
    public R<Void> offline(
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        driverLocationService.offline(userId);
        return R.ok();
    }

    /** 调试：按上车点查附近合适司机 */
    @PostMapping("/nearby")
    public R<List<NearbyDriver>> nearby(@RequestBody NearbyQuery q) {
        int distM = q.getOrderDistanceM() == null ? 3000 : q.getOrderDistanceM();
        return R.ok(driverLocationService.findNearby(
                q.getFromLat(), q.getFromLng(), q.getToLat(), q.getToLng(), distM));
    }

    private static void requireLogin(Long userId) {
        if (userId == null) {
            throw new BizException(401, "未登录");
        }
    }

    @Data
    public static class NearbyQuery {
        private double fromLat;
        private double fromLng;
        private double toLat;
        private double toLng;
        private Integer orderDistanceM;
    }
}
