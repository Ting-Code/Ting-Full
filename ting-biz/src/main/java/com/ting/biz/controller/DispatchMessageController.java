package com.ting.biz.controller;

import com.ting.biz.dto.GrabNotifyMessage;
import com.ting.biz.service.DispatchMessageService;
import com.ting.common.constant.AuthConstants;
import com.ting.common.exception.BizException;
import com.ting.common.result.R;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/biz/dispatch")
@RequiredArgsConstructor
public class DispatchMessageController {

    private final DispatchMessageService dispatchMessageService;

    /** 司机拉取一条抢单消息（消息桩；正式可用 WebSocket/MQ 推） */
    @PostMapping("/poll")
    public R<GrabNotifyMessage> poll(
            @RequestHeader(value = AuthConstants.USER_ID_HEADER, required = false) Long userId) {
        if (userId == null) {
            throw new BizException(401, "未登录");
        }
        return R.ok(dispatchMessageService.poll(userId));
    }
}
