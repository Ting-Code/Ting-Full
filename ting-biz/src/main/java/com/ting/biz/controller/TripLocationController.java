package com.ting.biz.controller;

import com.ting.biz.dto.LatLngView;
import com.ting.biz.dto.LocationUpdateRequest;
import com.ting.biz.dto.ShareView;
import com.ting.biz.service.TripLocationService;
import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.common.result.R;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/biz/orders")
@RequiredArgsConstructor
public class TripLocationController {

    private final TripLocationService tripLocationService;

    /** 司机上报履约期实时定位（非 GEO） */
    @PostMapping("/{id}/location")
    public R<Void> upload(
            @PathVariable Long id,
            @Valid @RequestBody LocationUpdateRequest request,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        tripLocationService.upload(userId, id, request.getLat(), request.getLng());
        return R.ok();
    }

    /** 司乘查询司机实时点 */
    @GetMapping("/{id}/location")
    public R<LatLngView> location(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(tripLocationService.getDriverLive(userId, id));
    }

    /** 同显视图：按状态给出规划模式与是否需要司机实时点 */
    @GetMapping("/{id}/share-view")
    public R<ShareView> shareView(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(tripLocationService.shareView(userId, id));
    }

    private static void requireLogin(Long userId) {
        if (userId == null) {
            throw new BizException(401, "未登录");
        }
    }
}
