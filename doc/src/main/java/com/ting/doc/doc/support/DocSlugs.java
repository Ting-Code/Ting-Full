package com.ting.doc.doc.support;

import java.security.SecureRandom;

public final class DocSlugs {

    private static final char[] ALPHABET = "abcdefghijklmnopqrstuvwxyz0123456789".toCharArray();
    private static final SecureRandom RANDOM = new SecureRandom();

    private DocSlugs() {
    }

    public static String random() {
        char[] buf = new char[10];
        for (int i = 0; i < buf.length; i++) {
            buf[i] = ALPHABET[RANDOM.nextInt(ALPHABET.length)];
        }
        return new String(buf);
    }

    public static String normalize(String raw) {
        if (raw == null) {
            return null;
        }
        String s = raw.trim().toLowerCase().replaceAll("[^a-z0-9-]+", "-").replaceAll("^-+|-+$", "");
        return s.isEmpty() ? null : s;
    }

    public static String publicPath(String slug) {
        return "/p/" + slug;
    }

    public static String defaultHtml(String title) {
        String safe = title == null || title.isBlank() ? "未命名页面" : title;
        return """
                <!DOCTYPE html>
                <html lang="zh-CN">
                <head>
                  <meta charset="UTF-8" />
                  <meta name="viewport" content="width=device-width, initial-scale=1" />
                  <title>%s</title>
                  <style>
                    body { font-family: system-ui, sans-serif; margin: 2rem; line-height: 1.6; }
                    h1 { margin-top: 0; }
                  </style>
                </head>
                <body>
                  <h1>%s</h1>
                  <p>在编辑器里改这段 HTML，保存后可通过公开链接访问。</p>
                </body>
                </html>
                """.formatted(safe, safe);
    }
}
