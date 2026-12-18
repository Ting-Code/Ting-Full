package com.ting.doc.doc.service;

import com.baomidou.mybatisplus.core.toolkit.Wrappers;
import com.baomidou.mybatisplus.extension.plugins.pagination.Page;
import com.ting.common.core.exception.BizException;
import com.ting.common.core.page.PageQuery;
import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.ErrorCode;
import com.ting.common.mybatis.Pages;
import com.ting.common.security.LoginUser;
import com.ting.doc.doc.dto.DocCreateRequest;
import com.ting.doc.doc.dto.DocPublishRequest;
import com.ting.doc.doc.dto.DocSummary;
import com.ting.doc.doc.dto.DocUpdateRequest;
import com.ting.doc.doc.dto.DocView;
import com.ting.doc.doc.entity.Doc;
import com.ting.doc.doc.mapper.DocMapper;
import com.ting.doc.doc.support.DocSlugs;
import lombok.RequiredArgsConstructor;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

@Service
@RequiredArgsConstructor
public class DocService {

    private final DocMapper docMapper;

    @Transactional
    public DocView create(DocCreateRequest request, LoginUser user) {
        String title = request.title().trim();
        Doc doc = new Doc();
        doc.setOwnerId(user.userId());
        doc.setTitle(title);
        doc.setSlug(allocateSlug(null));
        doc.setBody(DocSlugs.defaultHtml(title));
        doc.setVersion(1);
        docMapper.insert(doc);
        return toView(doc);
    }

    @Transactional
    public DocView publish(DocPublishRequest request, LoginUser user) {
        String title = StringUtils.hasText(request.title()) ? request.title().trim() : "未命名页面";
        String wanted = DocSlugs.normalize(request.slug());
        Doc doc = new Doc();
        doc.setOwnerId(user.userId());
        doc.setTitle(title);
        doc.setSlug(allocateSlug(wanted));
        doc.setBody(request.html());
        doc.setVersion(1);
        try {
            docMapper.insert(doc);
        } catch (DuplicateKeyException e) {
            throw new BizException(ErrorCode.CONFLICT, "短码已被占用，请换一个");
        }
        return toView(doc);
    }

    public PageResult<DocSummary> pageMine(PageQuery query, LoginUser user) {
        Page<Doc> page = docMapper.selectPage(
                Pages.of(query),
                Wrappers.<Doc>lambdaQuery()
                        .eq(Doc::getOwnerId, user.userId())
                        .orderByDesc(Doc::getId));
        return Pages.toResult(page, list -> list.stream().map(this::toSummary).toList());
    }

    public DocView getOwned(Long id, LoginUser user) {
        return toView(requireOwned(id, user));
    }

    public Doc getBySlug(String slug) {
        Doc doc = docMapper.selectOne(Wrappers.<Doc>lambdaQuery().eq(Doc::getSlug, slug).last("LIMIT 1"));
        if (doc == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "页面不存在");
        }
        return doc;
    }

    @Transactional
    public void delete(Long id, LoginUser user) {
        requireOwned(id, user);
        int rows = docMapper.softDeleteOwned(id, user.userId());
        if (rows == 0) {
            throw new BizException(ErrorCode.NOT_FOUND, "页面不存在");
        }
    }


    @Transactional
    public DocView update(Long id, DocUpdateRequest request, LoginUser user) {
        requireOwned(id, user);
        String title = request.title().trim();
        String body = request.body() == null ? "" : request.body();
        int rows = docMapper.updateOwnedVersion(id, user.userId(), request.version(), title, body);
        if (rows == 0) {
            throw new BizException(ErrorCode.CONFLICT, "页面已被更新，请刷新后重试");
        }
        return toView(docMapper.selectById(id));
    }

    private Doc requireOwned(Long id, LoginUser user) {
        Doc doc = docMapper.selectById(id);
        if (doc == null) {
            throw new BizException(ErrorCode.NOT_FOUND, "页面不存在");
        }
        if (!user.userId().equals(doc.getOwnerId())) {
            throw new BizException(ErrorCode.FORBIDDEN, "无权操作该页面");
        }
        return doc;
    }

    private String allocateSlug(String preferred) {
        if (StringUtils.hasText(preferred)) {
            Long exists = docMapper.selectCount(Wrappers.<Doc>lambdaQuery().eq(Doc::getSlug, preferred));
            if (exists != null && exists > 0) {
                throw new BizException(ErrorCode.CONFLICT, "短码已被占用，请换一个");
            }
            return preferred;
        }
        for (int i = 0; i < 8; i++) {
            String candidate = DocSlugs.random();
            Long exists = docMapper.selectCount(Wrappers.<Doc>lambdaQuery().eq(Doc::getSlug, candidate));
            if (exists == null || exists == 0) {
                return candidate;
            }
        }
        throw new BizException(ErrorCode.INTERNAL_ERROR, "无法分配短码，请重试");
    }

    private DocSummary toSummary(Doc doc) {
        return new DocSummary(
                doc.getId(),
                doc.getTitle(),
                doc.getSlug(),
                doc.getVersion(),
                doc.getUpdatedAt(),
                DocSlugs.publicPath(doc.getSlug()));
    }

    private DocView toView(Doc doc) {
        return new DocView(
                doc.getId(),
                doc.getOwnerId(),
                doc.getTitle(),
                doc.getSlug(),
                doc.getBody(),
                doc.getVersion(),
                doc.getCreatedAt(),
                doc.getUpdatedAt(),
                DocSlugs.publicPath(doc.getSlug()));
    }
}
