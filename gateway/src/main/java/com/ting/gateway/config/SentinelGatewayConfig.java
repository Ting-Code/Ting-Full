package com.ting.gateway.config;

import com.alibaba.csp.sentinel.adapter.gateway.sc.callback.BlockRequestHandler;
import com.alibaba.csp.sentinel.adapter.gateway.sc.callback.GatewayCallbackManager;
import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.core.result.R;
import com.ting.common.core.trace.TraceContext;
import jakarta.annotation.PostConstruct;
import lombok.extern.slf4j.Slf4j;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpStatusCode;
import org.springframework.http.MediaType;
import org.springframework.web.reactive.function.server.ServerResponse;

/**
 * 限流规则放在 Nacos（SENTINEL_GROUP / gateway-flow-rules.json、gateway-api-groups.json），改了实时生效；
 * 首次启动由 {@link SentinelRuleBootstrap} 写入默认值。这里只统一被限流时的响应格式。
 */
@Slf4j
@Configuration(proxyBeanMethods = false)
public class SentinelGatewayConfig {

    @PostConstruct
    void registerBlockHandler() {
        BlockRequestHandler handler = (exchange, ex) -> {
            String traceId = exchange.getResponse().getHeaders().getFirst(AuthConstants.HEADER_TRACE_ID);
            if (traceId == null) {
                traceId = TraceContext.newTraceId();
            }
            log.warn("限流 path={} rule={}", exchange.getRequest().getPath(), ex.getClass().getSimpleName());
            ErrorCode code = ErrorCode.TOO_MANY_REQUESTS;
            return ServerResponse.status(HttpStatusCode.valueOf(code.httpStatus()))
                    .contentType(MediaType.APPLICATION_JSON)
                    .header(AuthConstants.HEADER_TRACE_ID, traceId)
                    .bodyValue(new R<Void>(code.code(), "请求过于频繁，请稍后再试", null, traceId));
        };
        GatewayCallbackManager.setBlockHandler(handler);
    }
}
