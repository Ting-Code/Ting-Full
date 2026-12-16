package com.ting.doc.doc.controller;

import com.ting.doc.doc.entity.Doc;
import com.ting.doc.doc.service.DocService;
import jakarta.servlet.http.HttpServletResponse;
import lombok.RequiredArgsConstructor;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RestController;

import java.io.IOException;
import java.nio.charset.StandardCharsets;

@RestController
@RequiredArgsConstructor
public class PublicPageController {

    private final DocService docService;

    @GetMapping(value = "/public/{slug}", produces = MediaType.TEXT_HTML_VALUE)
    public void render(@PathVariable String slug, HttpServletResponse response) throws IOException {
        Doc doc = docService.getBySlug(slug);
        String html = doc.getBody() == null || doc.getBody().isBlank()
                ? "<!DOCTYPE html><html><body><p>空页面</p></body></html>"
                : doc.getBody();
        response.setStatus(200);
        response.setCharacterEncoding(StandardCharsets.UTF_8.name());
        response.setContentType("text/html;charset=UTF-8");
        response.setHeader("Content-Security-Policy",
                "sandbox allow-scripts allow-forms allow-popups allow-modals allow-downloads");
        response.setHeader("X-Content-Type-Options", "nosniff");
        response.setHeader(HttpHeaders.CACHE_CONTROL, "no-store");
        response.getOutputStream().write(html.getBytes(StandardCharsets.UTF_8));
    }
}
