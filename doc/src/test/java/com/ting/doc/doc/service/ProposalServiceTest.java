package com.ting.doc.doc.service;

import com.ting.common.core.auth.DataScope;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.doc.doc.dto.DocProposeRequest;
import com.ting.doc.doc.entity.Doc;
import com.ting.doc.doc.entity.DocProposal;
import com.ting.doc.doc.mapper.DocMapper;
import com.ting.doc.doc.mapper.DocProposalMapper;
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
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
class ProposalServiceTest {

    @Mock DocMapper docMapper;
    @Mock DocProposalMapper proposalMapper;
    @InjectMocks ProposalService proposalService;

    @Test
    void proposeDoesNotChangeDocBodyOrVersion() {
        Doc doc = owned(9L, 1L, "旧正文", 3);
        when(docMapper.selectById(9L)).thenReturn(doc);
        when(proposalMapper.insert(any(DocProposal.class))).thenAnswer(inv -> {
            DocProposal p = inv.getArgument(0);
            p.setId(100L);
            return 1;
        });

        var view = proposalService.propose(9L, new DocProposeRequest("新正文", 3), user(1L));

        ArgumentCaptor<DocProposal> captor = ArgumentCaptor.forClass(DocProposal.class);
        verify(proposalMapper).insert(captor.capture());
        assertThat(captor.getValue().getNewBody()).isEqualTo("新正文");
        assertThat(captor.getValue().getBaseVersion()).isEqualTo(3);
        assertThat(captor.getValue().getStatus()).isEqualTo(DocProposal.STATUS_PENDING);
        verify(docMapper, never()).updateOwnedVersion(any(), any(), any(), any(), any());
        assertThat(view.id()).isEqualTo(100L);
        assertThat(doc.getBody()).isEqualTo("旧正文");
        assertThat(doc.getVersion()).isEqualTo(3);
    }

    @Test
    void proposeRejectsForeignDoc() {
        Doc doc = owned(9L, 2L, "x", 1);
        when(docMapper.selectById(9L)).thenReturn(doc);

        assertThatThrownBy(() -> proposalService.propose(9L, new DocProposeRequest("y", 1), user(1L)))
                .isInstanceOf(BizException.class)
                .extracting(ex -> ((BizException) ex).getErrorCode())
                .isEqualTo(ErrorCode.FORBIDDEN);
        verify(proposalMapper, never()).insert(any(DocProposal.class));
    }

    @Test
    void acceptAppliesWithBaseVersion() {
        DocProposal proposal = new DocProposal();
        proposal.setId(50L);
        proposal.setDocId(9L);
        proposal.setProposerId(1L);
        proposal.setNewBody("接受后的正文");
        proposal.setBaseVersion(3);
        proposal.setStatus(DocProposal.STATUS_PENDING);
        when(proposalMapper.selectById(50L)).thenReturn(proposal);

        Doc doc = owned(9L, 1L, "旧正文", 3);
        when(docMapper.selectById(9L)).thenReturn(doc);
        when(docMapper.updateOwnedVersion(9L, 1L, 3, "标题", "接受后的正文")).thenReturn(1);
        when(proposalMapper.casStatus(50L, DocProposal.STATUS_ACCEPTED)).thenReturn(1);

        Doc fresh = owned(9L, 1L, "接受后的正文", 4);
        fresh.setTitle("标题");
        fresh.setSlug("demo");
        when(docMapper.selectById(9L)).thenReturn(doc, fresh);

        var view = proposalService.accept(50L, user(1L));

        assertThat(view.version()).isEqualTo(4);
        assertThat(view.body()).isEqualTo("接受后的正文");
        verify(docMapper).updateOwnedVersion(9L, 1L, 3, "标题", "接受后的正文");
    }

    @Test
    void acceptRejectsOnVersionConflict() {
        DocProposal proposal = new DocProposal();
        proposal.setId(50L);
        proposal.setDocId(9L);
        proposal.setNewBody("x");
        proposal.setBaseVersion(2);
        proposal.setStatus(DocProposal.STATUS_PENDING);
        when(proposalMapper.selectById(50L)).thenReturn(proposal);
        Doc doc = owned(9L, 1L, "旧", 3);
        doc.setTitle("t");
        when(docMapper.selectById(9L)).thenReturn(doc);
        when(docMapper.updateOwnedVersion(eq(9L), eq(1L), eq(2), eq("t"), eq("x"))).thenReturn(0);
        when(proposalMapper.casStatus(50L, DocProposal.STATUS_REJECTED)).thenReturn(1);

        assertThatThrownBy(() -> proposalService.accept(50L, user(1L)))
                .isInstanceOf(BizException.class)
                .extracting(ex -> ((BizException) ex).getErrorCode())
                .isEqualTo(ErrorCode.CONFLICT);
        verify(proposalMapper).casStatus(50L, DocProposal.STATUS_REJECTED);
        verify(proposalMapper, never()).casStatus(50L, DocProposal.STATUS_ACCEPTED);
    }

    private static Doc owned(Long id, Long ownerId, String body, int version) {
        Doc doc = new Doc();
        doc.setId(id);
        doc.setOwnerId(ownerId);
        doc.setTitle("标题");
        doc.setSlug("demo");
        doc.setBody(body);
        doc.setVersion(version);
        return doc;
    }

    private static LoginUser user(Long id) {
        return new LoginUser(id, "u", "hash", null, false, Set.of(), Set.of(), DataScope.SELF);
    }
}
