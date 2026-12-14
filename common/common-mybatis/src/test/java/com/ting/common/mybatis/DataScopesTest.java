package com.ting.common.mybatis;

import com.baomidou.mybatisplus.core.MybatisConfiguration;
import com.baomidou.mybatisplus.core.conditions.query.LambdaQueryWrapper;
import com.baomidou.mybatisplus.core.metadata.TableInfoHelper;
import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.auth.DataScope;
import lombok.Data;
import org.apache.ibatis.builder.MapperBuilderAssistant;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.Test;

import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;

class DataScopesTest {

    @Data
    static class Doc {
        private Long id;
        private Long deptId;
        private Long ownerId;
    }

    @BeforeAll
    static void initTableInfo() {
        TableInfoHelper.initTableInfo(new MapperBuilderAssistant(new MybatisConfiguration(), ""), Doc.class);
    }

    @Test
    void allAddsNoCondition() {
        assertThat(sql(DataScope.ALL)).isEmpty();
    }

    @Test
    void deptAndSelfBecomeOneOrGroup() {
        String sql = sql(new DataScope(false, Set.of(2L), true));

        assertThat(sql).startsWith("(").endsWith(")");
        assertThat(sql).contains("dept_id IN (").contains(" OR ").contains("owner_id =");
    }

    @Test
    void deptOnly() {
        String sql = sql(new DataScope(false, Set.of(2L, 3L), false));

        assertThat(sql).contains("dept_id IN (").doesNotContain("owner_id");
    }

    @Test
    void selfOnly() {
        String sql = sql(DataScope.SELF);

        assertThat(sql).contains("owner_id =").doesNotContain("dept_id");
    }

    @Test
    void emptyScopeMatchesNothing() {
        assertThat(sql(new DataScope(false, Set.of(), false))).contains("1 = 0");
    }

    @Test
    void groupedSoCallerConditionsStillApply() {
        LambdaQueryWrapper<Doc> wrapper = Wrappers.<Doc>lambdaQuery().eq(Doc::getId, 1L);
        DataScopes.apply(wrapper, new DataScope(false, Set.of(2L), true), 7L, Doc::getDeptId, Doc::getOwnerId);

        assertThat(wrapper.getSqlSegment())
                .matches("\\(id = \\S+ AND \\(dept_id IN \\(.+\\) OR owner_id = \\S+\\)\\)");
    }

    private static String sql(DataScope scope) {
        return DataScopes.apply(Wrappers.<Doc>lambdaQuery(), scope, 7L, Doc::getDeptId, Doc::getOwnerId)
                .getSqlSegment();
    }

    @Test
    void applyOwnerLimitsToSelfWhenNotAll() {
        var wrapper = Wrappers.<Doc>lambdaQuery();
        DataScopes.applyOwner(wrapper, new DataScope(false, Set.of(), true), 9L, Doc::getOwnerId);
        assertThat(wrapper.getSqlSegment()).contains("owner_id");
    }

    @Test
    void applyOwnerSkipsWhenAll() {
        var wrapper = Wrappers.<Doc>lambdaQuery().eq(Doc::getId, 1L);
        String before = wrapper.getSqlSegment();
        DataScopes.applyOwner(wrapper, DataScope.ALL, 9L, Doc::getOwnerId);
        assertThat(wrapper.getSqlSegment()).isEqualTo(before);
    }
}
