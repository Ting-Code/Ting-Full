package com.ting.biz.controller;

import com.ting.biz.dto.OrderCreateRequest;
import com.ting.biz.dto.OrderCreateResult;
import com.ting.biz.dto.OrderGrabRequest;
import com.ting.biz.dto.OrderPreviewRequest;
import com.ting.biz.dto.OrderQuote;
import com.ting.biz.dto.OrderStatusView;
import com.ting.biz.entity.RideOrder;
import com.ting.biz.service.OrderService;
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
public class OrderController {

    private final OrderService orderService;

    @PostMapping("/preview")
    public R<OrderQuote> preview(
            @Valid @RequestBody OrderPreviewRequest request,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.preview(request));
    }

    @PostMapping
    public R<OrderCreateResult> create(
            @Valid @RequestBody OrderCreateRequest request,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.create(userId, request));
    }

    @PostMapping("/grab")
    public R<RideOrder> grab(
            @Valid @RequestBody OrderGrabRequest request,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.grab(userId, request.getOrderId()));
    }

    /** 闪退重进：当前进行中订单 */
    @GetMapping("/current")
    public R<RideOrder> current(
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.current(userId));
    }

    @GetMapping("/{id}/status")
    public R<OrderStatusView> status(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.status(id, userId));
    }

    @PostMapping("/{id}/cancel")
    public R<Void> cancel(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        orderService.cancelWaiting(userId, id);
        return R.ok();
    }

    /** 司机：到达上车点 ACCEPTED→ARRIVED */
    @PostMapping("/{id}/arrive")
    public R<RideOrder> arrive(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.arrive(userId, id));
    }

    /** 乘客：确认司机已到（Redis 握手 1→2，不改订单状态） */
    @PostMapping("/{id}/confirm-arrive")
    public R<Boolean> confirmArrive(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.confirmArrive(userId, id));
    }

    /** 司机：开始代驾 ARRIVED→IN_PROGRESS（须乘客已确认） */
    @PostMapping("/{id}/start")
    public R<RideOrder> start(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.start(userId, id));
    }

    /** 司机：结束行程 IN_PROGRESS→FINISHED */
    @PostMapping("/{id}/finish")
    public R<RideOrder> finish(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.finish(userId, id));
    }

    @GetMapping("/{id}")
    public R<RideOrder> detail(
            @PathVariable Long id,
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        requireLogin(userId);
        return R.ok(orderService.get(id, userId));
    }

    private static void requireLogin(Long userId) {
        if (userId == null) {
            throw new BizException(401, "未登录");
        }
    }
}
