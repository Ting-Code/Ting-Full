package com.ting.system.monitor.oplog;

import com.ting.common.core.exception.BizException;
import com.ting.common.core.trace.TraceContext;
import com.ting.common.security.LoginUser;
import com.ting.common.security.SecurityUtils;
import com.ting.common.web.ClientIp;
import com.ting.system.monitor.entity.SysOperLog;
import com.ting.system.monitor.service.OperLogService;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.http.HttpServletRequest;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.aspectj.lang.ProceedingJoinPoint;
import org.aspectj.lang.annotation.Around;
import org.aspectj.lang.annotation.Aspect;
import org.aspectj.lang.reflect.MethodSignature;
import org.springframework.core.io.InputStreamSource;
import org.springframework.http.HttpHeaders;
import org.springframework.stereotype.Component;
import org.springframework.validation.BindingResult;
import org.springframework.web.context.request.RequestContextHolder;
import org.springframework.web.context.request.ServletRequestAttributes;

import java.time.LocalDateTime;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Objects;

/**
 * 在请求线程里收集上下文（用户、IP、参数、链路号），再交给线程池异步落库。
 * 写日志失败只打错误日志，不影响业务结果。
 */
@Slf4j
@Aspect
@Component
@RequiredArgsConstructor
public class OperLogAspect {

    private static final int SUCCESS = 1;
    private static final int FAILURE = 0;

    private final OperLogService operLogService;
    private final ParamMasker paramMasker;

    @Around("@annotation(operLog)")
    public Object around(ProceedingJoinPoint joinPoint, OperLog operLog) throws Throwable {
        long start = System.nanoTime();
        Throwable error = null;
        try {
            return joinPoint.proceed();
        } catch (Throwable e) {
            error = e;
            throw e;
        } finally {
            try {
                operLogService.record(build(joinPoint, operLog, error, (System.nanoTime() - start) / 1_000_000));
            } catch (RuntimeException e) {
                log.error("收集操作日志失败 {}#{}", joinPoint.getSignature().getDeclaringTypeName(),
                        joinPoint.getSignature().getName(), e);
            }
        }
    }

    private SysOperLog build(ProceedingJoinPoint joinPoint, OperLog operLog, Throwable error, long costMs) {
        MethodSignature signature = (MethodSignature) joinPoint.getSignature();
        SysOperLog entry = new SysOperLog();
        entry.setModule(operLog.module());
        entry.setAction(operLog.action());
        entry.setHandler(truncate(signature.getDeclaringType().getSimpleName() + "#" + signature.getName(), 200));
        entry.setStatus(error == null ? SUCCESS : FAILURE);
        entry.setErrorMsg(error == null ? "" : truncate(errorMessage(error), 500));
        entry.setCostMs((int) Math.min(costMs, Integer.MAX_VALUE));
        entry.setTraceId(Objects.requireNonNullElse(TraceContext.current(), ""));
        entry.setCreatedAt(LocalDateTime.now());

        LoginUser user = SecurityUtils.currentUser().orElse(null);
        entry.setUserId(user == null ? null : user.userId());
        entry.setUsername(user == null ? "" : user.username());

        HttpServletRequest request = currentRequest();
        entry.setRequestMethod(request == null ? "" : request.getMethod());
        entry.setRequestUri(request == null ? "" : truncate(request.getRequestURI(), 255));
        entry.setIp(request == null ? "" : ClientIp.of(request));
        entry.setUserAgent(request == null ? "" : truncate(
                Objects.requireNonNullElse(request.getHeader(HttpHeaders.USER_AGENT), ""), 255));
        entry.setParams(operLog.saveParams() ? paramMasker.toJson(params(signature, joinPoint.getArgs())) : "");
        return entry;
    }

    private static Map<String, Object> params(MethodSignature signature, Object[] args) {
        String[] names = signature.getParameterNames();
        Map<String, Object> params = new LinkedHashMap<>();
        for (int i = 0; i < args.length; i++) {
            Object arg = args[i];
            if (arg == null || arg instanceof ServletRequest || arg instanceof ServletResponse
                    || arg instanceof BindingResult || arg instanceof InputStreamSource) {
                continue;
            }
            params.put(names == null ? "arg" + i : names[i], arg);
        }
        return params;
    }

    /**
     * 业务异常的提示是给人看的，原样存；其他异常只存类型和消息，不存堆栈。
     */
    private static String errorMessage(Throwable error) {
        if (error instanceof BizException) {
            return error.getMessage();
        }
        return error.getClass().getSimpleName() + (error.getMessage() == null ? "" : ": " + error.getMessage());
    }

    private static HttpServletRequest currentRequest() {
        return RequestContextHolder.getRequestAttributes() instanceof ServletRequestAttributes attributes
                ? attributes.getRequest() : null;
    }

    private static String truncate(String value, int max) {
        return value.length() <= max ? value : value.substring(0, max);
    }
}
