package com.ting.system.auth.service;

import com.ting.common.core.auth.AuthConstants;
import com.ting.common.core.auth.DataScope;
import com.ting.common.core.exception.BizException;
import com.ting.common.security.LoginUser;
import com.ting.system.auth.AuthProperties;
import com.ting.system.auth.dto.LoginResponse;
import com.ting.system.monitor.service.LoginLogService;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;
import org.springframework.data.redis.core.HashOperations;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;

import java.time.Duration;
import java.util.HashMap;
import java.util.Map;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
class DeviceAuthServiceTest {

    @Mock
    private StringRedisTemplate redis;
    @Mock
    private HashOperations<String, Object, Object> hashOps;
    @Mock
    private ValueOperations<String, String> valueOps;
    @Mock
    private AuthProperties properties;
    @Mock
    private SysUserMapper userMapper;
    @Mock
    private TokenService tokenService;
    @Mock
    private LoginLogService loginLogService;
    @InjectMocks
    private DeviceAuthService deviceAuthService;

    @BeforeEach
    void setUp() {
        when(redis.opsForHash()).thenReturn(hashOps);
        when(redis.opsForValue()).thenReturn(valueOps);
        when(properties.getDevicePollIntervalSeconds()).thenReturn(5);
        when(properties.getDeviceCodeTtl()).thenReturn(Duration.ofMinutes(10));
        when(properties.getDeviceVerificationUri()).thenReturn("http://127.0.0.1:5173/device");
        when(properties.getDeviceConfirmMaxAttempts()).thenReturn(5);
        when(properties.getDeviceConfirmLockDuration()).thenReturn(Duration.ofMinutes(15));
        when(properties.getMaxLifetime()).thenReturn(Duration.ofDays(7));
    }

    @Test
    void formatsAndNormalizesUserCode() {
        assertThat(DeviceAuthService.formatUserCode("ABCD1234")).isEqualTo("ABCD-1234");
        assertThat(DeviceAuthService.normalizeUserCode("ab cd-12")).isEqualTo("ABCD12");
    }

    @Test
    void pollReturnsPending() {
        Map<Object, Object> session = baseSession("pending", null);
        when(hashOps.entries(AuthConstants.REDIS_DEVICE + "dev1")).thenReturn(session);

        assertThatThrownBy(() -> deviceAuthService.pollToken("dev1", "127.0.0.1", "cli"))
                .isInstanceOf(BizException.class)
                .hasMessage("authorization_pending");
    }

    @Test
    void pollTooFastReturnsSlowDown() {
        Map<Object, Object> session = baseSession("pending", null);
        session.put("lastPollAt", String.valueOf(System.currentTimeMillis()));
        when(hashOps.entries(AuthConstants.REDIS_DEVICE + "dev1")).thenReturn(session);

        assertThatThrownBy(() -> deviceAuthService.pollToken("dev1", "127.0.0.1", "cli"))
                .isInstanceOf(BizException.class)
                .hasMessage("slow_down");
    }

    @Test
    void pollApprovedIssuesCliToken() {
        Map<Object, Object> session = baseSession("approved", "10");
        when(hashOps.entries(AuthConstants.REDIS_DEVICE + "dev1")).thenReturn(session);
        SysUser user = new SysUser();
        user.setId(10L);
        user.setUsername("alice");
        user.setStatus(1);
        when(userMapper.selectById(10L)).thenReturn(user);
        when(tokenService.create(eq(user), any(), any(), any())).thenReturn("cli-token");

        LoginResponse response = deviceAuthService.pollToken("dev1", "127.0.0.1", "cli");

        assertThat(response.token()).isEqualTo("cli-token");
        verify(redis).delete(AuthConstants.REDIS_DEVICE + "dev1");
        verify(loginLogService).success(any(), eq(10L));
    }

    @Test
    void authorizeRejectsUnknownCode() {
        LoginUser loginUser = new LoginUser(10L, "alice", "h", 1L, false, Set.of(), Set.of(), DataScope.SELF);
        when(valueOps.get(AuthConstants.REDIS_DEVICE_CONFIRM_FAIL + 10L)).thenReturn(null);
        when(valueOps.get(AuthConstants.REDIS_DEVICE_USER + "BADCODE1")).thenReturn(null);
        when(valueOps.increment(AuthConstants.REDIS_DEVICE_CONFIRM_FAIL + 10L)).thenReturn(1L);

        assertThatThrownBy(() -> deviceAuthService.authorize(loginUser, "BADC-ODE1"))
                .isInstanceOf(BizException.class)
                .hasMessageContaining("设备码错误");
    }

    private static Map<Object, Object> baseSession(String status, String userId) {
        Map<Object, Object> session = new HashMap<>();
        session.put("userCode", "ABCD1234");
        session.put("status", status);
        session.put("interval", "5");
        session.put("lastPollAt", "0");
        if (userId != null) {
            session.put("userId", userId);
        }
        return session;
    }
}
