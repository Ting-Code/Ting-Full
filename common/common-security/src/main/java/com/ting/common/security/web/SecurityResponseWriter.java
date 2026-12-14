package com.ting.common.security.web;

import com.ting.common.core.result.ErrorCode;
import com.ting.common.core.result.R;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.http.MediaType;
import tools.jackson.databind.json.JsonMapper;

import java.io.IOException;
import java.nio.charset.StandardCharsets;

/**
 * 过滤器链里没有 Controller，401/403 在这里直接写统一返回体。
 */
public class SecurityResponseWriter {

    private final JsonMapper jsonMapper;

    public SecurityResponseWriter(JsonMapper jsonMapper) {
        this.jsonMapper = jsonMapper;
    }

    public void write(HttpServletResponse response, ErrorCode errorCode, String message) throws IOException {
        response.setStatus(errorCode.httpStatus());
        response.setCharacterEncoding(StandardCharsets.UTF_8.name());
        response.setContentType(MediaType.APPLICATION_JSON_VALUE);
        response.getWriter().write(jsonMapper.writeValueAsString(R.fail(errorCode.code(), message)));
    }
}
