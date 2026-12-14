package com.ting.common.core.trace;

import org.slf4j.MDC;

import java.util.UUID;

/**
 * 链路号：网关生成，经请求头传给下游，写进日志 MDC 和响应体。
 */
public final class TraceContext {

    public static final String MDC_KEY = "traceId";

    private TraceContext() {
    }

    public static String current() {
        return MDC.get(MDC_KEY);
    }

    public static String newTraceId() {
        return UUID.randomUUID().toString().replace("-", "");
    }
}
