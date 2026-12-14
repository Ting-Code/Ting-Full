package com.ting.system.auth.service;

import com.baomidou.mybatisplus.core.MybatisConfiguration;
import com.baomidou.mybatisplus.core.metadata.TableInfoHelper;
import com.ting.common.core.auth.DataScope;
import com.ting.common.core.exception.BizException;
import com.ting.common.security.LoginUser;
import com.ting.system.auth.dto.ChangePasswordRequest;
import com.ting.system.auth.dto.ProfileUpdateRequest;
import com.ting.system.user.entity.SysUser;
import com.ting.system.user.mapper.SysUserMapper;
import org.apache.ibatis.builder.MapperBuilderAssistant;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
class AccountServiceTest {

    @Mock
    private SysUserMapper userMapper;
    @Mock
    private PasswordEncoder passwordEncoder;
    @Mock
    private TokenService tokenService;
    @Mock
    private EmailCodeService emailCodeService;
    @Mock
    private PermissionService permissionService;
    @InjectMocks
    private AccountService accountService;

    private LoginUser loginUser;
    private SysUser user;

    @BeforeAll
    static void initMybatisPlus() {
        TableInfoHelper.initTableInfo(new MapperBuilderAssistant(new MybatisConfiguration(), ""), SysUser.class);
    }

    @BeforeEach
    void setUp() {
        loginUser = new LoginUser(10L, "alice", "hash-current", 1L, false, Set.of("user"), Set.of(), DataScope.SELF);
        user = new SysUser();
        user.setId(10L);
        user.setUsername("alice");
        user.setNickname("Alice");
        user.setPasswordHash("{bcrypt}old");
        user.setPasswordExpired(true);
        user.setPhone("13800000000");
    }

    @Test
    void changePasswordRejectsWrongOldPassword() {
        when(userMapper.selectById(10L)).thenReturn(user);
        when(passwordEncoder.matches("bad", user.getPasswordHash())).thenReturn(false);

        assertThatThrownBy(() -> accountService.changePassword(loginUser, new ChangePasswordRequest("bad", "Newpass1")))
                .isInstanceOf(BizException.class)
                .hasMessageContaining("当前密码错误");
        verify(tokenService, never()).revokeOthers(any(), any());
    }

    @Test
    void changePasswordKeepsCurrentSessionAndClearsExpiredFlag() {
        when(userMapper.selectById(10L)).thenReturn(user);
        when(passwordEncoder.matches("Oldpass1", user.getPasswordHash())).thenReturn(true);
        when(passwordEncoder.matches("Newpass1", user.getPasswordHash())).thenReturn(false);
        when(passwordEncoder.encode("Newpass1")).thenReturn("{bcrypt}new");

        accountService.changePassword(loginUser, new ChangePasswordRequest("Oldpass1", "Newpass1"));

        verify(userMapper).update(any());
        verify(tokenService).revokeOthers(10L, "hash-current");
        verify(tokenService, never()).revokeAll(any());
    }

    @Test
    void updateProfileOnlyTouchesSelf() {
        when(userMapper.selectById(10L)).thenReturn(user);

        accountService.updateProfile(loginUser, new ProfileUpdateRequest("新名字", "13900000000"));

        verify(userMapper).update(any());
        verify(permissionService).evict(10L);
    }

    @Test
    void profileReturnsExpiredFlag() {
        when(userMapper.selectById(10L)).thenReturn(user);
        assertThat(accountService.profile(loginUser).passwordExpired()).isTrue();
    }
}
