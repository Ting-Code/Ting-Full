package com.ting.common.security.config;

import com.ting.common.core.auth.CurrentUserIdSupplier;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUserLoader;
import com.ting.common.security.PermissionChecker;
import com.ting.common.security.SecurityProperties;
import com.ting.common.security.SecurityUtils;
import com.ting.common.security.web.GatewayAuthFilter;
import com.ting.common.security.web.SecurityExceptionAdvice;
import com.ting.common.security.web.SecurityResponseWriter;
import com.ting.common.security.web.SpaCsrfTokenRequestHandler;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpHeaders;
import org.springframework.security.config.annotation.method.configuration.EnableMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.core.userdetails.UsernameNotFoundException;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.csrf.CookieCsrfTokenRepository;
import org.springframework.security.web.csrf.CsrfException;
import org.springframework.security.web.csrf.CsrfFilter;
import tools.jackson.databind.json.JsonMapper;

/**
 * 只用 Spring Security 的核心：过滤器链、密码编码、方法级权限、统一 401/403。
 * 不用表单登录、Session、OAuth2；登录接口由业务服务自己实现，Token 存 Redis。
 */
@AutoConfiguration
@EnableMethodSecurity
@EnableConfigurationProperties(SecurityProperties.class)
@Import(SecurityExceptionAdvice.class)
public class SecurityAutoConfiguration {

    /** Order 2：业务 API。Order 1 是 system 里的授权服务器链。 */
    @Bean
    @Order(2)
    public SecurityFilterChain securityFilterChain(HttpSecurity http, SecurityProperties properties,
                                                   LoginUserLoader loginUserLoader,
                                                   SecurityResponseWriter responseWriter) throws Exception {
        CookieCsrfTokenRepository csrfRepository = CookieCsrfTokenRepository.withHttpOnlyFalse();
        csrfRepository.setCookiePath("/");

        String[] permitPaths = properties.getPermitPaths().toArray(String[]::new);

        http
                .csrf(csrf -> csrf
                        .csrfTokenRepository(csrfRepository)
                        .csrfTokenRequestHandler(new SpaCsrfTokenRequestHandler())
                        // Bearer 不会被浏览器自动带上，没有 CSRF 风险；设备码/CLI 换票来自 CLI，无 Cookie
                        .ignoringRequestMatchers(request -> {
                            if (request.getHeader(HttpHeaders.AUTHORIZATION) != null) {
                                return true;
                            }
                            String path = request.getRequestURI();
                            return "/auth/device/code".equals(path)
                                    || "/auth/device/token".equals(path)
                                    || "/auth/cli/token".equals(path)
                                    || "/oauth2/token".equals(path)
                                    || "/oauth2/introspect".equals(path)
                                    || "/oauth2/revoke".equals(path);
                        }))
                .sessionManagement(session -> session.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
                .formLogin(AbstractHttpConfigurer::disable)
                .httpBasic(AbstractHttpConfigurer::disable)
                .logout(AbstractHttpConfigurer::disable)
                .requestCache(AbstractHttpConfigurer::disable)
                .authorizeHttpRequests(auth -> auth
                        .requestMatchers("/actuator/health/**").permitAll()
                        .requestMatchers(permitPaths).permitAll()
                        .anyRequest().authenticated())
                .exceptionHandling(ex -> ex
                        .authenticationEntryPoint((request, response, e) ->
                                responseWriter.write(response, ErrorCode.UNAUTHORIZED, ErrorCode.UNAUTHORIZED.message()))
                        .accessDeniedHandler((request, response, e) -> responseWriter.write(response,
                                ErrorCode.FORBIDDEN,
                                e instanceof CsrfException ? "页面已过期，请刷新后重试" : ErrorCode.FORBIDDEN.message())))
                .addFilterBefore(new GatewayAuthFilter(properties, loginUserLoader, responseWriter), CsrfFilter.class);
        return http.build();
    }

    @Bean
    public SecurityResponseWriter securityResponseWriter(JsonMapper jsonMapper) {
        return new SecurityResponseWriter(jsonMapper);
    }

    /**
     * 存储格式带算法前缀（如 {bcrypt}），以后换算法时旧密码照样能校验。
     */
    @Bean
    public PasswordEncoder passwordEncoder() {
        return PasswordEncoderFactories.createDelegatingPasswordEncoder();
    }

    @Bean(name = "perm")
    public PermissionChecker permissionChecker() {
        return new PermissionChecker();
    }

    @Bean
    public CurrentUserIdSupplier currentUserIdSupplier() {
        return SecurityUtils::currentUserId;
    }

    /**
     * 占位，阻止 Spring Boot 生成默认用户和随机密码；登录不走 UserDetailsService。
     */
    @Bean
    public UserDetailsService userDetailsService() {
        return username -> {
            throw new UsernameNotFoundException(username);
        };
    }
}
