package com.ting.common.security.web;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.auth.DataScope;
import com.ting.common.core.auth.GatewaySigner;
import com.ting.common.security.LoginUser;
import com.ting.common.security.SecurityProperties;
import com.ting.common.security.SecurityUtils;
import jakarta.servlet.http.HttpServlet;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import tools.jackson.databind.json.JsonMapper;

import java.util.Optional;
import java.util.Set;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;

class GatewayAuthFilterTest {

    private static final String SECRET = "test-secret";
    private static final LoginUser USER = new LoginUser(1L, "alice", "hash", 2L, false, Set.of("staff"),
            Set.of("system:user:list"), DataScope.SELF);

    private GatewayAuthFilter filter;

    @BeforeEach
    void setUp() {
        SecurityProperties properties = new SecurityProperties();
        properties.setGatewaySignSecret(SECRET);
        filter = new GatewayAuthFilter(properties,
                (userId, tokenHash) -> userId == 1L ? Optional.of(USER) : Optional.empty(),
                new SecurityResponseWriter(JsonMapper.builder().build()));
    }

    @Test
    void signedRequestLoadsCurrentUser() throws Exception {
        AtomicReference<LoginUser> seen = new AtomicReference<>();
        MockFilterChain chain = new MockFilterChain(new HttpServlet() {
            @Override
            protected void service(HttpServletRequest req, HttpServletResponse res) {
                seen.set(SecurityUtils.currentUser().orElse(null));
            }
        });
        MockHttpServletResponse response = new MockHttpServletResponse();

        filter.doFilter(signed("1", "hash", System.currentTimeMillis()), response, chain);

        assertThat(response.getStatus()).isEqualTo(200);
        assertThat(seen.get()).isEqualTo(USER);
        assertThat(SecurityUtils.currentUser()).as("请求结束后清理上下文").isEmpty();
    }

    @Test
    void unsignedRequestIsRejected() throws Exception {
        MockHttpServletRequest request = new MockHttpServletRequest("GET", "/users/page");
        request.addHeader(AuthConstants.HEADER_USER_ID, "1");
        MockHttpServletResponse response = new MockHttpServletResponse();
        MockFilterChain chain = new MockFilterChain();

        filter.doFilter(request, response, chain);

        assertThat(response.getStatus()).isEqualTo(401);
        assertThat(chain.getRequest()).isNull();
    }

    @Test
    void forgedUserIdFailsSignature() throws Exception {
        MockHttpServletRequest request = signed("1", "hash", System.currentTimeMillis());
        request.removeHeader(AuthConstants.HEADER_USER_ID);
        request.addHeader(AuthConstants.HEADER_USER_ID, "2");
        MockHttpServletResponse response = new MockHttpServletResponse();

        filter.doFilter(request, response, new MockFilterChain());

        assertThat(response.getStatus()).isEqualTo(401);
    }

    @Test
    void staleTimestampIsRejected() throws Exception {
        long tenMinutesAgo = System.currentTimeMillis() - 10 * 60 * 1000;
        MockHttpServletResponse response = new MockHttpServletResponse();

        filter.doFilter(signed("1", "hash", tenMinutesAgo), response, new MockFilterChain());

        assertThat(response.getStatus()).isEqualTo(401);
    }

    @Test
    void disabledUserIsRejected() throws Exception {
        MockHttpServletResponse response = new MockHttpServletResponse();

        filter.doFilter(signed("9", "hash", System.currentTimeMillis()), response, new MockFilterChain());

        assertThat(response.getStatus()).isEqualTo(401);
        assertThat(response.getContentAsString()).contains("账号不存在或已停用");
    }

    private static MockHttpServletRequest signed(String userId, String tokenHash, long ts) {
        MockHttpServletRequest request = new MockHttpServletRequest("GET", "/users/page");
        request.addHeader(AuthConstants.HEADER_USER_ID, userId);
        request.addHeader(AuthConstants.HEADER_TOKEN_HASH, tokenHash);
        request.addHeader(AuthConstants.HEADER_GATEWAY_TS, String.valueOf(ts));
        request.addHeader(AuthConstants.HEADER_GATEWAY_SIGN, GatewaySigner.sign(SECRET, userId, tokenHash, ts));
        return request;
    }
}
