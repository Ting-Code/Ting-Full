package com.ting.common.storage;

import cn.hutool.core.util.IdUtil;
import com.ting.common.exception.BizException;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;

import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;

/**
 * 本地盘实现，路径约定对齐课内：private/{dir}/{uuid}{ext}
 */
@Component
public class LocalObjectStorage implements ObjectStorage {

    private final Path root;

    public LocalObjectStorage(@Value("${ting.storage.local-root:./data/storage}") String localRoot) {
        this.root = Path.of(localRoot).toAbsolutePath().normalize();
        try {
            Files.createDirectories(this.root.resolve("private"));
        } catch (IOException e) {
            throw new IllegalStateException("无法创建本地存储目录: " + this.root, e);
        }
    }

    @Override
    public StoredObject uploadPrivate(String dir, String originalFilename, InputStream in, long size, String contentType) {
        String safeDir = normalizeDir(dir);
        String ext = extensionOf(originalFilename);
        String filename = IdUtil.fastSimpleUUID() + ext;
        String relative = "private/" + safeDir + "/" + filename;
        Path target = root.resolve(relative).normalize();
        if (!target.startsWith(root)) {
            throw new BizException("非法存储路径");
        }
        try {
            Files.createDirectories(target.getParent());
            Files.copy(in, target, StandardCopyOption.REPLACE_EXISTING);
        } catch (IOException e) {
            throw new BizException("文件上传失败");
        }
        return new StoredObject(relative.replace('\\', '/'), originalFilename, size);
    }

    @Override
    public void delete(String path) {
        if (!StringUtils.hasText(path)) {
            return;
        }
        Path target = root.resolve(path).normalize();
        if (!target.startsWith(root)) {
            throw new BizException("非法存储路径");
        }
        try {
            Files.deleteIfExists(target);
        } catch (IOException e) {
            throw new BizException("文件删除失败");
        }
    }

    private static String normalizeDir(String dir) {
        if (!StringUtils.hasText(dir)) {
            return "misc";
        }
        String d = dir.replace('\\', '/').replaceAll("^/+|/+$", "");
        if (d.contains("..") || d.isEmpty()) {
            throw new BizException("非法目录");
        }
        return d;
    }

    private static String extensionOf(String name) {
        if (!StringUtils.hasText(name) || !name.contains(".")) {
            return "";
        }
        String ext = name.substring(name.lastIndexOf('.'));
        if (ext.length() > 16 || ext.contains("/") || ext.contains("\\")) {
            return "";
        }
        return ext.toLowerCase();
    }
}
