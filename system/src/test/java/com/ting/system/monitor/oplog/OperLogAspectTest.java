package com.ting.system.monitor.oplog;

import com.ting.common.core.auth.DataScope;
import com.ting.common.core.exception.BizException;
import com.ting.common.security.LoginUser;
import com.ting.system.monitor.entity.SysOperLog;
import com.ting.system.monitor.service.OperLogService;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.aop.aspectj.annotation.AspectJProxyFactory;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.web.context.request.RequestContextHolder;
import org.springframework.web.context.request.ServletRequestAttributes;
import tools.jackson.databind.json.JsonMapper;

import java.util.List;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

class OperLogAspectTest {

    static class DemoController {

        @OperLog(module = "用户管理", action = "重置密码")
        public String reset(Long id, PasswordBody body) {
            if (id == 0) {
                throw new BizException("用户不存在");
            }
            return "ok";
        }

        @OperLog(module = "用户管理", action = "导入", saveParams = false)
        public void importUsers(String content) {
        }

        public void notLogged() {
        }
    }

    record PasswordBody(String password) {
    }

    private final OperLogService operLogService = mock(OperLogService.class);
    private DemoController controller;

    @BeforeEach
    void setUp() {
        AspectJProxyFactory factory = new AspectJProxyFactory(new DemoController());
        factory.addAspect(new OperLogAspect(operLogService, new ParamMasker(JsonMapper.builder().build())));
        controller = factory.getProxy();

        MockHttpServletRequest request = new MockHttpServletRequest("PUT", "/users/5/password");
        request.addHeader("X-Client-Ip", "10.0.0.8");
        request.addHeader("User-Agent", "JUnit");
        RequestContextHolder.setRequestAttributes(new ServletRequestAttributes(request));
        LoginUser user = new LoginUser(1L, "admin", "hash", 1L, true, Set.of(), Set.of("*"), DataScope.ALL);
        SecurityContextHolder.getContext()
                .setAuthentication(UsernamePasswordAuthenticationToken.authenticated(user, null, List.of()));
    }

    @AfterEach
    void tearDown() {
        RequestContextHolder.resetRequestAttributes();
        SecurityContextHolder.clearContext();
    }

    @Test
    void successIsRecordedWithMaskedParams() {
        assertThat(controller.reset(5L, new PasswordBody("Secret123"))).isEqualTo("ok");

        SysOperLog entry = captured();
        assertThat(entry.getStatus()).isEqualTo(1);
        assertThat(entry.getModule()).isEqualTo("用户管理");
        assertThat(entry.getAction()).isEqualTo("重置密码");
        assertThat(entry.getUsername()).isEqualTo("admin");
        assertThat(entry.getIp()).isEqualTo("10.0.0.8");
        assertThat(entry.getRequestMethod()).isEqualTo("PUT");
        assertThat(entry.getRequestUri()).isEqualTo("/users/5/password");
        assertThat(entry.getHandler()).isEqualTo("DemoController#reset");
        assertThat(entry.getParams()).contains("\"id\":5", "\"password\":\"******\"").doesNotContain("Secret123");
        assertThat(entry.getErrorMsg()).isEmpty();
    }

    @Test
    void failureIsRecordedAndExceptionStillThrown() {
        assertThatThrownBy(() -> controller.reset(0L, new PasswordBody("x"))).isInstanceOf(BizException.class);

        SysOperLog entry = captured();
        assertThat(entry.getStatus()).isEqualTo(0);
        assertThat(entry.getErrorMsg()).isEqualTo("用户不存在");
    }

    @Test
    void paramsCanBeSkipped() {
        controller.importUsers("big content");

        assertThat(captured().getParams()).isEmpty();
    }

    @Test
    void methodsWithoutAnnotationAreIgnored() {
        controller.notLogged();

        verify(operLogService, never()).record(any());
    }

    private SysOperLog captured() {
        ArgumentCaptor<SysOperLog> captor = ArgumentCaptor.forClass(SysOperLog.class);
        verify(operLogService).record(captor.capture());
        return captor.getValue();
    }
}
