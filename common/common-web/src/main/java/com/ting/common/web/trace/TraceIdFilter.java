package com.ting.common.web.trace;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.trace.TraceContext;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.slf4j.MDC;
import org.springframework.util.StringUtils;
import org.springframework.web.filter.OncePerRequestFilter;

import java.io.IOException;

/**
 * 取网关传来的链路号（没有就新建），放进日志 MDC 和响应头。
 */
public class TraceIdFilter extends OncePerRequestFilter {

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        String traceId = request.getHeader(AuthConstants.HEADER_TRACE_ID);
        if (!StringUtils.hasText(traceId) || traceId.length() > 64) {
            traceId = TraceContext.newTraceId();
        }
        MDC.put(TraceContext.MDC_KEY, traceId);
        response.setHeader(AuthConstants.HEADER_TRACE_ID, traceId);
        try {
            chain.doFilter(request, response);
        } finally {
            MDC.remove(TraceContext.MDC_KEY);
        }
    }
}
