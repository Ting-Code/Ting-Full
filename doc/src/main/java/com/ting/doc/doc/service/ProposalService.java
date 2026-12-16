package com.ting.doc.doc.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.security.LoginUser;
import com.ting.doc.doc.dto.DocProposeRequest;
import com.ting.doc.doc.dto.DocView;
import com.ting.doc.doc.dto.ProposalView;
import com.ting.doc.doc.entity.Doc;
import com.ting.doc.doc.entity.DocProposal;
import com.ting.doc.doc.mapper.DocMapper;
import com.ting.doc.doc.mapper.DocProposalMapper;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Objects;

@Service
@RequiredArgsConstructor
public class ProposalService {

    private final DocMapper docMapper;
    private final DocProposalMapper proposalMapper;

    @Transactional
    public ProposalView propose(Long docId, DocProposeRequest request, LoginUser user) {
        Doc doc = requireOwned(docId, user);
        DocProposal proposal = new DocProposal();
        proposal.setDocId(docId);
        proposal.setProposerId(user.userId());
        proposal.setNewBody(request.newBody() == null ? "" : request.newBody());
        proposal.setBaseVersion(request.baseVersion());
        proposal.setStatus(DocProposal.STATUS_PENDING);
        proposal.setCreatedAt(LocalDateTime.now());
        proposalMapper.insert(proposal);
        Doc still = docMapper.selectById(docId);
        if (!Objects.equals(doc.getVersion(), still.getVersion())
                || !Objects.equals(nullToEmpty(doc.getBody()), nullToEmpty(still.getBody()))) {
            throw new BizException(ErrorCode.INTERNAL_ERROR, "提议过程意外改动了文档");
        }
        return toView(proposal);
    }

    public List<ProposalView> listPending(Long docId, LoginUser user) {
        requireOwned(docId, user);
        return proposalMapper.selectList(Wrappers.<DocProposal>lambdaQuery()
                        .eq(DocProposal::getDocId, docId)
                        .eq(DocProposal::getStatus, DocProposal.STATUS_PENDING)
                        .orderByDesc(DocProposal::getId))
                .stream()
                .map(ProposalService::toView)
                .toList();
    }

    @Transactional
    public DocView accept(Long proposalId, LoginUser user) {
        DocProposal proposal = proposalMapper.selectById(proposalId);
        if (proposal == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "建议不存在");
        }
        if (proposal.getStatus() != DocProposal.STATUS_PENDING) {
            throw new BizException(ErrorCode.CONFLICT, "建议已处理");
        }
        Doc doc = requireOwned(proposal.getDocId(), user);
        int rows = docMapper.updateOwnedVersion(
                doc.getId(),
                user.userId(),
                proposal.getBaseVersion(),
                doc.getTitle(),
                proposal.getNewBody());
        if (rows == 0) {
            proposalMapper.casStatus(proposalId, DocProposal.STATUS_REJECTED);
            throw new BizException(ErrorCode.CONFLICT, "文档版本已变，建议已拒绝，请重新提议");
        }
        if (proposalMapper.casStatus(proposalId, DocProposal.STATUS_ACCEPTED) == 0) {
            throw new BizException(ErrorCode.CONFLICT, "建议已被处理");
        }
        Doc fresh = docMapper.selectById(doc.getId());
        return new DocView(
                fresh.getId(),
                fresh.getOwnerId(),
                fresh.getTitle(),
                fresh.getSlug(),
                fresh.getBody(),
                fresh.getVersion(),
                fresh.getCreatedAt(),
                fresh.getUpdatedAt(),
                com.ting.doc.doc.support.DocSlugs.publicPath(fresh.getSlug()));
    }

    private Doc requireOwned(Long docId, LoginUser user) {
        Doc doc = docMapper.selectById(docId);
        if (doc == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "文档不存在");
        }
        if (!user.userId().equals(doc.getOwnerId())) {
            throw new BizException(ErrorCode.FORBIDDEN, "无权操作该文档");
        }
        return doc;
    }

    private static ProposalView toView(DocProposal p) {
        return new ProposalView(
                p.getId(),
                p.getDocId(),
                p.getProposerId(),
                p.getNewBody(),
                p.getBaseVersion(),
                p.getStatus(),
                p.getCreatedAt());
    }

    private static String nullToEmpty(String s) {
        return s == null ? "" : s;
    }
}
