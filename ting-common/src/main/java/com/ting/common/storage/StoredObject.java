package com.ting.common.storage;

import lombok.AllArgsConstructor;
import lombok.Data;

/**
 * 对象存储上传结果：path 为桶内/根目录相对路径（对照 COS key）。
 */
@Data
@AllArgsConstructor
public class StoredObject {
    private String path;
    private String originalFilename;
    private long size;
}
