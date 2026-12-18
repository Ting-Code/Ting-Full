package com.ting.doc.doc.service;

import com.ting.common.core.auth.DataScope;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.page.PageQuery;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.doc.doc.dto.DocCreateRequest;
import com.ting.doc.doc.dto.DocUpdateRequest;
import com.ting.doc.doc.entity.Doc;
import com.ting.doc.doc.mapper.DocMapper;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Set;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
class DocServiceTest {

    @Mock
    DocMapper docMapper;

    @InjectMocks
    DocService docService;

    @Test
    void createUsesGatewayUserAsOwner() {
        LoginUser user = user(1L, "alice");
        when(docMapper.selectCount(any())).thenReturn(0L);
        when(docMapper.insert(any(Doc.class))).thenAnswer(inv -> {
            Doc d = inv.getArgument(0);
            d.setId(100L);
            return 1;
        });

        var view = docService.create(new DocCreateRequest("笔记"), user);

        ArgumentCaptor<Doc> captor = ArgumentCaptor.forClass(Doc.class);
        verify(docMapper).insert(captor.capture());
        assertThat(captor.getValue().getOwnerId()).isEqualTo(1L);
        assertThat(captor.getValue().getVersion()).isEqualTo(1);
        assertThat(captor.getValue().getSlug()).isNotBlank();
        assertThat(captor.getValue().getBody()).contains("<!DOCTYPE html>");
        assertThat(view.title()).isEqualTo("笔记");
        assertThat(view.publicPath()).startsWith("/p/");
    }

    @Test
    void getOwnedRejectsOtherUsersDoc() {
        Doc doc = new Doc();
        doc.setId(9L);
        doc.setOwnerId(2L);
        doc.setTitle("别人的");
        doc.setVersion(1);
        when(docMapper.selectById(9L)).thenReturn(doc);

        assertThatThrownBy(() -> docService.getOwned(9L, user(1L, "alice")))
                .isInstanceOf(BizException.class)
                .extracting(ex -> ((BizException) ex).getErrorCode())
                .isEqualTo(ErrorCode.FORBIDDEN);
    }

    @Test
    void pageMineNeverTakesClientUserId() {
        LoginUser user = user(1L, "alice");
        when(docMapper.selectPage(any(), any())).thenReturn(new com.baomidou.mybatisplus.extension.plugins.pagination.Page<>(1, 10));

        var result = docService.pageMine(new PageQuery(), user);

        assertThat(result.records()).isEmpty();
        assertThat(result.total()).isZero();
    }


    @Test
    void updateIncrementsVersionWhenMatches() {
        LoginUser user = user(1L, "alice");
        Doc existing = new Doc();
        existing.setId(9L);
        existing.setOwnerId(1L);
        existing.setTitle("旧");
        existing.setBody("");
        existing.setVersion(1);
        Doc fresh = new Doc();
        fresh.setId(9L);
        fresh.setOwnerId(1L);
        fresh.setTitle("新标题");
        fresh.setSlug("demo");
        fresh.setBody("正文");
        fresh.setVersion(2);
        when(docMapper.selectById(9L)).thenReturn(existing, fresh);
        when(docMapper.updateOwnedVersion(eq(9L), eq(1L), eq(1), eq("新标题"), eq("正文"))).thenReturn(1);

        var view = docService.update(9L, new DocUpdateRequest("新标题", "正文", 1), user);

        assertThat(view.version()).isEqualTo(2);
        assertThat(view.title()).isEqualTo("新标题");
        assertThat(view.body()).isEqualTo("正文");
    }

    @Test
    void updateConflictsOnStaleVersion() {
        LoginUser user = user(1L, "alice");
        Doc existing = new Doc();
        existing.setId(9L);
        existing.setOwnerId(1L);
        existing.setTitle("旧");
        existing.setVersion(2);
        when(docMapper.selectById(9L)).thenReturn(existing);
        when(docMapper.updateOwnedVersion(eq(9L), eq(1L), eq(1), eq("x"), eq("y"))).thenReturn(0);

        assertThatThrownBy(() -> docService.update(9L, new DocUpdateRequest("x", "y", 1), user))
                .isInstanceOf(BizException.class)
                .extracting(ex -> ((BizException) ex).getErrorCode())
                .isEqualTo(ErrorCode.CONFLICT);
    }

    @Test
    void updateRejectsOtherUsersDoc() {
        Doc doc = new Doc();
        doc.setId(9L);
        doc.setOwnerId(2L);
        doc.setTitle("别人的");
        doc.setVersion(1);
        when(docMapper.selectById(9L)).thenReturn(doc);

        assertThatThrownBy(() -> docService.update(9L, new DocUpdateRequest("x", "y", 1), user(1L, "alice")))
                .isInstanceOf(BizException.class)
                .extracting(ex -> ((BizException) ex).getErrorCode())
                .isEqualTo(ErrorCode.FORBIDDEN);
    }


    @Test
    void deleteSoftDeletesOwnedDoc() {
        Doc doc = new Doc();
        doc.setId(9L);
        doc.setOwnerId(1L);
        doc.setTitle("我的");
        doc.setVersion(1);
        when(docMapper.selectById(9L)).thenReturn(doc);
        when(docMapper.softDeleteOwned(9L, 1L)).thenReturn(1);

        docService.delete(9L, user(1L, "alice"));

        verify(docMapper).softDeleteOwned(9L, 1L);
    }

    @Test
    void deleteRejectsOtherUsersDoc() {
        Doc doc = new Doc();
        doc.setId(9L);
        doc.setOwnerId(2L);
        doc.setTitle("别人的");
        doc.setVersion(1);
        when(docMapper.selectById(9L)).thenReturn(doc);

        assertThatThrownBy(() -> docService.delete(9L, user(1L, "alice")))
                .isInstanceOf(BizException.class)
                .extracting(ex -> ((BizException) ex).getErrorCode())
                .isEqualTo(ErrorCode.FORBIDDEN);
    }

    private static LoginUser user(Long id, String name) {
        return new LoginUser(id, name, "hash", null, false, Set.of(), Set.of(), DataScope.SELF);
    }
}