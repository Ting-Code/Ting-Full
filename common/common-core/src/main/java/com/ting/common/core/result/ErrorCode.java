package com.ting.common.core.result;

/**
 * 错误码。code 给前端判断业务，httpStatus 给网关、监控和浏览器判断请求结果。
 */
public enum ErrorCode {

    OK(0, 200, "ok"),
    BAD_REQUEST(400, 400, "请求参数错误"),
    UNAUTHORIZED(401, 401, "未登录或登录已失效"),
    FORBIDDEN(403, 403, "没有访问权限"),
    NOT_FOUND(404, 404, "资源不存在"),
    CONFLICT(409, 409, "数据已被他人修改，请刷新后重试"),
    TOO_MANY_REQUESTS(429, 429, "操作太频繁，请稍后再试"),
    BIZ_ERROR(1000, 400, "业务处理失败"),
    INTERNAL_ERROR(500, 500, "服务器开小差了，请稍后再试");

    private final int code;
    private final int httpStatus;
    private final String message;

    ErrorCode(int code, int httpStatus, String message) {
        this.code = code;
        this.httpStatus = httpStatus;
        this.message = message;
    }

    public int code() {
        return code;
    }

    public int httpStatus() {
        return httpStatus;
    }

    public String message() {
        return message;
    }
}
