package com.ting.common.core.result;

import com.ting.common.core.trace.TraceContext;

/**
 * 统一返回体。
 *
 * @param code    0 表示成功，其余见 {@link ErrorCode}
 * @param msg     给人看的提示
 * @param data    数据
 * @param traceId 本次请求的链路号，排查时前后端对同一个值
 */
public record R<T>(int code, String msg, T data, String traceId) {

    public static <T> R<T> ok(T data) {
        return new R<>(ErrorCode.OK.code(), ErrorCode.OK.message(), data, TraceContext.current());
    }

    public static <T> R<T> ok() {
        return ok(null);
    }

    public static <T> R<T> fail(ErrorCode errorCode) {
        return fail(errorCode.code(), errorCode.message());
    }

    public static <T> R<T> fail(int code, String msg) {
        return new R<>(code, msg, null, TraceContext.current());
    }
}
