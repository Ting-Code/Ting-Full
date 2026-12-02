package com.ting.common.storage;

import java.io.InputStream;

/**
 * 对象存储抽象：课内 COS；本仓库默认本地盘，日后可换 MinIO / COS 实现。
 */
public interface ObjectStorage {

    /**
     * 上传到私有区（证件等）。dir 如 driver/auth；文件名服务端 UUID 化防覆盖。
     */
    StoredObject uploadPrivate(String dir, String originalFilename, InputStream in, long size, String contentType);

    void delete(String path);
}
