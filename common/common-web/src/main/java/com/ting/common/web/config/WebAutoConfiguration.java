package com.ting.common.web.config;

import com.ting.common.web.exception.GlobalExceptionHandler;
import com.ting.common.web.trace.TraceIdFilter;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnWebApplication;
import org.springframework.boot.jackson.autoconfigure.JsonMapperBuilderCustomizer;
import org.springframework.boot.web.servlet.FilterRegistrationBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.core.Ordered;
import tools.jackson.databind.module.SimpleModule;
import tools.jackson.databind.ser.std.ToStringSerializer;

@AutoConfiguration
@ConditionalOnWebApplication(type = ConditionalOnWebApplication.Type.SERVLET)
@Import(GlobalExceptionHandler.class)
public class WebAutoConfiguration {

    @Bean
    public FilterRegistrationBean<TraceIdFilter> traceIdFilter() {
        FilterRegistrationBean<TraceIdFilter> registration = new FilterRegistrationBean<>(new TraceIdFilter());
        registration.setOrder(Ordered.HIGHEST_PRECEDENCE);
        return registration;
    }

    /**
     * 雪花 ID 超过 JavaScript 安全整数，包装类型 Long 按字符串输出；
     * 计数、时长等用基本类型 long 声明，保持数字。
     */
    @Bean
    public JsonMapperBuilderCustomizer longAsStringCustomizer() {
        SimpleModule module = new SimpleModule("long-as-string");
        module.addSerializer(Long.class, ToStringSerializer.instance);
        return builder -> builder.addModule(module);
    }
}
