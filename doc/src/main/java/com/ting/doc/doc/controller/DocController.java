package com.ting.doc.doc.controller;

import com.ting.common.core.page.PageQuery;
import com.ting.common.core.page.PageResult;
import com.ting.common.core.result.R;
import com.ting.common.security.SecurityUtils;
import com.ting.doc.doc.dto.DocCreateRequest;
import com.ting.doc.doc.dto.DocPublishRequest;
import com.ting.doc.doc.dto.DocUpdateRequest;
import com.ting.doc.doc.dto.DocSummary;
import com.ting.doc.doc.dto.DocView;
import com.ting.doc.doc.service.DocService;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * 入参不接受 userId：主人只取网关验签后的当前用户。
 */
@RestController
@RequestMapping("/docs")
@RequiredArgsConstructor
public class DocController {

    private final DocService docService;

    @PostMapping
    @PreAuthorize("@perm.has('doc:doc:create')")
    public R<DocView> create(@Valid @RequestBody DocCreateRequest request) {
        return R.ok(docService.create(request, SecurityUtils.requireUser()));
    }

    @PostMapping("/publish")
    @PreAuthorize("@perm.has('doc:doc:create')")
    public R<DocView> publish(@Valid @RequestBody DocPublishRequest request) {
        return R.ok(docService.publish(request, SecurityUtils.requireUser()));
    }

    @GetMapping
    @PreAuthorize("@perm.has('doc:doc:list')")
    public R<PageResult<DocSummary>> page(@Valid PageQuery query) {
        return R.ok(docService.pageMine(query, SecurityUtils.requireUser()));
    }

    @GetMapping("/{id}")
    @PreAuthorize("@perm.has('doc:doc:list')")
    public R<DocView> detail(@PathVariable Long id) {
        return R.ok(docService.getOwned(id, SecurityUtils.requireUser()));
    }

    @PutMapping("/{id}")
    @PreAuthorize("@perm.has('doc:doc:update')")
    public R<DocView> update(@PathVariable Long id, @Valid @RequestBody DocUpdateRequest request) {
        return R.ok(docService.update(id, request, SecurityUtils.requireUser()));
    }

    @DeleteMapping("/{id}")
    @PreAuthorize("@perm.has('doc:doc:delete')")
    public R<Void> delete(@PathVariable Long id) {
        docService.delete(id, SecurityUtils.requireUser());
        return R.ok();
    }
}