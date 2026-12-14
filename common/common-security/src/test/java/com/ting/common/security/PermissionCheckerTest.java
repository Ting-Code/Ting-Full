package com.ting.common.security;

import com.ting.common.core.auth.DataScope;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.context.SecurityContextHolder;

import java.util.List;
import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;

class PermissionCheckerTest {

    private final PermissionChecker perm = new PermissionChecker();

    @AfterEach
    void clear() {
        SecurityContextHolder.clearContext();
    }

    @Test
    void anonymousHasNothing() {
        assertThat(perm.has("system:user:list")).isFalse();
    }

    @Test
    void userHasOnlyGrantedCodes() {
        login(false, Set.of("system:user:list"));

        assertThat(perm.has("system:user:list")).isTrue();
        assertThat(perm.has("system:user:delete")).isFalse();
        assertThat(perm.any("system:user:delete", "system:user:list")).isTrue();
    }

    @Test
    void superAdminHasEverything() {
        login(true, Set.of());

        assertThat(perm.has("anything:at:all")).isTrue();
    }

    private static void login(boolean superAdmin, Set<String> permissions) {
        LoginUser user = new LoginUser(1L, "alice", "hash", null, superAdmin, Set.of(), permissions, DataScope.SELF);
        SecurityContextHolder.getContext()
                .setAuthentication(UsernamePasswordAuthenticationToken.authenticated(user, null, List.of()));
    }
}
