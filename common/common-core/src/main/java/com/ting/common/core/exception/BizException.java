package com.ting.common.core.exception;

import com.ting.common.core.result.ErrorCode;

/**
 * 业务异常：可预期的失败，由全局异常处理转成统一返回，不打堆栈。
 */
public class BizException extends RuntimeException {

    private final ErrorCode errorCode;

    public BizException(String message) {
        this(ErrorCode.BIZ_ERROR, message);
    }

    public BizException(ErrorCode errorCode) {
        this(errorCode, errorCode.message());
    }

    public BizException(ErrorCode errorCode, String message) {
        super(message);
        this.errorCode = errorCode;
    }

    public ErrorCode getErrorCode() {
        return errorCode;
    }
}
