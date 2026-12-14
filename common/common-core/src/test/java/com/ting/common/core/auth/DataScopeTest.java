package com.ting.common.core.auth;

import org.junit.jupiter.api.Test;

import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;

class DataScopeTest {

    private static final Long ME = 7L;

    @Test
    void allSeesEverything() {
        assertThat(DataScope.ALL.allows(99L, 100L, ME)).isTrue();
        assertThat(DataScope.ALL.allows(null, null, ME)).isTrue();
        assertThat(DataScope.ALL.allowsDept(null)).isTrue();
    }

    @Test
    void deptScopeSeesOnlyListedDepts() {
        DataScope scope = new DataScope(false, Set.of(2L, 3L), false);

        assertThat(scope.allows(2L, 100L, ME)).isTrue();
        assertThat(scope.allows(4L, ME, ME)).isFalse();
        assertThat(scope.allows(null, 100L, ME)).isFalse();
        assertThat(scope.allowsDept(3L)).isTrue();
        assertThat(scope.allowsDept(null)).isFalse();
    }

    @Test
    void selfScopeSeesOnlyOwnRows() {
        assertThat(DataScope.SELF.allows(2L, ME, ME)).isTrue();
        assertThat(DataScope.SELF.allows(2L, 100L, ME)).isFalse();
        assertThat(DataScope.SELF.allowsDept(2L)).isFalse();
    }

    @Test
    void deptAndSelfAreUnioned() {
        DataScope scope = new DataScope(false, Set.of(2L), true);

        assertThat(scope.allows(2L, 100L, ME)).isTrue();
        assertThat(scope.allows(9L, ME, ME)).isTrue();
        assertThat(scope.allows(9L, 100L, ME)).isFalse();
    }
}
