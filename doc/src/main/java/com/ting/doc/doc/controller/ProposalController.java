package com.ting.doc.doc.controller;

import com.ting.common.core.result.R;
import com.ting.common.security.SecurityUtils;
import com.ting.doc.doc.dto.DocProposeRequest;
import com.ting.doc.doc.dto.DocView;
import com.ting.doc.doc.dto.ProposalView;
import com.ting.doc.doc.service.ProposalService;
import jakarta.validation.Valid;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequiredArgsConstructor
public class ProposalController {

    private final ProposalService proposalService;

    @PostMapping("/docs/{docId}/proposals")
    public R<ProposalView> propose(@PathVariable Long docId, @Valid @RequestBody DocProposeRequest request) {
        return R.ok(proposalService.propose(docId, request, SecurityUtils.requireUser()));
    }

    @GetMapping("/docs/{docId}/proposals")
    public R<List<ProposalView>> listPending(@PathVariable Long docId) {
        return R.ok(proposalService.listPending(docId, SecurityUtils.requireUser()));
    }

    @PostMapping("/proposals/{id}/accept")
    public R<DocView> accept(@PathVariable Long id) {
        return R.ok(proposalService.accept(id, SecurityUtils.requireUser()));
    }
}
